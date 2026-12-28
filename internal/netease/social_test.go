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

	eventComment := decodeCommentNotification(json.RawMessage(`{"commentId":92,"time":1700000001000,"threadId":"A_EV_2_6559519868_32953014"}`))
	if eventComment.EventID != 6559519868 {
		t.Fatalf("event thread decoded as %+v", eventComment)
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

	playlistNotice := decodeSystemNotification(json.RawMessage(`{
		"id":14,"time":1700000300000,
		"notice":"{\"playlist\":{\"id\":153503871,\"name\":\"深夜歌单\"},\"type\":2,\"user\":{\"userId\":10,\"nickname\":\"收藏者\"},\"msg\":\"收藏了你的歌单\"}"
	}`))
	if playlistNotice.PlaylistID != 153503871 || playlistNotice.User.UserID != 10 || playlistNotice.Text == playlistNotice.Action {
		t.Fatalf("playlist notice decoded as %+v", playlistNotice)
	}
}

// System notices carry a numeric type rather than an action sentence; the
// type decides whether the row is a like, a collection, a share or a
// subscription, and the notice object can arrive already decoded.
func TestSystemNotificationTypedActions(t *testing.T) {
	like := decodeSystemNotification(json.RawMessage(`{
		"id":21,"time":1700000400000,
		"notice":{"type":6,"user":{"userId":11,"nickname":"同好"},"comment":{"content":"很赞同","threadId":"R_SO_4_44"}}
	}`))
	if like.Kind != NoticeLike || like.Action != "赞了你的评论" || like.Text != "很赞同" || like.SongID != 44 {
		t.Fatalf("typed like decoded as %+v", like)
	}

	playlist := decodeSystemNotification(json.RawMessage(`{
		"id":22,"time":1700000500000,
		"notice":"{\"type\":2,\"user\":{\"userId\":12,\"nickname\":\"收藏者\"},\"playlist\":{\"id\":55,\"name\":\"深夜歌单\"}}"
	}`))
	if playlist.Action != "收藏了你的歌单" || playlist.PlaylistID != 55 || playlist.ResourceName != "深夜歌单" {
		t.Fatalf("typed playlist notice decoded as %+v", playlist)
	}

	program := decodeSystemNotification(json.RawMessage(`{
		"id":23,"time":1700000600000,
		"notice":"{\"type\":8,\"user\":{\"userId\":13,\"nickname\":\"听众\"},\"djRadio\":{\"id\":66,\"name\":\"夜航电台\"}}"
	}`))
	if program.Action != "订阅了你的电台" || program.RadioID != 66 || program.ResourceName != "夜航电台" {
		t.Fatalf("typed radio notice decoded as %+v", program)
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

// Follow pages decode the people in them and send the pagination offset
// each endpoint expects. The followers endpoint answers only at its
// query-addressed path; putting the user ID in the path returns 301.
func TestUserRelationPages(t *testing.T) {
	old := httpClient
	defer func() { httpClient = old }()
	oldSecret := weapiSecret
	defer func() { weapiSecret = oldSecret }()
	weapiSecret = func() string { return "abcdefghijklmnop" }
	type call struct {
		method string
		path   string
		query  url.Values
		data   map[string]any
	}
	calls := make(chan call, 2)
	httpClient = &http.Client{Jar: sessionJar(nil), Transport: weapiTransport(func(r *http.Request) (*http.Response, error) {
		made := call{method: r.Method, path: r.URL.Path, query: r.URL.Query()}
		body := `{"code":200,"follow":[],"more":false}`
		if r.URL.Path == "/api/user/getfolloweds" {
			made.query = r.URL.Query()
			body = `{"code":200,"followeds":[{"userId":8,"nickname":"粉丝","avatarUrl":"a","signature":"签名","mutual":true,"followed":true,"time":99}],"more":true}`
		} else {
			b, _ := io.ReadAll(r.Body)
			form, _ := url.ParseQuery(string(b))
			made.data = sealedData(t, form.Get("params"))
		}
		calls <- made
		return &http.Response{StatusCode: 200, Status: "200 OK", Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}

	if _, _, err := UserFollows(42, 30, 60); err != nil {
		t.Fatal(err)
	}
	if got := <-calls; got.path != "/weapi/user/getfollows/42" || got.data["offset"] != float64(60) {
		t.Fatalf("follows request %+v", got)
	}
	people, more, err := UserFolloweds(42, 30, 60)
	if err != nil || !more || len(people) != 1 {
		t.Fatalf("followeds %v %+v %v", people, more, err)
	}
	if people[0].UserID != 8 || !people[0].Mutual || !people[0].Followed || people[0].Time != 99 {
		t.Fatalf("person %+v", people[0])
	}
	got := <-calls
	if got.method != "GET" || got.path != "/api/user/getfolloweds" || got.query.Get("userId") != "42" || got.query.Get("offset") != "60" {
		t.Fatalf("followeds request %+v", got)
	}
}

// Following a user and liking an event use the web endpoints NetEase's
// own clients use, carrying the target in their encrypted form.
func TestUserRelationActionsAndResourceLike(t *testing.T) {
	old := httpClient
	defer func() { httpClient = old }()
	oldSecret := weapiSecret
	defer func() { weapiSecret = oldSecret }()
	weapiSecret = func() string { return "abcdefghijklmnop" }
	type call struct {
		path string
		data map[string]any
	}
	calls := make(chan call, 2)
	httpClient = &http.Client{Jar: sessionJar(nil), Transport: weapiTransport(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(b))
		calls <- call{r.URL.Path, sealedData(t, form.Get("params"))}
		return &http.Response{StatusCode: 200, Status: "200 OK", Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"code":200}`)), Request: r}, nil
	})}

	if err := FollowUser(42, false); err != nil {
		t.Fatal(err)
	}
	if got := <-calls; got.path != "/weapi/user/delfollow/42" {
		t.Fatalf("unfollow request %+v", got)
	}
	if err := ResourceLike("A_EV_2_123_77", false); err != nil {
		t.Fatal(err)
	}
	got := <-calls
	if got.path != "/weapi/resource/unlike" || got.data["threadId"] != "A_EV_2_123_77" {
		t.Fatalf("resource unlike request %+v", got)
	}
}
