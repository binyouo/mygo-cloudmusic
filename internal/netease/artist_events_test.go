package netease

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

// An event's content comes as a string of JSON, sharing a song in the old
// shape, or passing on another event, whose words show with its poster's.
func TestDecodeEvent(t *testing.T) {
	c := decodeEvent(`{"msg":"新歌","song":{"id":1,"name":"演员","artists":[{"id":5781,"name":"薛之谦"}],"album":{"id":2,"name":"绅士","picUrl":"p"},"duration":261000}}`)
	if c.Msg != "新歌" || c.Song == nil || c.Song.ArtistNames() != "薛之谦" || c.Song.Album.ID != 2 || c.Song.Duration != 261000 {
		t.Fatalf("song: %+v %+v", c, c.Song)
	}
	c = decodeEvent(`{"msg":"转发","event":{"user":{"nickname":"某人"},"json":"{\"msg\":\"原话\"}"}}`)
	if c.Forwarded != "某人：原话" {
		t.Fatalf("forwarded %q", c.Forwarded)
	}
	if c := decodeEvent(`{"msg":"看","mv":{"id":3}}`); !c.Video {
		t.Fatal("an MV isn't a video")
	}
}

// A followed-feed event carries the thread NetEase likes and comments by,
// and whether the listener already liked it.
func TestEventThreadAndLikedDecode(t *testing.T) {
	old := httpClient
	defer func() { httpClient = old }()
	httpClient = &http.Client{Transport: weapiTransport(func(r *http.Request) (*http.Response, error) {
		body := `{"code":200,"event":[{"id":11,"threadId":"A_EV_2_123_77","eventTime":1700000000000,"user":{"userId":123,"nickname":"朋友"},"json":"{\"msg\":\"hi\"}","info":{"likedCount":2,"commentCount":1,"shareCount":0,"liked":true}}],"lasttime":1,"more":true}`
		return &http.Response{StatusCode: 200, Status: "200 OK", Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}
	events, _, _, err := FollowFeed(1, -1)
	if err != nil || len(events) != 1 {
		t.Fatalf("feed %v %+v", events, err)
	}
	if events[0].ThreadID != "A_EV_2_123_77" || !events[0].Liked {
		t.Fatalf("event thread %+v", events[0])
	}
}

// A picture opens whole from its origin over https, or from its square
// where the event gives no other.
func TestEventPictureWhole(t *testing.T) {
	var e Event
	if err := json.Unmarshal([]byte(`{"pics":[{"squareUrl":"http://p1/s.jpg","originUrl":"http://p1/o.jpg","width":1200,"height":900},{"squareUrl":"http://p1/s2.jpg"}]}`), &e); err != nil {
		t.Fatal(err)
	}
	if got := e.Pictures[0]; got.Whole() != "https://p1/o.jpg" || got.Width != 1200 || got.Height != 900 {
		t.Fatalf("whole %q of %+v", got.Whole(), got)
	}
	if got := e.Pictures[1].Whole(); got != "https://p1/s2.jpg?param=1200y1200" {
		t.Fatalf("fallback %q", got)
	}
}
