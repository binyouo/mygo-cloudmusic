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
