package netease

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// Notifications decode the loosely shaped comment, mention and system
// payloads into routes the app can open, including nested notice JSON.
func TestNotificationDecode(t *testing.T) {
	comment := decodeCommentNotification(json.RawMessage(`{
		"commentId":91,"time":1700000000000,
		"user":{"userId":7,"nickname":"乐迷","avatarUrl":"a"},
		"content":"这句词真好","beRepliedContent":"原评论",
		"resourceType":3,"resourceId":42,"resourceName":"叶惠美"
	}`))
	if comment.Kind != NoticeComment || comment.ID != 91 || comment.User.UserID != 7 || comment.AlbumID != 42 || comment.ThreadID != "R_AL_3_42" || comment.Text != "这句词真好" || comment.Quote != "原评论" {
		t.Fatalf("comment decoded as %+v", comment)
	}

	mention := decodeMentionNotification(json.RawMessage(`{
		"id":12,"eventTime":1700000100000,
		"user":{"userId":8,"nickname":"朋友","avatarUrl":"b"},
		"json":"{\"msg\":\"@你 来听这张专辑\",\"album\":{\"id\":43,\"name\":\"范特西\"}}"
	}`))
	if mention.Kind != NoticeMention || mention.User.UserID != 8 || mention.AlbumID != 43 || mention.Text == "" {
		t.Fatalf("mention decoded as %+v", mention)
	}

	notice := decodeSystemNotification(json.RawMessage(`{
		"id":13,"time":1700000200000,
		"notice":"{\"user\":{\"userId\":9,\"nickname\":\"同好\",\"avatarUrl\":\"c\"},\"type\":6,\"msg\":\"赞了你的评论\",\"content\":\"很赞同\",\"resourceType\":0,\"resourceId\":44,\"resourceName\":\"晴天\"}"
	}`))
	if notice.Kind != NoticeLike || notice.User.UserID != 9 || notice.SongID != 44 || notice.Text != "很赞同" || notice.Action != "赞了你的评论" {
		t.Fatalf("notice decoded as %+v", notice)
	}
}

// Notification requests use their own cursor names: beforeTime for
// comments, offset for mentions and time for system notices.
func TestNotificationEndpointsSendCursors(t *testing.T) {
	old := httpClient
	defer func() { httpClient = old }()
	oldSecret := weapiSecret
	defer func() { weapiSecret = oldSecret }()
	weapiSecret = func() string { return "abcdefghijklmnop" }
	type call struct {
		path string
		data map[string]any
	}
	calls := make(chan call, 3)
	httpClient = &http.Client{Jar: sessionJar(nil), Transport: weapiTransport(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(b))
		data := sealedData(t, form.Get("params"))
		calls <- call{r.URL.Path, data}
		body := `{"code":200}`
		switch r.URL.Path {
		case "/weapi/v1/user/comments/42":
			body = `{"code":200,"comments":[],"more":false}`
		case "/weapi/forwards/get":
			body = `{"code":200,"forwards":[],"more":false}`
		case "/weapi/msg/notices":
			body = `{"code":200,"notices":[],"more":false}`
		}
		return &http.Response{StatusCode: 200, Status: "200 OK", Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}

	if _, _, _, err := CommentNotifications(42, 30, 1234); err != nil {
		t.Fatal(err)
	}
	if got := <-calls; got.path != "/weapi/v1/user/comments/42" || got.data["beforeTime"] != float64(1234) || got.data["limit"] != float64(30) {
		t.Fatalf("comment request %+v", got)
	}
	if _, _, err := MentionNotifications(30, 60); err != nil {
		t.Fatal(err)
	}
	if got := <-calls; got.path != "/weapi/forwards/get" || got.data["offset"] != float64(60) {
		t.Fatalf("mention request %+v", got)
	}
	if _, _, _, err := SystemNotifications(30, 5678); err != nil {
		t.Fatal(err)
	}
	if got := <-calls; got.path != "/weapi/msg/notices" || got.data["time"] != float64(5678) {
		t.Fatalf("notice request %+v", got)
	}
}

// Message count decoding accepts the count names the message center has
// used across web and desktop responses.
func TestMessageCountDecode(t *testing.T) {
	counts := decodeMessageCounts(json.RawMessage(`{"newMsgCount":3,"comment":2,"at":4,"notice":5}`))
	if counts.Private != 3 || counts.Comments != 2 || counts.Mentions != 4 || counts.Notices != 5 {
		t.Fatalf("counts %+v", counts)
	}
}

func sealedData(t *testing.T, params string) map[string]any {
	t.Helper()
	inner := string(unseal(t, params, weapiSecret()))
	var out map[string]any
	if err := json.Unmarshal(unseal(t, inner, weapiPresetKey), &out); err != nil {
		t.Fatalf("params did not open: %v", err)
	}
	return out
}
