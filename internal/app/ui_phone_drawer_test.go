package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// tapPhoneAt lifts a finger where it went down, at x, y.
func tapPhoneAt(t *testing.T, tt *ui.Tester, x, y float32) {
	t.Helper()
	touch, ok := any(tt).(interface {
		FingerDown(float32, float32)
		FingerUp(float32, float32)
	})
	if !ok {
		t.Skip("the desktop MyGo snapshot has no touch input")
	}
	touch.FingerDown(x, y)
	touch.FingerUp(x, y)
	tt.Advance(time.Second)
	tt.Frame()
}

// phoneDrawerApp is a signed-in phone at the root of 我的 with one unread thread loaded.
func phoneDrawerApp(t *testing.T) (*app, *ui.Tester) {
	old := msgConversations
	t.Cleanup(func() { msgConversations = old })
	msgConversations = func(int64, int, int) ([]netease.Conversation, bool, error) { return nil, false, nil }
	a := newTestApp()
	a.phone, a.phoneTab = true, pageLibrary
	a.route = route{page: pageLibrary}
	a.profile = &netease.Profile{UserID: 1, Nickname: "我"}
	a.msgConvs = []netease.Conversation{{
		Peer:     netease.User{UserID: 9, Nickname: "灯"},
		Last:     netease.MessageContent{Text: "明天见"},
		LastTime: 1700000000000, Unread: 2,
	}}
	a.msgPage.loaded = true
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	return a, tt
}

// At a tab's root a short swipe springs back, a long one opens the drawer, and a thread in it opens its chat with the drawer closed.
func TestPhoneRootSwipeOpensDrawer(t *testing.T) {
	a, tt := phoneDrawerApp(t)
	dragPhone(t, tt, 140, 520, 60, 0)
	if a.phoneDrawer.X != 0 {
		t.Fatalf("a short swipe left the drawer at %.1f", a.phoneDrawer.X)
	}
	dragPhone(t, tt, 140, 520, 220, 0)
	if want := phoneDrawerWidth(390); a.phoneDrawer.X != want {
		t.Fatalf("a long swipe left the drawer at %.1f, want %.1f", a.phoneDrawer.X, want)
	}
	tapPhone(t, tt, "灯")
	tt.Advance(time.Second)
	tt.Frame()
	if a.route != (route{page: pageMessages, id: 9}) || len(a.history) != 1 || a.phoneDrawer.X != 0 {
		t.Fatalf("the thread left route %v, history %d, drawer %.1f", a.route, len(a.history), a.phoneDrawer.X)
	}
}

// A swipe left on the page beside the open drawer closes it, as a tap there does, without leaving the page.
func TestPhoneDrawerClosesFromPage(t *testing.T) {
	a, tt := phoneDrawerApp(t)
	dragPhone(t, tt, 140, 520, 220, 0)
	if a.phoneDrawer.X == 0 {
		t.Fatal("the swipe did not open the drawer")
	}
	dragPhone(t, tt, 370, 520, -200, 0)
	if a.phoneDrawer.X != 0 || a.route.page != pageLibrary {
		t.Fatalf("the swipe back left the drawer at %.1f on %v", a.phoneDrawer.X, a.route)
	}
	dragPhone(t, tt, 140, 520, 220, 0)
	// The dock lies over the page there; it lets the tap through to close.
	tapPhoneAt(t, tt, 372, 800)
	if a.phoneDrawer.X != 0 || a.route.page != pageLibrary || len(a.history) != 0 {
		t.Fatalf("the tap left the drawer at %.1f on %v", a.phoneDrawer.X, a.route)
	}
}

// The home avatar opens the drawer, whose 设置 row pushes Settings onto the tab.
func TestPhoneAvatarOpensDrawer(t *testing.T) {
	a, tt := phoneDrawerApp(t)
	a.settings = defaultSettings()
	a.phoneTab, a.route = pageHome, route{page: pageHome}
	a.daily = []netease.Track{{ID: 1, Name: "每日一"}}
	a.charts = []netease.Playlist{{ID: 7, Name: "飙升榜"}}
	tt.Frame()
	tapPhone(t, tt, "账户")
	tt.Advance(time.Second)
	tt.Frame()
	if a.phoneDrawer.X != phoneDrawerWidth(390) {
		t.Fatalf("the avatar left the drawer at %.1f", a.phoneDrawer.X)
	}
	tapPhone(t, tt, "设置")
	if a.route.page != pageSettings || len(a.history) != 1 || a.phoneDrawer.X != 0 {
		t.Fatalf("the settings row left route %v and drawer %.1f", a.route, a.phoneDrawer.X)
	}
}

// A swipe across a home shelf scrolls the shelf, while one from the screen's edge over it still opens the drawer.
func TestPhoneShelfSwipeKeepsDrawerShut(t *testing.T) {
	a := newTestApp()
	a.phone = true
	a.daily = []netease.Track{{ID: 1, Name: "每日一"}}
	a.featured = []netease.Playlist{{ID: 9, Name: "精选歌单"}}
	for i := range 8 {
		a.recPlaylists = append(a.recPlaylists, netease.Playlist{ID: int64(100 + i), Name: fmt.Sprintf("推荐歌单 %d", i+1)})
	}
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	card, ok := tt.Find("推荐歌单 2")
	if !ok {
		t.Fatal("the shelf has no second card")
	}
	y := card.Y + card.H/3
	dragPhone(t, tt, card.X+card.W/2, y, -160, 0)
	dragPhone(t, tt, card.X, y, 120, 0)
	if a.phoneDrawer.X != 0 {
		t.Fatalf("a swipe on the shelf opened the drawer to %.1f", a.phoneDrawer.X)
	}
	dragPhone(t, tt, 8, y, 260, 0)
	if a.phoneDrawer.X == 0 {
		t.Fatal("a swipe from the edge over the shelf did not open the drawer")
	}
}

// A swipe from the middle of a pushed page goes back, as one from its edge does.
func TestPhoneMidPageSwipeBack(t *testing.T) {
	a := newTestApp()
	a.phone, a.phoneTab = true, pageHome
	a.playlists[42] = &netease.Playlist{ID: 42, Name: "歌单甲", Tracks: []netease.Track{{ID: 11, Name: "第一首"}}}
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	a.open(route{page: pagePlaylist, id: 42})
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	dragPhone(t, tt, 180, 600, 50, 0)
	if a.route.page != pagePlaylist {
		t.Fatalf("a short pull popped to %v", a.route)
	}
	dragPhone(t, tt, 180, 600, 190, 0)
	if a.route.page != pageHome || len(a.history) != 0 || a.phoneDrawer.X != 0 {
		t.Fatalf("the swipe left %v with %d pages of history and drawer %.1f", a.route, len(a.history), a.phoneDrawer.X)
	}
}

// Saves the drawer halfway out and open, in light and dark, for a look at
// them; skipped unless NM_FRAMES is set.
func TestPhoneDrawerFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to inspect the phone drawer")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, dark := range []bool{false, true} {
		a, tt := phoneDrawerApp(t)
		tt.SetDark(dark)
		a.pl.Cue([]netease.Track{{ID: 31, Name: "正在播放的歌", Duration: 90000, Artists: []netease.Artist{{Name: "歌手甲"}}}})
		for i := range 3 {
			a.msgConvs = append(a.msgConvs, netease.Conversation{
				Peer:     netease.User{UserID: int64(20 + i), Nickname: fmt.Sprintf("好友 %d", i+1)},
				Last:     netease.MessageContent{Text: "这首歌真好听"},
				LastTime: 1700000000000,
			})
		}
		tt.Frame()
		save := func(name string) {
			t.Helper()
			if dark {
				name += "-dark"
			}
			f, err := os.Create(filepath.Join(dir, name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
		}
		finger := any(tt).(interface {
			FingerDown(float32, float32)
			FingerMove(float32, float32)
			FingerUp(float32, float32)
		})
		finger.FingerDown(120, 520)
		for x := float32(130); x <= 270; x += 20 {
			tt.Advance(16 * time.Millisecond)
			finger.FingerMove(x, 520)
		}
		tt.Frame()
		save("drawer-mid")
		finger.FingerUp(270, 520)
		tt.Advance(time.Second)
		tt.Frame()
		save("drawer-open")
	}
}
