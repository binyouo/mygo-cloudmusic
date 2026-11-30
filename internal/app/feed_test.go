package app

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

// The desktop sidebar opens 动态, and its loaded feed asks for the next
// page when the footer shows.
func TestFeedDesktopEntryAndPagination(t *testing.T) {
	old := followFeed
	defer func() { followFeed = old }()
	requests := make(chan int64, 3)
	followFeed = func(_ int, before int64) ([]netease.Event, int64, bool, error) {
		requests <- before
		return nil, 0, false, nil
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1, Nickname: "听友"}
	a.feedEvents = []netease.Event{{ID: 9, ThreadID: "A_EV_2_9", Time: 1, User: netease.User{UserID: 2, Nickname: "朋友"}}}
	a.feedEvents[0].Info.LikedCount = 2
	a.feedPage.loaded, a.feedPage.more = true, true
	a.feedBefore = 100
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("动态"); err != nil {
		t.Fatal(err)
	}
	if a.route != (route{page: pageFeed}) {
		t.Fatalf("feed route %+v", a.route)
	}
	tt.Frame()
	if got := wait(t, requests, "the next feed page"); got != 100 {
		t.Fatalf("next page cursor %d", got)
	}
}

// Liking an event flips its heart and count at once, and a failed write
// restores both.
func TestEventLikeRollback(t *testing.T) {
	oldFeed, oldLike := followFeed, resourceLike
	defer func() { followFeed, resourceLike = oldFeed, oldLike }()
	followFeed = func(_ int, before int64) ([]netease.Event, int64, bool, error) {
		return nil, 0, false, nil
	}
	calls := make(chan bool, 2)
	resourceLike = func(thread string, like bool) error {
		if thread != "A_EV_2_9" {
			t.Errorf("liked thread %q", thread)
		}
		calls <- like
		return nil
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1, Nickname: "听友"}
	a.feedEvents = []netease.Event{{ID: 9, ThreadID: "A_EV_2_9", Time: 1, User: netease.User{UserID: 2, Nickname: "朋友"}}}
	a.feedEvents[0].Info.LikedCount = 2
	a.feedPage.loaded = true
	a.open(route{page: pageFeed})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("2 赞"); err != nil {
		t.Fatal(err)
	}
	e := &a.feedEvents[0]
	if !e.Liked || e.Info.LikedCount != 3 || !a.eventLikePending[9] {
		t.Fatalf("not optimistic: liked %v count %d pending %v", e.Liked, e.Info.LikedCount, a.eventLikePending)
	}
	if got := wait(t, calls, "the event like"); !got {
		t.Fatal("requested unlike instead of like")
	}
	a.finishEventLike(9, false, 2, errors.New("offline"))
	if e.Liked || e.Info.LikedCount != 2 || a.eventLikePending[9] {
		t.Fatalf("failed like did not roll back: liked %v count %d pending %v", e.Liked, e.Info.LikedCount, a.eventLikePending)
	}
}

// Event comments open their own thread inline, send replies with drafts
// preserved on failure, and switching events keeps each thread's state.
func TestEventCommentsThreadAndRetry(t *testing.T) {
	type request struct {
		thread, text string
		reply        int64
	}
	oldLoad, oldSend := threadComments, sendComment
	defer func() { threadComments, sendComment = oldLoad, oldSend }()
	loads := make(chan string, 4)
	threadComments = func(thread string, _, _ int) (*netease.Comments, error) {
		loads <- thread
		return &netease.Comments{}, nil
	}
	sends := make(chan request, 3)
	sendComment = func(thread, text string, reply int64) (*netease.Comment, error) {
		sends <- request{thread, text, reply}
		return nil, errors.New("offline")
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1, Nickname: "听友"}
	a.feedEvents = []netease.Event{
		{ID: 9, ThreadID: "A_EV_2_2_9", Time: 1, User: netease.User{UserID: 2, Nickname: "朋友"}},
		{ID: 10, ThreadID: "A_EV_2_2_10", Time: 2, User: netease.User{UserID: 3, Nickname: "另一位"}},
	}
	a.feedEvents[0].Info.CommentCount = 1
	a.feedEvents[1].Info.CommentCount = 2
	a.feedPage.loaded = true
	a.open(route{page: pageFeed})
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	if err := tt.Click("1 评论"); err != nil {
		t.Fatal(err)
	}
	if a.eventCommentOpen != 9 {
		t.Fatalf("opened event comments %d", a.eventCommentOpen)
	}
	if got := wait(t, loads, "the event comments"); got != "A_EV_2_2_9" {
		t.Fatalf("loaded thread %q", got)
	}
	cs := a.eventComments(&a.feedEvents[0])
	cs.loading = false
	cm := netease.Comment{ID: 33, Content: "在现场"}
	cm.User.Nickname = "乐迷"
	cs.appendPage(&netease.Comments{Latest: []netease.Comment{cm}, Total: 1})
	tt.Frame()
	if err := tt.Click("回复"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("动态评论"); err != nil {
		t.Fatal(err)
	}
	tt.Type("  同感  ")
	if err := tt.Click("发表评论"); err != nil {
		t.Fatal(err)
	}
	if got := wait(t, sends, "the event reply"); got != (request{"A_EV_2_2_9", "同感", 33}) {
		t.Fatalf("sent %+v", got)
	}
	a.commentSent(cs, nil, errors.New("offline"))
	if cs.draft != "  同感  " || cs.replyID != 33 || cs.sendErr == "" || cs.sending {
		t.Fatalf("lost failed reply: draft %q reply %d err %q sending %v", cs.draft, cs.replyID, cs.sendErr, cs.sending)
	}
	if err := tt.Click("1 评论"); err != nil {
		t.Fatal(err)
	}
	if a.eventCommentOpen != 0 {
		t.Fatal("clicking the open comment count did not close it")
	}
	if err := tt.Click("2 评论"); err != nil {
		t.Fatal(err)
	}
	if a.eventCommentOpen != 10 || a.eventComments(&a.feedEvents[1]) == cs || a.eventComments(&a.feedEvents[1]).draft != "" {
		t.Fatal("opening another event did not keep comment state separate")
	}
}

// On the phone the same event thread opens as a bottom sheet and closes
// without disturbing the feed.
func TestEventCommentsPhoneSheet(t *testing.T) {
	old := threadComments
	defer func() { threadComments = old }()
	loads := make(chan string, 2)
	threadComments = func(thread string, _, _ int) (*netease.Comments, error) {
		loads <- thread
		return &netease.Comments{}, nil
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.phone = true
	a.profile = &netease.Profile{UserID: 1, Nickname: "听友"}
	a.feedEvents = []netease.Event{{ID: 9, ThreadID: "A_EV_2_2_9", Time: 1, User: netease.User{UserID: 2, Nickname: "朋友"}}}
	a.feedEvents[0].Info.CommentCount = 1
	a.feedPage.loaded = true
	a.open(route{page: pageFeed})
	tt := ui.NewTesterWith(a.view, 390, 844, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()
	tapPhone(t, tt, "1 评论")
	if got := wait(t, loads, "the event comments"); got != "A_EV_2_2_9" {
		t.Fatalf("loaded thread %q", got)
	}
	tt.Frame()
	if _, ok := tt.Find("动态评论正文"); !ok {
		t.Fatal("the event comment sheet did not show its composer")
	}
	tapPhone(t, tt, "关闭评论")
	tt.Advance(600)
	tt.Frame()
	if a.eventCommentOpen != 0 || a.route != (route{page: pageFeed}) {
		t.Fatalf("closing the sheet changed comments %d or route %+v", a.eventCommentOpen, a.route)
	}
}

// A comment that lands in an event's discussion also moves the count in
// the post's action row.
func TestEventCommentSentCountsInFeed(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.feedEvents = []netease.Event{{ID: 9, ThreadID: "A_EV_2_2_9"}}
	a.feedEvents[0].Info.CommentCount = 1
	cs := a.eventComments(&a.feedEvents[0])
	cs.draft, cs.sending = "同感", true
	a.commentSent(cs, &netease.Comment{ID: 4, Content: "同感"}, nil)
	if a.feedEvents[0].Info.CommentCount != 2 || cs.total != 1 || cs.draft != "" || cs.sending {
		t.Fatalf("sent comment left count %d total %d draft %q sending %v", a.feedEvents[0].Info.CommentCount, cs.total, cs.draft, cs.sending)
	}
}
