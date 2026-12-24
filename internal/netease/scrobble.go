package netease

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/textproto"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Plays reach the listening history through the desktop client's own log
// files: _plv as a song starts, _pld with the time heard as it ends. The
// other ways answer code 200 too, but do not count: NetEase drops what
// /api/feedback/weblog was told within a day or so, and never ranks it.
// See cwuom/NeriPlayer#865 and nya-owo/cloudy#452 for the comparisons.

// clientLogOrigins are where log files go: the client's log host, then the
// site, which takes them too where the first cannot be reached, as behind
// an ad blocker's host list.
var clientLogOrigins = []string{"https://clientlog3.music.163.com", apiBase}

// clientLogDial is how long to try to reach one of them.
var clientLogDial = 4 * time.Second

// scrobbleDevice is the name plays go by in the listener's history. A play
// from a device without one shows as from an unknown device.
const scrobbleDevice = "MyGo"

// PlaybackReporter captures the login at the start of a playback, not when a
// later goroutine happens to run. Never persist or log its cookies.
type PlaybackReporter struct {
	id      int64
	length  time.Duration
	cookies []*http.Cookie
}

// NewPlaybackReporter binds one playback of the song id, length long or 0
// if unknown, to the account signed in now.
func NewPlaybackReporter(id int64, length time.Duration) *PlaybackReporter {
	return &PlaybackReporter{id: id, length: length, cookies: currentHTTPClient().Jar.Cookies(siteURL)}
}

// Start records that the playback began.
func (r *PlaybackReporter) Start(ctx context.Context) error {
	return r.upload(ctx, "_plv", map[string]any{"app_mode": 2}, seconds(r.length))
}

// Play records the measured time heard when the playback counted as complete.
func (r *PlaybackReporter) Play(ctx context.Context, played time.Duration) error {
	heard := max(1, seconds(played))
	length := seconds(r.length)
	if length <= 0 {
		length = heard
	}
	return r.upload(ctx, "_pld", map[string]any{
		"app_mode": 1,
		"time":     heard,
		"realtime": heard,
		"end":      "playend",
	}, length)
}

func seconds(d time.Duration) int { return int(d / time.Second) }

// upload sends one record about the song, with fields besides those every
// record has. What the app does not know, as where in NetEase's own client
// a song was clicked, stays out rather than being made up.
func (r *PlaybackReporter) upload(ctx context.Context, action string, fields map[string]any, length int) error {
	if r.id <= 0 {
		return errors.New("netease: scrobble: no song")
	}
	if cookieValue(r.cookies, "MUSIC_U") == "" {
		return &playbackError{kind: "login_required"}
	}
	id := strconv.FormatInt(r.id, 10)
	record := map[string]any{
		"mode":              "circulation",
		"download":          0,
		"alg":               "",
		"status":            "front",
		"id":                id,
		"type":              "song",
		"is_listentogether": 0,
		"is_heart":          0,
		"resource_ratio":    "",
		"resource_time":     length,
		"musiceffect_id":    "",
		"file":              4,
		"rightSource":       0,
		// The song itself, not the playlist it was played from.
		"source":          "list",
		"sourceId":        id,
		"sourcetype":      "track",
		"libra_abt":       "",
		"channel":         eapiClient["channel"],
		"curStartChannel": "",
	}
	for k, v := range fields {
		record[k] = v
	}
	text, err := json.Marshal(record)
	if err != nil {
		return err
	}
	now := time.Now()
	line := fmt.Sprintf("%d\x01%s\x01%s", now.Unix(), action, text)
	return uploadClientLog(ctx, clientLogIdentity(r.cookies, now), []byte(line))
}

func cookieValue(cookies []*http.Cookie, name string) string {
	for _, c := range cookies {
		if c.Name == name {
			return c.Value
		}
	}
	return ""
}

// clientLogIdentity is who a log file is from, sealed in it and sent as its
// cookies: the session, on the device and client that signed in with it.
func clientLogIdentity(cookies []*http.Cookie, now time.Time) map[string]string {
	return map[string]string{
		"JSESSIONID-WYYY": cookieValue(cookies, "JSESSIONID-WYYY"),
		"MUSIC_U":         cookieValue(cookies, "MUSIC_U"),
		"NMTID":           cookieValue(cookies, "NMTID"),
		"__csrf":          cookieValue(cookies, "__csrf"),
		"WEVNSM":          "1.0.0",
		"WNMCID":          fmt.Sprintf("%s.%d.01.0", strings.ToLower(device()[:6]), now.UnixMilli()),
		"_iuqxldmzr_":     "33",
		"_ntes_nnid":      ",",
		"_ntes_nuid":      "",
		"ntes_kaola_ad":   "1",
		"clientSign":      "",
		"deviceId":        device(),
		"mode":            scrobbleDevice,
		"os":              eapiClient["os"],
		"osver":           eapiClient["osver"],
		"appver":          eapiClient["appver"],
		"channel":         eapiClient["channel"],
	}
}

// uploadClientLog uploads a log file of record. A log host that cannot be
// reached gives way to the next; one that was reached does not, as it may
// have taken the file, and a play sent twice would count twice.
func uploadClientLog(ctx context.Context, identity map[string]string, record []byte) error {
	meta, err := json.Marshal(identity)
	if err != nil {
		return err
	}
	file, err := ncblSeal(meta, record)
	if err != nil {
		return err
	}
	name := fmt.Sprintf("op_%d_0_%d", 10000+rand.IntN(90000), 1+rand.Uint32N(1<<32-1))
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {fmt.Sprintf(`form-data; name="file"; filename="%s"`, name)},
		"Content-Type":        {"multipart/form-data"},
	})
	if err != nil {
		return err
	}
	part.Write(file)
	form.Close()

	// As they are: MUSIC_U escaped is another token.
	cookies := []string{"__remember_me=true"}
	for k, v := range identity {
		cookies = append(cookies, k+"="+v)
	}
	header := http.Header{
		"Content-Type":    {form.FormDataContentType()},
		"Cookie":          {strings.Join(cookies, "; ")},
		"Referer":         {apiBase + "/di"},
		"User-Agent":      {eapiUA},
		"Accept-Language": {"zh-CN,zh;q=0.8"},
	}
	for _, origin := range clientLogOrigins {
		reached := false
		reached, err = postClientLog(ctx, origin, header, body.Bytes(), name)
		if reached || ctx.Err() != nil {
			break
		}
	}
	return err
}

// postClientLog uploads body, the file name, to origin. reached reports
// whether there was a connection to send it on.
func postClientLog(ctx context.Context, origin string, header http.Header, body []byte, name string) (reached bool, err error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// Once connected it may take its time, so only connecting is cut short.
	var mu sync.Mutex
	connected := false
	defer time.AfterFunc(clientLogDial, func() {
		mu.Lock()
		defer mu.Unlock()
		if !connected {
			cancel()
		}
	}).Stop()
	trace := &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) {
		mu.Lock()
		defer mu.Unlock()
		connected = true
	}}
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), "POST", origin+"/api/clientlog/encrypt/upload?multiupload=true", bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	req.Header = header.Clone()
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		mu.Lock()
		defer mu.Unlock()
		if !connected {
			return false, &playbackError{kind: "log host unreachable"}
		}
		return true, err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return true, &playbackError{kind: "http", code: res.StatusCode}
	}
	text, err := io.ReadAll(res.Body)
	if err != nil {
		return true, err
	}
	var receipt struct {
		Code int             `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(text, &receipt); err != nil {
		return true, err
	}
	if receipt.Code != 200 {
		return true, &playbackError{kind: "api", code: receipt.Code}
	}
	// Code 200 says that the request was fine; the receipt, that the file was.
	var data struct {
		Files []string `json:"successfiles"`
	}
	if json.Unmarshal(receipt.Data, &data) != nil || !slices.Contains(data.Files, name) {
		return true, &playbackError{kind: "log file not accepted", code: receipt.Code}
	}
	return true, nil
}

// named is the session whose device has its name.
var named struct {
	sync.Mutex
	session string
}

// NameDevice names this device in the account, once for each session, so
// its plays show where they are from. A failure does not affect the plays.
func (r *PlaybackReporter) NameDevice(ctx context.Context) error {
	session := cookieValue(r.cookies, "MUSIC_U")
	if session == "" {
		return &playbackError{kind: "login_required"}
	}
	named.Lock()
	done := named.session == session
	named.Unlock()
	if done {
		return nil
	}
	client := map[string]string{"mobilename": scrobbleDevice}
	for k, v := range eapiClient {
		client[k] = v
	}
	var res struct {
		Code int `json:"code"`
	}
	err := eapiPostWithJar(ctx, "/api/deviceinfo/center/upload", map[string]any{"deviceName": scrobbleDevice}, &res, eapiDomain, client, eapiUA, r.cookies, nil)
	if err != nil {
		return err
	}
	if res.Code != 200 {
		return &playbackError{kind: "api", code: res.Code}
	}
	named.Lock()
	named.session = session
	named.Unlock()
	return nil
}

// playbackError contains only safe diagnostics, never upstream bodies or cookies.
type playbackError struct {
	kind string
	code int
}

func (e *playbackError) Error() string { return fmt.Sprintf("netease: %s %d", e.kind, e.code) }

// PlaybackFailure is safe to show in diagnostic logs, even for transport errors
// whose original text can contain a URL or details supplied by the server.
func PlaybackFailure(err error) string {
	var failure *playbackError
	if errors.As(err, &failure) {
		return failure.Error()
	}
	if errors.Is(err, context.Canceled) {
		return "cancelled"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout (acceptance unknown)"
	}
	var network net.Error
	if errors.As(err, &network) {
		return "network error (acceptance unknown)"
	}
	return "invalid response or request (acceptance unknown)"
}
