package netease

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// NoticeKind is which part of the message center a notification belongs to.
type NoticeKind int

const (
	NoticeUnknown NoticeKind = iota
	NoticeComment
	NoticeMention
	NoticeSystem
	NoticeLike
	NoticeFollow
)

// Notification is one message-center row: who acted, what they did, and
// the music or page it can open where NetEase names one.
type Notification struct {
	ID           int64
	Kind         NoticeKind
	User         User
	Time         int64 // Unix milliseconds
	Action       string
	Text         string
	Quote        string
	ResourceName string
	SongID       int64
	AlbumID      int64
	PlaylistID   int64
	ArtistID     int64
	ProgramID    int64
	RadioID      int64
	MVID         int64
	EventID      int64
	UserID       int64
	ThreadID     string
	Content      MessageContent
}

// MessageCount is the unread count of each message-center category.
type MessageCount struct {
	Private  int
	Comments int
	Mentions int
	Notices  int
}

func objectOf(raw json.RawMessage) (map[string]any, bool) {
	var m map[string]any
	if json.Unmarshal(raw, &m) == nil {
		return m, true
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return msgMap(s)
	}
	return nil, false
}

func number(v any) int64 {
	switch n := v.(type) {
	case float64:
		return int64(n)
	case int64:
		return n
	case int:
		return int64(n)
	case string:
		x, _ := strconv.ParseInt(n, 10, 64)
		return x
	}
	return 0
}

func firstNumber(m map[string]any, keys ...string) int64 {
	for _, k := range keys {
		if n := number(m[k]); n != 0 {
			return n
		}
	}
	return 0
}

func firstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

func mapValue(m map[string]any, keys ...string) map[string]any {
	for _, k := range keys {
		if sub, ok := m[k].(map[string]any); ok {
			return sub
		}
	}
	return nil
}

func userValue(m map[string]any, keys ...string) User {
	sub := mapValue(m, keys...)
	if sub == nil {
		return User{}
	}
	var u User
	raw, _ := json.Marshal(sub)
	json.Unmarshal(raw, &u)
	if u.UserID == 0 {
		u.UserID = firstNumber(sub, "userId", "id", "uid")
	}
	if u.Nickname == "" {
		u.Nickname = firstString(sub, "nickname", "name")
	}
	if u.AvatarURL == "" {
		u.AvatarURL = firstString(sub, "avatarUrl", "avatar", "picUrl")
	}
	if u.UserType == 0 {
		u.UserType = int(firstNumber(sub, "userType"))
	}
	return u
}

func applyThread(n *Notification, thread string) {
	if thread == "" {
		return
	}
	n.ThreadID = thread
	parts := strings.Split(thread, "_")
	if len(parts) == 0 {
		return
	}
	id := number(parts[len(parts)-1])
	if strings.HasPrefix(thread, "A_EV_2_") && len(parts) > 3 {
		// Event threads name both the event and its author:
		// A_EV_2_<event>_<author>.
		id = number(parts[3])
	}
	switch {
	case strings.HasPrefix(thread, "R_SO_4_"):
		n.SongID = id
	case strings.HasPrefix(thread, "R_AL_3_"):
		n.AlbumID = id
	case strings.HasPrefix(thread, "A_PL_0_"), strings.HasPrefix(thread, "R_PL_5_"):
		n.PlaylistID = id
	case strings.HasPrefix(thread, "A_DJ_1_"):
		n.ProgramID = id
	case strings.HasPrefix(thread, "R_MV_5_"):
		n.MVID = id
	case strings.HasPrefix(thread, "A_EV_2_"):
		n.EventID = id
	}
}

func applyResource(n *Notification, typ, id int64) {
	if id == 0 {
		return
	}
	switch typ {
	case 0:
		n.SongID = id
		n.ThreadID = "R_SO_4_" + strconv.FormatInt(id, 10)
	case 1:
		n.MVID = id
		n.ThreadID = "R_MV_5_" + strconv.FormatInt(id, 10)
	case 2:
		n.PlaylistID = id
		n.ThreadID = "A_PL_0_" + strconv.FormatInt(id, 10)
	case 3:
		n.AlbumID = id
		n.ThreadID = "R_AL_3_" + strconv.FormatInt(id, 10)
	case 4:
		n.ProgramID = id
		n.ThreadID = "A_DJ_1_" + strconv.FormatInt(id, 10)
	case 6:
		n.EventID = id
		n.ThreadID = "A_EV_2_" + strconv.FormatInt(id, 10)
	}
}

func applyContent(n *Notification, ct MessageContent) {
	if n.Content.Text == "" && !n.Content.HasCard() {
		n.Content = ct
	} else {
		n.Content.merge(ct)
	}
	if n.Text == "" && ct.Text != n.Action {
		n.Text = ct.Text
	}
	for _, pair := range []struct {
		dst *int64
		src int64
	}{{&n.SongID, ct.SongID}, {&n.AlbumID, ct.AlbumID}, {&n.PlaylistID, ct.PlaylistID}, {&n.ArtistID, ct.ArtistID}, {&n.ProgramID, ct.ProgramID}, {&n.RadioID, ct.RadioID}, {&n.MVID, ct.MVID}} {
		if *pair.dst == 0 {
			*pair.dst = pair.src
		}
	}
}

func finishNotification(n *Notification, m map[string]any) {
	if n.ID == 0 {
		n.ID = firstNumber(m, "commentId", "id", "noticeId", "forwardId")
	}
	if n.Time == 0 {
		n.Time = firstNumber(m, "time", "eventTime", "createTime", "noticeTime")
	}
	if n.User.UserID == 0 {
		n.User = userValue(m, "user", "fromUser", "sender")
	}
	if n.Text == "" {
		n.Text = firstString(m, "content", "msg", "text", "comment")
	}
	if n.ResourceName == "" {
		n.ResourceName = firstString(m, "resourceName", "resourceTitle", "title")
	}
	applyThread(n, firstString(m, "threadId", "thread", "resourceThreadId"))
	// resourceType 0 is a song, so it cannot be found by firstNumber,
	// which treats zero as missing.
	resourceType, hasResourceType := m["resourceType"]
	if !hasResourceType {
		resourceType = m["type"]
	}
	applyResource(n, number(resourceType), firstNumber(m, "resourceId", "rid"))
	for _, key := range []string{"json", "contentJson", "notice"} {
		if s, ok := m[key].(string); ok && s != "" {
			applyContent(n, decodeMessage(s))
		}
	}
	// A decoded notice is itself a loosely typed card: its playlist,
	// album, song or program object sits beside the action rather than in
	// another JSON string.
	applyContent(n, decodeMap(m, 0))
}

// decodeCommentNotification reads one row of the account's comment
// notifications, whose resource fields NetEase has renamed over time.
func decodeCommentNotification(raw json.RawMessage) Notification {
	m, ok := objectOf(raw)
	if !ok {
		return Notification{Kind: NoticeComment}
	}
	n := Notification{Kind: NoticeComment, Action: "评论了你"}
	n.Quote = firstString(m, "beRepliedContent", "beRepliedMsg", "replyContent")
	if n.Quote == "" {
		if arr, ok := m["beReplied"].([]any); ok && len(arr) > 0 {
			if first, ok := arr[0].(map[string]any); ok {
				n.Quote = firstString(first, "content", "msg")
			}
		}
	}
	if n.Quote != "" {
		n.Action = "回复了你"
	}
	finishNotification(&n, m)
	return n
}

// decodeMentionNotification reads one @-me forward, whose shared object is
// usually packed in the event's JSON string.
func decodeMentionNotification(raw json.RawMessage) Notification {
	m, ok := objectOf(raw)
	if !ok {
		return Notification{Kind: NoticeMention}
	}
	n := Notification{Kind: NoticeMention, Action: "提到了你"}
	finishNotification(&n, m)
	return n
}

// typedNoticeResource copies the object a system notice is about into the
// notification's openable resource fields.
func typedNoticeResource(n *Notification, kind string, m map[string]any) {
	if m == nil {
		return
	}
	id := firstNumber(m, "id", "programId", "radioId")
	name := firstString(m, "name", "title", "mainTitle")
	if n.ResourceName == "" {
		n.ResourceName = name
	}
	switch kind {
	case "playlist":
		if n.PlaylistID == 0 {
			n.PlaylistID = id
		}
	case "program":
		if n.ProgramID == 0 {
			n.ProgramID = id
		}
		if radio := mapValue(m, "radio", "djRadio"); radio != nil && n.RadioID == 0 {
			n.RadioID = firstNumber(radio, "id", "radioId")
		}
	case "radio":
		if n.RadioID == 0 {
			n.RadioID = id
		}
	case "event":
		if n.EventID == 0 {
			n.EventID = id
		}
	}
}

// applySystemNoticeType reads the numeric type NetEase's notices carry.
// The web client's own mapping names 1 a note like, 2 and 3 playlist
// collection and share, 4 and 5 program share and collection, 6 a comment
// like, 7 a program like, 8 a radio subscription, 9 a topic like and 10 a
// general notice.
func applySystemNoticeType(n *Notification, m map[string]any, typ int64) {
	action := ""
	switch typ {
	case 1:
		action = "赞了你的笔记"
	case 2:
		action = "收藏了你的歌单"
	case 3:
		action = "分享了你的歌单"
	case 4:
		action = "分享了你的节目"
	case 5:
		action = "收藏了你的节目"
	case 6:
		action = "赞了你的评论"
	case 7:
		action = "赞了你的节目"
	case 8:
		action = "订阅了你的电台"
	case 9:
		action = "赞了你的专栏文章"
	}
	if action != "" {
		n.Action = action
	}
	switch typ {
	case 1, 6, 7, 9:
		n.Kind = NoticeLike
	case 8:
		n.Kind = NoticeFollow
	}
	switch typ {
	case 1:
		track := mapValue(m, "track")
		typedNoticeResource(n, "event", track)
		if n.Text == "" && track != nil {
			n.Text = firstString(track, "msg", "text", "title")
		}
		if track != nil {
			if s := firstString(track, "json"); s != "" {
				applyContent(n, decodeMessage(s))
			}
		}
	case 2, 3:
		typedNoticeResource(n, "playlist", mapValue(m, "playlist"))
	case 4, 5, 7:
		typedNoticeResource(n, "program", mapValue(m, "program"))
	case 6:
		if comment := mapValue(m, "comment"); comment != nil {
			if n.Text == "" {
				n.Text = firstString(comment, "content", "msg", "text")
			}
			applyThread(n, firstString(comment, "threadId", "thread"))
		}
	case 8:
		typedNoticeResource(n, "radio", mapValue(m, "djRadio", "radio"))
	case 9:
		typedNoticeResource(n, "", mapValue(m, "topic"))
	case 10:
		if general := mapValue(m, "generalNotice"); general != nil {
			if action := firstString(general, "actionDesc", "action", "title"); action != "" {
				n.Action = action
			}
			if n.Text == "" {
				n.Text = firstString(general, "content", "text", "description")
			}
			if link := firstString(general, "webUrl", "url", "linkUrl"); link != "" {
				applyContent(n, MessageContent{Link: link})
			}
		}
	}
}

// decodeSystemNotification reads one notice whose actual payload is often
// itself JSON in the notice string, or already an object there. Likes and
// follows are separated by their numeric type or action text when NetEase
// does not give a stable kind.
func decodeSystemNotification(raw json.RawMessage) Notification {
	m, ok := objectOf(raw)
	if !ok {
		return Notification{Kind: NoticeSystem}
	}
	n := Notification{Kind: NoticeSystem, Action: "通知"}
	outerID, outerTime := firstNumber(m, "id", "noticeId"), firstNumber(m, "time", "noticeTime")
	outerUser := userValue(m, "user", "fromUser", "sender")
	var inner map[string]any
	switch notice := m["notice"].(type) {
	case string:
		inner, _ = msgMap(notice)
	case map[string]any:
		inner = notice
	}
	if inner != nil {
		if _, ok := inner["id"]; !ok && outerID != 0 {
			inner["id"] = float64(outerID)
		}
		if _, ok := inner["time"]; !ok && outerTime != 0 {
			inner["time"] = float64(outerTime)
		}
		m = inner
	}
	noticeType := firstNumber(m, "type")
	// type means the notice's kind here, not the resource type finishNotification
	// looks for in comment payloads. Copy the shallow object before taking it
	// out so the notice kind cannot be mistaken for a resource kind.
	typed := make(map[string]any, len(m))
	for k, v := range m {
		typed[k] = v
	}
	delete(typed, "type")
	m = typed

	n.Action = firstString(m, "action", "title", "msg")
	n.Text = firstString(m, "content", "text", "description")
	applySystemNoticeType(&n, m, noticeType)
	if n.Action == "通知" || n.Action == "" {
		n.Action = firstString(m, "msg", "typeDesc")
	}
	joined := n.Action + " " + n.Text + " " + firstString(m, "msg")
	switch {
	case strings.Contains(joined, "赞"):
		n.Kind = NoticeLike
	case strings.Contains(joined, "关注") || strings.Contains(joined, "粉丝"):
		n.Kind = NoticeFollow
	}
	finishNotification(&n, m)
	if n.User.UserID == 0 {
		n.User = outerUser
	}
	if n.Action == "" {
		n.Action = "通知"
	}
	if n.Text == n.Action {
		n.Text = ""
	}
	return n
}

func decodeRows(rows []json.RawMessage, decode func(json.RawMessage) Notification) ([]Notification, int64) {
	out := make([]Notification, 0, len(rows))
	var last int64
	for _, raw := range rows {
		n := decode(raw)
		out = append(out, n)
		if n.Time > 0 {
			last = n.Time
		}
	}
	return out, last
}

func socialError(path string, res apiError) error {
	if res.Code == 200 {
		return nil
	}
	return fmt.Errorf("netease: %s: code %d %s", path, res.Code, firstNonEmpty(res.Message, res.Msg))
}

// CommentNotifications returns the listener's comment notifications from
// before a time in Unix milliseconds (0 or -1 for the latest), and the
// cursor to continue from.
func CommentNotifications(uid int64, limit int, before int64) (items []Notification, last int64, more bool, err error) {
	var res struct {
		apiError
		Comments []json.RawMessage `json:"comments"`
		Data     struct {
			Comments []json.RawMessage `json:"comments"`
			More     bool              `json:"more"`
			HasMore  bool              `json:"hasMore"`
		} `json:"data"`
		More     bool  `json:"more"`
		HasMore  bool  `json:"hasMore"`
		LastTime int64 `json:"lasttime"`
	}
	if before == 0 {
		before = -1
	}
	data := map[string]any{"uid": uid, "beforeTime": before, "limit": limit, "total": "true"}
	path := "/api/v1/user/comments/" + strconv.FormatInt(uid, 10)
	if err := weapiPost(path, data, &res); err != nil {
		return nil, 0, false, err
	}
	if err := socialError("comment notifications", res.apiError); err != nil {
		return nil, 0, false, err
	}
	rows := res.Comments
	if len(rows) == 0 {
		rows = res.Data.Comments
	}
	items, last = decodeRows(rows, decodeCommentNotification)
	if res.LastTime != 0 {
		last = res.LastTime
	}
	more = (res.More || res.HasMore || res.Data.More || res.Data.HasMore) && len(rows) > 0
	return items, last, more, nil
}

// MentionNotifications returns notifications that mention the listener,
// paginated by offset.
func MentionNotifications(limit, offset int) (items []Notification, more bool, err error) {
	var res struct {
		apiError
		Forwards []json.RawMessage `json:"forwards"`
		Msgs     []json.RawMessage `json:"msgs"`
		More     bool              `json:"more"`
		HasMore  bool              `json:"hasMore"`
	}
	data := map[string]any{"limit": limit, "offset": offset, "total": "true"}
	if err := weapiPost("/api/forwards/get", data, &res); err != nil {
		return nil, false, err
	}
	if err := socialError("mention notifications", res.apiError); err != nil {
		return nil, false, err
	}
	rows := res.Forwards
	if len(rows) == 0 {
		rows = res.Msgs
	}
	items, _ = decodeRows(rows, decodeMentionNotification)
	more = (res.More || res.HasMore) && len(rows) > 0
	return items, more, nil
}

// SystemNotifications returns system and interaction notices from before
// a time in Unix milliseconds (0 or -1 for the latest), with the cursor to
// continue from.
func SystemNotifications(limit int, before int64) (items []Notification, last int64, more bool, err error) {
	var res struct {
		apiError
		Notices  []json.RawMessage `json:"notices"`
		More     bool              `json:"more"`
		HasMore  bool              `json:"hasMore"`
		LastTime int64             `json:"lasttime"`
	}
	if before == 0 {
		before = -1
	}
	data := map[string]any{"limit": limit, "time": before, "total": "true"}
	if err := weapiPost("/api/msg/notices", data, &res); err != nil {
		return nil, 0, false, err
	}
	if err := socialError("system notifications", res.apiError); err != nil {
		return nil, 0, false, err
	}
	items, last = decodeRows(res.Notices, decodeSystemNotification)
	if res.LastTime != 0 {
		last = res.LastTime
	}
	more = (res.More || res.HasMore) && len(res.Notices) > 0
	return items, last, more, nil
}

// decodeMessageCounts reads the message-center counts across the names web
// and desktop responses have used.
func decodeMessageCounts(raw json.RawMessage) MessageCount {
	m, ok := objectOf(raw)
	if !ok {
		return MessageCount{}
	}
	return MessageCount{
		Private:  int(firstNumber(m, "newMsgCount", "msg", "private", "privateMsg")),
		Comments: int(firstNumber(m, "comment", "comments", "newCommentCount", "commentCount")),
		Mentions: int(firstNumber(m, "at", "atCount", "forward", "forwards", "newAtCount")),
		Notices:  int(firstNumber(m, "notice", "notices", "noticeCount", "newNoticeCount")),
	}
}

// MessageCounts returns how much of each message category is unread.
func MessageCounts() (MessageCount, error) {
	var raw json.RawMessage
	if err := weapiPost("/api/pl/count", map[string]any{}, &raw); err != nil {
		return MessageCount{}, err
	}
	return decodeMessageCounts(raw), nil
}

// UserRelation is a person in a follow or follower list, with the
// listener's relationship to them as NetEase reports it.
type UserRelation struct {
	User
	Mutual   bool  `json:"mutual"`   // they and the listener follow each other
	Followed bool  `json:"followed"` // the listener follows them
	Time     int64 `json:"time"`     // Unix milliseconds, the followers cursor
}

func relationRows(raw []json.RawMessage) []UserRelation {
	out := make([]UserRelation, 0, len(raw))
	for _, row := range raw {
		var u UserRelation
		if json.Unmarshal(row, &u) == nil && u.UserID != 0 {
			out = append(out, u)
		}
	}
	return out
}

// UserFollows returns the accounts uid follows, paginated by offset.
func UserFollows(uid int64, limit, offset int) (people []UserRelation, more bool, err error) {
	var res struct {
		apiError
		Follow  []json.RawMessage `json:"follow"`
		Data    []json.RawMessage `json:"data"`
		More    bool              `json:"more"`
		HasMore bool              `json:"hasMore"`
	}
	data := map[string]any{"limit": limit, "offset": offset, "order": true}
	path := "/api/user/getfollows/" + strconv.FormatInt(uid, 10)
	if err := weapiPost(path, data, &res); err != nil {
		return nil, false, err
	}
	if err := socialError("follows", res.apiError); err != nil {
		return nil, false, err
	}
	rows := res.Follow
	if len(rows) == 0 {
		rows = res.Data
	}
	return relationRows(rows), (res.More || res.HasMore) && len(rows) > 0, nil
}

// UserFolloweds returns uid's followers, paginated by offset. Unlike the
// following list, this endpoint answers only at its query-addressed path;
// the userId in the path returns NetEase's 301 system error.
func UserFolloweds(uid int64, limit, offset int) (people []UserRelation, more bool, err error) {
	var res struct {
		apiError
		Followeds []json.RawMessage `json:"followeds"`
		Data      []json.RawMessage `json:"data"`
		More      bool              `json:"more"`
		HasMore   bool              `json:"hasMore"`
	}
	q := url.Values{
		"userId":    {strconv.FormatInt(uid, 10)},
		"limit":     {strconv.Itoa(limit)},
		"offset":    {strconv.Itoa(offset)},
		"getcounts": {"true"},
	}
	if err := get("/api/user/getfolloweds", q, &res); err != nil {
		return nil, false, err
	}
	if err := socialError("followers", res.apiError); err != nil {
		return nil, false, err
	}
	rows := res.Followeds
	if len(rows) == 0 {
		rows = res.Data
	}
	return relationRows(rows), (res.More || res.HasMore) && len(rows) > 0, nil
}

// FollowUser follows uid for the listener, or unfollows them.
func FollowUser(uid int64, follow bool) error {
	action := "delfollow"
	if follow {
		action = "follow"
	}
	path := "/api/user/" + action + "/" + strconv.FormatInt(uid, 10)
	var res apiError
	if err := weapiPost(path, map[string]any{}, &res); err != nil {
		return err
	}
	return socialError(action, res)
}

// ResourceLike likes a resource thread, or unlikes it. Events use their
// complete thread ID, as NetEase's own resource-like request does.
func ResourceLike(thread string, like bool) error {
	action := "unlike"
	if like {
		action = "like"
	}
	path := "/api/resource/" + action
	var res apiError
	if err := weapiPost(path, map[string]any{"threadId": thread}, &res); err != nil {
		return err
	}
	return socialError("resource "+action, res)
}
