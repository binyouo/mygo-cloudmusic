package netease

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
)

// ncblTestRandom makes every file's key, id and frame number known. The
// key's first byte is above the modulus's bound, as a random one may be.
var ncblTestRandom = append([]byte{0xff}, bytes.Repeat([]byte{0x5a}, 49)...)

type sameRandom struct{}

func (sameRandom) Read(p []byte) (int, error) { return copy(p, ncblTestRandom), nil }

// openNCBL reads a log file made with sameRandom, as its receiver would,
// checking every length and number in it.
func openNCBL(t *testing.T, file []byte) (meta, body []byte) {
	t.Helper()
	le := binary.LittleEndian
	if len(file) < 74 || string(file[:4]) != "NCBL" || le.Uint32(file[4:]) != 3 {
		t.Fatalf("not an NCBL v3 file: %x", file[:min(len(file), 10)])
	}
	header := int(le.Uint16(file[8:]))
	id, sealed := file[10:26], file[26:58]
	seq := le.Uint32(file[58:])
	if le.Uint32(file[62:]) != seq || int(le.Uint32(file[66:])) != len(file)-header {
		t.Fatalf("frames %d to %d, %d bytes of %d", seq, le.Uint32(file[62:]), le.Uint32(file[66:]), len(file)-header)
	}
	if le.Uint16(file[70:]) != 0x4343 || int(le.Uint16(file[72:])) != header-74 {
		t.Fatalf("meta block %x, %d bytes in a header of %d", le.Uint16(file[70:]), le.Uint16(file[72:]), header)
	}
	meta, err := ncblCrypt(sealed, id, file[74:header])
	if err != nil {
		t.Fatal(err)
	}
	frame := file[header:]
	if int(le.Uint16(frame)) != len(frame)-6 || le.Uint32(frame[2:]) != seq {
		t.Fatalf("frame %d of %d bytes in %d", le.Uint32(frame[2:]), le.Uint16(frame), len(frame))
	}
	key := bytes.Clone(ncblTestRandom[:32])
	key[0] = 0xa2
	packed, err := ncblCrypt(key, id, frame[6:])
	if err != nil {
		t.Fatal(err)
	}
	r, err := zstd.NewReader(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	body, err = r.DecodeAll(packed, nil)
	if err != nil {
		t.Fatalf("body is not Zstandard: %v", err)
	}
	return meta, body
}

// logServer is a log host that keeps what it is sent, and answers with
// receipt of the file's name.
type logServer struct {
	*httptest.Server
	actions []string
	records []map[string]any
	metas   []map[string]string
	headers []http.Header
	receipt func(name string) (int, string)
}

func newLogServer(t *testing.T) *logServer {
	s := &logServer{receipt: func(name string) (int, string) {
		return 200, fmt.Sprintf(`{"code":200,"data":{"successfiles":[%q]}}`, name)
	}}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/clientlog/encrypt/upload" || r.URL.Query().Get("multiupload") != "true" {
			t.Errorf("wrong endpoint: %s", r.URL)
		}
		form, err := r.MultipartReader()
		if err != nil {
			t.Error(err)
			return
		}
		part, err := form.NextPart()
		if err != nil || part.FormName() != "file" {
			t.Errorf("part %v", err)
			return
		}
		file, _ := io.ReadAll(part)
		meta, body := openNCBL(t, file)
		fields := strings.SplitN(string(body), "\x01", 3)
		var record map[string]any
		var identity map[string]string
		if len(fields) != 3 || json.Unmarshal([]byte(fields[2]), &record) != nil || json.Unmarshal(meta, &identity) != nil {
			t.Errorf("record %q, meta %q", body, meta)
			return
		}
		s.actions = append(s.actions, fields[1])
		s.records = append(s.records, record)
		s.metas = append(s.metas, identity)
		s.headers = append(s.headers, r.Header)
		code, text := s.receipt(part.FileName())
		w.Header().Set("Set-Cookie", "MUSIC_U=stale; Path=/")
		w.WriteHeader(code)
		io.WriteString(w, text)
	}))
	t.Cleanup(s.Close)
	return s
}

// signInForLogs signs in as session, with log files going to origins.
func signInForLogs(t *testing.T, session string, origins ...string) http.CookieJar {
	oldClient, oldOrigins, oldRandom := httpClient, clientLogOrigins, ncblRandom
	t.Cleanup(func() { httpClient, clientLogOrigins, ncblRandom = oldClient, oldOrigins, oldRandom })
	jar, _ := cookiejar.New(nil)
	jar.SetCookies(siteURL, []*http.Cookie{{Name: "MUSIC_U", Value: session, Path: "/"}, {Name: "__csrf", Value: "csrf", Path: "/"}})
	httpClient, clientLogOrigins, ncblRandom = &http.Client{Jar: jar}, origins, sameRandom{}
	deviceOnce.Do(func() { deviceID = "0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123" })
	return jar
}

// Regression: plays told to /api/feedback/weblog were acknowledged, then dropped from the listening history. They go as the desktop client's log files, from the device that signed in.
func TestPlaysAreDesktopLogFiles(t *testing.T) {
	s := newLogServer(t)
	signInForLogs(t, "a+b/c=", s.URL)
	r := NewPlaybackReporter(42, 200500*time.Millisecond)
	if err := r.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := r.Play(context.Background(), 185900*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if strings.Join(s.actions, ",") != "_plv,_pld" {
		t.Fatalf("actions %v", s.actions)
	}
	for i, record := range s.records {
		if record["id"] != "42" || record["sourceId"] != "42" || record["type"] != "song" || record["resource_time"] != float64(200) {
			t.Fatalf("record %v", record)
		}
		meta := s.metas[i]
		if meta["os"] != "pc" || meta["appver"] != eapiAppVersion || meta["deviceId"] != device() || meta["mode"] == "" || meta["MUSIC_U"] != "a+b/c=" {
			t.Fatalf("meta %v", meta)
		}
		cookie := s.headers[i].Get("Cookie")
		for _, want := range []string{"MUSIC_U=a+b/c=", "os=pc", "deviceId=" + device(), "__csrf=csrf"} {
			if !strings.Contains(cookie, want) {
				t.Fatalf("no %s in cookies %q", want, cookie)
			}
		}
		if s.headers[i].Get("User-Agent") != eapiUA {
			t.Fatal("the user agent is another client's")
		}
	}
	if _, ok := s.records[0]["time"]; ok {
		t.Fatal("a start has a time heard")
	}
	if p := s.records[1]; p["time"] != float64(185) || p["realtime"] != float64(185) || p["end"] != "playend" {
		t.Fatalf("play %v", p)
	}
}

// A playback's start and play keep their original account and cannot change the new account's cookies.
func TestPlaybackReporterKeepsItsSession(t *testing.T) {
	s := newLogServer(t)
	jar := signInForLogs(t, "first", s.URL)
	r := NewPlaybackReporter(42, time.Minute)
	jar.SetCookies(siteURL, []*http.Cookie{{Name: "MUSIC_U", Value: "second", Path: "/"}})
	if err := r.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := r.Play(context.Background(), 42*time.Second); err != nil {
		t.Fatal(err)
	}
	if len(s.metas) != 2 {
		t.Fatalf("requests %d", len(s.metas))
	}
	for _, meta := range s.metas {
		if meta["MUSIC_U"] != "first" {
			t.Fatal("playback was attributed to the new account")
		}
	}
	if got := cookieValue(jar.Cookies(siteURL), "MUSIC_U"); got != "second" {
		t.Fatalf("a log's answer changed the session to %q", got)
	}
}

// Code 200 alone is not a receipt, and what a log host answered is not sent again anywhere.
func TestPlaybackReporterSurfacesErrors(t *testing.T) {
	for _, answer := range []struct {
		status int
		body   string
	}{
		{200, `{"code":200}`},
		{200, `{"code":200,"data":"success"}`},
		{200, `{"code":200,"data":{"successfiles":["op_1_0_1"]}}`},
		{200, `{"code":400}`},
		{200, `<html>`},
		{429, `{"code":200}`},
		{500, ``},
	} {
		s, next := newLogServer(t), newLogServer(t)
		signInForLogs(t, "first", s.URL, next.URL)
		s.receipt = func(string) (int, string) { return answer.status, answer.body }
		if err := NewPlaybackReporter(42, 0).Start(context.Background()); err == nil {
			t.Fatalf("%d %s taken for a receipt", answer.status, answer.body)
		}
		if len(s.actions) != 1 || len(next.actions) != 0 {
			t.Fatalf("%d %s: sent %d times, then %d", answer.status, answer.body, len(s.actions), len(next.actions))
		}
	}
}

// A log host that a network blocks, by refusing or by silence, gives way to the next.
func TestPlaysGoAroundAnUnreachableLogHost(t *testing.T) {
	closed := httptest.NewServer(nil)
	closed.Close()
	s := newLogServer(t)
	signInForLogs(t, "first", closed.URL, s.URL)
	if err := NewPlaybackReporter(42, 0).Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(s.actions) != 1 {
		t.Fatalf("sent %d times", len(s.actions))
	}

	oldTransport, oldDial := http.DefaultTransport, clientLogDial
	defer func() { http.DefaultTransport, clientLogDial = oldTransport, oldDial }()
	clientLogDial = 10 * time.Millisecond
	http.DefaultTransport = weapiTransport(func(r *http.Request) (*http.Response, error) {
		if "http://"+r.URL.Host == closed.URL {
			<-r.Context().Done()
			return nil, r.Context().Err()
		}
		return oldTransport.RoundTrip(r)
	})
	if err := NewPlaybackReporter(42, 0).Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(s.actions) != 2 {
		t.Fatalf("sent %d times", len(s.actions))
	}
}

// Nothing is sent signed out.
func TestPlaybackReporterNeedsALogin(t *testing.T) {
	s := newLogServer(t)
	signInForLogs(t, "", s.URL)
	if err := NewPlaybackReporter(42, 0).Start(context.Background()); err == nil || len(s.actions) != 0 {
		t.Fatalf("signed out: %v, sent %d", err, len(s.actions))
	}
}

// The device is named once for a session, and again after a failure.
func TestNameDeviceOnce(t *testing.T) {
	signInForLogs(t, "to name")
	oldTransport := http.DefaultTransport
	defer func() { http.DefaultTransport = oldTransport }()
	calls, code := 0, 500
	http.DefaultTransport = weapiTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.String() != eapiDomain+"/eapi/deviceinfo/center/upload" {
			t.Fatalf("wrong endpoint: %s", r.URL)
		}
		if c := r.Header.Get("Cookie"); !strings.Contains(c, "mobilename="+scrobbleDevice) || !strings.Contains(c, "deviceId="+device()) {
			t.Fatalf("cookies %q", c)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(fmt.Sprintf(`{"code":%d}`, code))), Header: make(http.Header)}, nil
	})
	r := NewPlaybackReporter(42, 0)
	if err := r.NameDevice(context.Background()); err == nil {
		t.Fatal("server error ignored")
	}
	code = 200
	for range 3 {
		if err := r.NameDevice(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 2 {
		t.Fatalf("named %d times", calls)
	}
}
