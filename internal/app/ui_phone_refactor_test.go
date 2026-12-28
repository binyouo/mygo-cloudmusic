package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The floating dock's search orb opens Search from any tab and 返回 pops straight back to that tab.
func TestPhoneSearchOrbWorksFromEveryTab(t *testing.T) {
	a := newTestApp()
	a.phone = true
	a.profile = &netease.Profile{UserID: 1, Nickname: "小明"}
	tt := ui.NewTester(a.view, 390, 844)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()

	tapPhone(t, tt, "我的")
	if a.phoneTab != pageLibrary || a.route.page != pageLibrary {
		t.Fatalf("expected 我的 root, got tab=%v route=%v", a.phoneTab, a.route)
	}
	tapPhone(t, tt, "搜索歌曲、歌手、播客")
	if a.route.page != pageSearch || a.phoneTab != pageLibrary || !a.phoneSearchEditing {
		t.Fatalf("search orb left route=%+v tab=%v editing=%v", a.route, a.phoneTab, a.phoneSearchEditing)
	}
	tapPhone(t, tt, "返回")
	tt.Frame()
	if a.route.page != pageLibrary || a.phoneTab != pageLibrary || len(a.history) != 0 {
		t.Fatalf("返回 from search left route=%+v tab=%v history=%d", a.route, a.phoneTab, len(a.history))
	}
}

// Tapping the personal asset tiles on 我的 opens Local Music and the listener's followed artists, while 设置 opens Settings.
func TestPhoneLibraryAssetsAndSettings(t *testing.T) {
	oldSub := subscribedAlbums
	subscribedAlbums = func() ([]netease.AlbumProfile, error) { return nil, nil }
	defer func() { subscribedAlbums = oldSub }()

	a := newTestApp()
	a.phone, a.phoneTab = true, pageLibrary
	a.route = route{page: pageLibrary}
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 9, Nickname: "小明"}
	a.users[9] = &userData{
		user:          &netease.User{UserID: 9, Nickname: "小明", Follows: 48, Followeds: 12},
		artists:       []netease.ArtistProfile{{Artist: netease.Artist{ID: 7, Name: "林宥嘉"}}},
		artistsShown:  true,
		podcasts:      []netease.Podcast{{ID: 5, Name: "忽左忽右", ProgramCount: 412}},
		podcastsShown: true,
	}
	tt := ui.NewTester(a.view, 390, 844)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()

	tapPhone(t, tt, "本地音乐")
	if a.route.page != pageLocal || len(a.history) != 1 {
		t.Fatalf("本地音乐 opened %+v with history %d", a.route, len(a.history))
	}
	a.back()
	tt.Frame()

	tapPhone(t, tt, "关注歌手")
	if a.route != (route{page: pageUser, id: 9}) || a.phoneUserTab != 2 {
		t.Fatalf("关注歌手 opened route=%+v userTab=%d, want user 9 tab 2", a.route, a.phoneUserTab)
	}
	a.back()
	tt.Frame()

	tapPhone(t, tt, "设置")
	if a.route.page != pageSettings || len(a.history) != 1 {
		t.Fatalf("设置 opened %+v with history %d", a.route, len(a.history))
	}
}

// A mid-page horizontal swipe pops a playlist for one-handed use, while sorting locks out mid-page swipe-back so row drags never pop the page.
func TestPhoneSmartSwipeBackGuardsSorting(t *testing.T) {
	a := orderedPlaylistTestApp()
	a.phone, a.phoneTab = true, pageLibrary
	a.history = []route{{page: pageLibrary}}
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	tt.Advance(600 * time.Millisecond)

	// Enter sorting through the unified ••• toolbar pill: mid-page right swipes must NOT pop the playlist.
	enterSort(t, a, tt)
	dragPhone(t, tt, 180, 560, 220, 0)
	if a.route.page != pagePlaylist || !a.sorting.on {
		t.Fatalf("mid-page swipe while sorting popped to %v (sorting=%v)", a.route, a.sorting.on)
	}

	// Leaving sorting restores smart mid-page swipe-back: a short pull springs back, a pull past 30% pops.
	tapPhone(t, tt, "取消排序")
	tt.Frame()
	dragPhone(t, tt, 180, 560, 50, 0)
	if a.route.page != pagePlaylist {
		t.Fatalf("a short pull under 30%% popped to %v", a.route)
	}
	dragPhone(t, tt, 180, 560, 160, 0)
	if a.route.page != pageLibrary || len(a.history) != 0 {
		t.Fatalf("a mid-page pull past 30%% left route=%v history=%d", a.route, len(a.history))
	}
}

// Swiping horizontally across a shelf scrolls the shelf without moving the page, while the left 24pt bezel still pops a pushed page.
func TestPhoneShelfSwipeYieldsExceptLeftBezel(t *testing.T) {
	a := newTestApp()
	a.phone, a.phoneTab = true, pagePodcasts
	var subs []netease.Podcast
	for i := range 6 {
		subs = append(subs, netease.Podcast{ID: int64(50 + i), Name: fmt.Sprintf("订阅播客 %d", i+1)})
	}
	a.podcastTab = &podcastTab{subs: subs, hotPage: paged{loaded: true}}
	a.route = route{page: pagePodcasts}
	a.history = []route{{page: pageHome}}
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	tt.Advance(600 * time.Millisecond)

	card, ok := tt.Find("订阅播客 2")
	if !ok {
		t.Fatal("missing second subscribed podcast card")
	}
	y := card.Y + card.H/2
	dragPhone(t, tt, card.X+card.W/2, y, 180, 0)
	if a.route.page != pagePodcasts {
		t.Fatalf("swiping across a horizontal shelf popped the page to %v", a.route)
	}
	dragPhone(t, tt, 10, y, 220, 0)
	if a.route.page != pageHome || len(a.history) != 0 {
		t.Fatalf("swiping from the left 24pt bezel left route=%v history=%d", a.route, len(a.history))
	}
}

// The phone podcast page's immersive header plays the newest episode and toggles subscription.
func TestPhonePodcastDetailHeaderActions(t *testing.T) {
	old := subscribePodcast
	defer func() { subscribePodcast = old }()
	called := make(chan bool, 1)
	subscribePodcast = func(_ int64, sub bool) error {
		called <- sub
		return nil
	}

	a := newTestApp()
	a.phone = true
	a.profile = &netease.Profile{UserID: 1, Nickname: "小明"}
	ep := netease.Program{ID: 41, Name: "最新一期", Duration: 60000}
	ep.MainSong.ID = 901
	a.podcasts[5] = &podcastData{
		podcast:  &netease.Podcast{ID: 5, Name: "忽左忽右", ProgramCount: 2, SubCount: 12000},
		programs: []netease.Program{ep},
		page:     paged{loaded: true},
	}
	a.route = route{page: pagePodcast, id: 5}
	tt := ui.NewTester(a.view, 390, 844)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()

	tapPhone(t, tt, "订阅")
	if got := wait(t, called, "podcast subscribe"); !got || !a.podcasts[5].podcast.Subed {
		t.Fatalf("subscribe = %v, pod.Subed = %v", got, a.podcasts[5].podcast.Subed)
	}
	tapPhone(t, tt, "播放")
	if cur := a.pl.Current(); cur == nil || cur.ProgramID != 41 {
		t.Fatalf("播放最新一期 played %+v, want program 41", cur)
	}
}
