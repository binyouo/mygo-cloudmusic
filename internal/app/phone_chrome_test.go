package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/phonechrome"
)

// Native iOS chrome events drive tab switching, back navigation, playlist menu
// anchoring, and Now Playing open/morph/close lifecycle cleanly.
func TestPhoneChromeEventRoutingAndLifecycle(t *testing.T) {
	a := newTestApp()
	a.phone = true
	a.chromeActive = true
	a.route = route{page: pageHome}
	a.phoneTab = pageHome
	tr := netease.Track{ID: 42, Name: "Night Drive", Artists: []netease.Artist{{Name: "Synth"}}}
	a.pl.Cue([]netease.Track{tr})

	// Switching tabs via native dock updates phoneTab and resets inline mode.
	a.chromeScroll.SetInline(true)
	a.handleChromeEvent(phonechrome.Event{Type: "tabSelected", Tab: 3})
	if a.phoneTab != pageLibrary || a.route.page != pageLibrary {
		t.Fatalf("tabSelected: got tab=%v route=%v, want library", a.phoneTab, a.route.page)
	}
	if a.chromeScroll.Inline() {
		t.Fatal("tabSelected should restore regular dock from inline")
	}

	// Opening a playlist and tapping native back capsule pops history.
	a.open(route{page: pagePlaylist, id: 7})
	a.handleChromeEvent(phonechrome.Event{
		Type:   "playlistMore",
		Anchor: phonechrome.Rect{X: 340, Y: 58, W: 34, H: 36},
	})
	if a.phonePlaylistTarget != 7 || a.phoneMenuAnchor.X != 340 {
		t.Fatalf("playlistMore: target=%d anchor=%+v", a.phonePlaylistTarget, a.phoneMenuAnchor)
	}
	if !a.phoneHasPageModal() {
		t.Fatal("expected phoneHasPageModal=true while playlist menu is open")
	}
	a.phonePlaylistTarget = 0
	a.handleChromeEvent(phonechrome.Event{Type: "backTapped"})
	if a.route.page != pageLibrary {
		t.Fatalf("backTapped: got route=%v, want library", a.route.page)
	}

	// Settings and Now Playing actions route through handleChromeEvent.
	a.handleChromeEvent(phonechrome.Event{Type: "settingsTapped"})
	if a.route.page != pageSettings {
		t.Fatalf("settingsTapped: got route=%v, want settings", a.route.page)
	}
	a.handleChromeEvent(phonechrome.Event{Type: "backTapped"})
	a.handleChromeEvent(phonechrome.Event{Type: "playerOpenRequested"})
	if !a.nowPlaying || !a.chromeMorphing {
		t.Fatalf("playerOpenRequested: nowPlaying=%v morphing=%v", a.nowPlaying, a.chromeMorphing)
	}
	a.handleChromeEvent(phonechrome.Event{Type: "playerTransition", Phase: "open", Progress: 1})
	if !a.nowPlaying || a.chromeMorphing {
		t.Fatalf("playerTransition(open): nowPlaying=%v morphing=%v", a.nowPlaying, a.chromeMorphing)
	}
	a.handleChromeEvent(phonechrome.Event{Type: "playerToggleLyrics"})
	if !a.phoneDetails {
		t.Fatal("playerToggleLyrics should open lyrics details")
	}
	a.handleChromeEvent(phonechrome.Event{Type: "playerOpenQueue"})
	if a.phoneSheet != phoneSheetQueue {
		t.Fatalf("playerOpenQueue: got sheet=%v, want queue", a.phoneSheet)
	}
	a.phoneSheet = phoneSheetClosed
	a.handleChromeEvent(phonechrome.Event{Type: "playerMore", Anchor: phonechrome.Rect{X: 330, Y: 520, W: 34, H: 34}})
	if a.phoneSheet != phoneSheetOptions || a.phoneMenuAnchor.X != 330 {
		t.Fatalf("playerMore: sheet=%v anchor=%+v", a.phoneSheet, a.phoneMenuAnchor)
	}
	a.phoneSheet = phoneSheetClosed
	// Dragging downward to dismiss must keep chromeMorphing false so Go's live
	// cover does not vanish while the sheet tracks the user's finger.
	a.handleChromeEvent(phonechrome.Event{Type: "playerTransition", Phase: "dragging", Progress: 0.7})
	if a.chromeMorphing {
		t.Fatal("playerTransition(dragging) must keep chromeMorphing false so the live cover stays visible")
	}
	a.handleChromeEvent(phonechrome.Event{Type: "playerTransition", Phase: "closing", Progress: 0.5})
	if !a.chromeMorphing {
		t.Fatal("playerTransition(closing) should set chromeMorphing true during artwork flight")
	}
	a.handleChromeEvent(phonechrome.Event{Type: "playerClosed"})
	if a.nowPlaying || a.chromeMorphing {
		t.Fatalf("playerClosed: nowPlaying=%v morphing=%v", a.nowPlaying, a.chromeMorphing)
	}
}

// The secondary iOS Now Playing surface stays completely idle (zero pending
// frames) when closed, and populates full-screen anchor rects in both portrait
// and Apple Music two-column landscape layouts.
func TestPhoneNowPlayingWindowViewIdleAndAnchors(t *testing.T) {
	a := newTestApp()
	a.phone = true
	a.chromeActive = true
	tr := netease.Track{ID: 99, Name: "Liquid Glass Song", Artists: []netease.Artist{{Name: "Artist"}}}
	a.pl.Cue([]netease.Track{tr})

	tt := ui.NewTester(a.phoneNowPlayingWindowView, 390, 844)
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("closed secondary Now Playing surface should request zero frames")
	}

	// Expand in portrait and verify anchor rects are captured for shared-element flight.
	a.nowPlaying = true
	a.chromeMorphing = false
	tt.Frame()
	tt.Advance(16 * time.Millisecond)
	tt.Frame()
	if a.phoneCoverRect.W <= 0 || a.phoneFullTitleRect.W <= 0 || a.phoneFullPlayRect.W <= 0 {
		t.Fatalf("expected non-empty portrait full anchors: cover=%+v title=%+v play=%+v",
			a.phoneCoverRect, a.phoneFullTitleRect, a.phoneFullPlayRect)
	}
	if a.chromeLikeRect.W <= 0 || a.chromeMoreRect.W <= 0 || a.chromeActionsRect.W <= 0 {
		t.Fatalf("expected native Now Playing glass overlay slots: like=%+v more=%+v actions=%+v",
			a.chromeLikeRect, a.chromeMoreRect, a.chromeActionsRect)
	}
	if a.chromeScrubberTopY <= 0 {
		t.Fatalf("expected portrait scrubber top Y to be recorded, got %v", a.chromeScrubberTopY)
	}

	// Verify Apple Music two-column landscape layout also captures cover and scrubber anchors.
	a.phoneCoverRect = ui.Rect{}
	a.phoneFullTitleRect = ui.Rect{}
	a.phoneFullPlayRect = ui.Rect{}
	a.chromeScrubberTopY = 0
	lt := ui.NewTester(a.phoneNowPlayingWindowView, 844, 390)
	lt.Frame()
	lt.Advance(16 * time.Millisecond)
	lt.Frame()
	if a.phoneCoverRect.W <= 0 || a.phoneCoverRect.X >= 422 {
		t.Fatalf("expected left-column landscape cover rect, got %+v", a.phoneCoverRect)
	}
	if a.phoneFullTitleRect.W <= 0 || a.phoneFullPlayRect.W <= 0 || a.chromeScrubberTopY <= 0 {
		t.Fatalf("expected landscape anchors: title=%+v play=%+v scrubTop=%v",
			a.phoneFullTitleRect, a.phoneFullPlayRect, a.chromeScrubberTopY)
	}
}

// On the 我的 page, switching between 创建歌单 and 收藏歌单 keeps 新建歌单 fixed
// in place, while switching to 收藏专辑 hides 新建歌单 and displays collected albums.
func TestPhoneLibraryTabsKeepNewPlaylistFixed(t *testing.T) {
	oldSub := subscribedAlbums
	subscribedAlbums = func() ([]netease.AlbumProfile, error) { return nil, nil }
	defer func() { subscribedAlbums = oldSub }()

	a := newTestApp()
	a.phone = true
	a.profile = &netease.Profile{UserID: 7, Nickname: "Tester"}
	a.route = route{page: pageLibrary}
	a.phoneTab = pageLibrary
	a.mine = []netease.Playlist{{ID: 1, Name: "自建歌单"}}
	a.saved = []netease.Playlist{{ID: 2, Name: "收藏歌单"}}
	a.savedAlbums = []netease.AlbumProfile{{Album: netease.Album{ID: 88, Name: "叶惠美"}, Size: 11}}
	a.savedAlbumsLoaded = true

	tt := ui.NewTester(a.view, 390, 844)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	plus0, ok := tt.Find("新建歌单")
	if !ok {
		t.Fatal("expected 新建歌单 button on 创建歌单 tab")
	}
	tapPhone(t, tt, "收藏歌单")
	if a.phoneMineTab != 1 {
		t.Fatalf("expected phoneMineTab=1 after tapping 收藏歌单, got %d", a.phoneMineTab)
	}
	plus1, ok := tt.Find("新建歌单")
	if !ok {
		t.Fatal("expected 新建歌单 button to stay visible on 收藏歌单 tab")
	}
	if plus0.X != plus1.X || plus0.W != plus1.W {
		t.Fatalf("新建歌单 button shifted across tab switch: %+v vs %+v", plus0, plus1)
	}
	tapPhone(t, tt, "收藏专辑")
	if a.phoneMineTab != 2 {
		t.Fatalf("expected phoneMineTab=2 after tapping 收藏专辑, got %d", a.phoneMineTab)
	}
	if _, ok := tt.Find("新建歌单"); ok {
		t.Fatal("expected 新建歌单 button to hide on 收藏专辑 tab")
	}
	if _, ok := tt.Find("叶惠美"); !ok {
		t.Fatal("expected collected album 叶惠美 on 收藏专辑 tab")
	}
}

// Native UIMenu actions from Now Playing and top-bar menus execute directly,
// and navigating out of Now Playing clears nowPlaying cleanly without leaving
// stale modal state.
func TestPhoneChromeNativeMenuActionsAndNavClose(t *testing.T) {
	a := newTestApp()
	a.phone = true
	a.chromeActive = true
	a.route = route{page: pageHome}
	a.phoneTab = pageHome
	tr := netease.Track{
		ID:      77,
		Name:    "Glass Echo",
		Artists: []netease.Artist{{ID: 501, Name: "Echoes"}},
		Album:   netease.Album{ID: 601, Name: "Reflections"},
	}
	a.pl.Cue([]netease.Track{tr})
	a.nowPlaying = true

	// Build Now Playing menu and verify Display submenu + Artist + Album items exist.
	menu := a.buildNowPlayingMenu(&tr)
	if menu == nil || len(menu.Items) == 0 {
		t.Fatal("expected non-empty Now Playing native menu")
	}

	// Executing a display toggle via menuAction flips the setting immediately.
	beforeBlur := a.settings.LyricsBlur
	a.handleChromeEvent(phonechrome.Event{Type: "menuAction", ActionID: "np:disp:blur"})
	if a.settings.LyricsBlur == beforeBlur {
		t.Fatal("np:disp:blur should toggle LyricsBlur")
	}

	// Navigating to the artist from Now Playing closes Now Playing cleanly.
	a.handleChromeEvent(phonechrome.Event{Type: "menuAction", ActionID: "np:artist:501"})
	if a.nowPlaying {
		t.Fatal("navigating to artist from Now Playing should clear nowPlaying")
	}
	if a.route.page != pageArtist || a.route.id != 501 {
		t.Fatalf("expected route to artist 501, got %+v", a.route)
	}
}

// Regression: scrolling down on Home ("夜深了"/greeting) and Settings ("设置")
// previously applied Translate before Scale, leaving the collapsed title half-way
// to the left and hanging below the 44pt navigation bar.
func TestPhoneCollapsingTitleCenteredOnScroll(t *testing.T) {
	a := newTestApp()
	a.phone = true
	a.chromeActive = true
	a.route = route{page: pageSettings}
	a.history = []route{{page: pageLibrary}}
	a.phoneTab = pageLibrary

	tt := ui.NewTester(a.view, 390, 844)
	tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
	tt.SetInsets(59, 0, 34, 0)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	// Scroll Settings down past the 56pt collapse threshold.
	tt.Scroll(195, 420, 0, 120)
	tt.Frame()

	// Check the actual rendered text element's visual bounds (not only cached math):
	// its center must sit near X=195 and Y=59+22=81 inside the 44pt nav bar.
	titleRect, ok := tt.Find("设置")
	if !ok {
		t.Fatal("expected collapsing title '设置' to be present")
	}
	midX := titleRect.X + titleRect.W*0.5
	midY := titleRect.Y + titleRect.H*0.5
	if abs32(midX-195) > 12 {
		t.Fatalf("collapsed '设置' title is not centered horizontally: midX=%.1f rect=%+v", midX, titleRect)
	}
	if abs32(midY-(59+22)) > 8 {
		t.Fatalf("collapsed '设置' title is not vertically centered in 44pt nav bar (81): midY=%.1f rect=%+v", midY, titleRect)
	}
}

// Regression: switching to 我的 previously measured phoneSegmented Track width
// as 0 on frame 1 (falling back to full screen width) and then narrower on frame 2,
// firing a spurious 430ms elastic jump on the 创建歌单 bar every tab switch.
func TestPhoneLibrarySwitchNoSegmentedPillJump(t *testing.T) {
	a := newTestApp()
	a.phone = true
	a.chromeActive = false
	a.profile = &netease.Profile{UserID: 1, Nickname: "乐迷"}
	a.mine = []netease.Playlist{{ID: 10, Name: "自建歌单"}}
	a.saved = []netease.Playlist{{ID: 11, Name: "收藏歌单"}}

	showLib := false
	view := func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		if showLib {
			a.phoneLibrary(c)
		}
	}
	tt := ui.NewTester(view, 390, 844)
	tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
	tt.SetInsets(59, 0, 34, 0)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	showLib = true
	a.route, a.phoneTab = route{page: pageLibrary}, pageLibrary
	tt.Frame()
	h1 := a.phoneSegPillRect.H
	x1 := a.phoneSegPillRect.X
	bar1, ok := tt.Find("新建歌单")
	if !ok {
		t.Fatal("expected 新建歌单 button on 我的")
	}
	// Next frames after layout arrives must NOT squash, shift, or reflow the 创建歌单 bar.
	for range 4 {
		tt.Advance(30 * time.Millisecond)
		tt.Frame()
		if abs32(a.phoneSegPillRect.H-h1) > 0.5 || abs32(a.phoneSegPillRect.X-x1) > 0.5 {
			t.Fatalf("segmented pill squashed/jumped on switch to 我的: frame1=(X=%.2f,H=%.2f) now=(X=%.2f,H=%.2f)", x1, h1, a.phoneSegPillRect.X, a.phoneSegPillRect.H)
		}
		if barNow, ok := tt.Find("新建歌单"); !ok || abs32(barNow.Y-bar1.Y) > 0.5 {
			t.Fatalf("创建歌单 bar shifted vertically on switch to 我的: frame1 Y=%.2f now=%+v", bar1.Y, barNow)
		}
	}
	// After the 180ms bottom-edge fade settles (still well before any 430ms pill spring),
	// the page must be completely idle.
	tt.Advance(150 * time.Millisecond)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("switching to 我的 left spurious animation pending past bottom-edge fade")
	}
}

// Native Messages top segmented control switches message categories cleanly and
// the chat thread's native profile orb opens the peer's user page.
func TestPhoneChromeMessagesNativeSegmentAndPeerProfile(t *testing.T) {
	a := newTestApp()
	a.phone = true
	a.chromeActive = true
	a.profile = &netease.Profile{UserID: 1, Nickname: "乐迷"}
	a.route = route{page: pageMessages, section: messagePrivate}

	a.handleChromeEvent(phonechrome.Event{Type: "topSegmentSelected", Tab: int(messageComments)})
	if a.route.page != pageMessages || a.route.section != messageComments {
		t.Fatalf("expected messageComments section, got %+v", a.route)
	}

	a.route = route{page: pageMessages, id: 909}
	a.handleChromeEvent(phonechrome.Event{Type: "peerProfile"})
	if a.route.page != pageUser || a.route.id != 909 {
		t.Fatalf("expected peerProfile to open user 909, got %+v", a.route)
	}
}

// Native iOS 我的 page populates LibraryState (level, listen count, liked song
// cover, playlists, collected albums), exposes the top-left drawer orb + left-edge
// SettingsDrawer on root tabs, and routes all native library & drawer events.
func TestPhoneChromeNativeLibraryAndSettingsDrawer(t *testing.T) {
	oldSub, oldRec, oldRank, oldCloud, oldTheme := subscribedAlbums, recentPlays, playRecord, cloudTracksAPI, setThemeSource
	subscribedAlbums = func() ([]netease.AlbumProfile, error) { return nil, nil }
	recentPlays = func(int) ([]netease.Play, error) { return nil, nil }
	playRecord = func(int64, bool) ([]netease.PlayRankItem, error) { return nil, nil }
	cloudTracksAPI = func(int, int) ([]netease.Track, bool, error) { return nil, false, nil }
	var gotTheme string
	setThemeSource = func(src mygo.ThemeSource) { gotTheme = string(src) }
	defer func() {
		subscribedAlbums, recentPlays, playRecord, cloudTracksAPI, setThemeSource = oldSub, oldRec, oldRank, oldCloud, oldTheme
	}()

	a := newTestApp()
	a.phone = true
	a.chromeActive = true
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1, Nickname: "thinkaba", AvatarURL: "https://p.example/av.jpg"}
	a.users[1] = &userData{
		user:        &netease.User{UserID: 1, Nickname: "thinkaba", Level: 9, Follows: 111, Followeds: 487, ListenSongs: 3420},
		subsLoading: 1,
	}
	a.mine = []netease.Playlist{
		{ID: 77, Name: "我喜欢的音乐", SpecialType: 5, TrackCount: 350, CoverURL: "https://p.example/liked.jpg"},
		{ID: 101, Name: "有劲", TrackCount: 34},
	}
	a.saved = []netease.Playlist{{ID: 11, Name: "收藏歌单", TrackCount: 86}}
	a.savedAlbums = []netease.AlbumProfile{{Album: netease.Album{ID: 201, Name: "SOS", PicURL: "https://p.example/sos.jpg"}, Size: 23}}
	a.savedAlbumsLoaded = true
	a.route, a.phoneTab = route{page: pageLibrary}, pageLibrary

	var snap phonechrome.Snapshot
	tt := ui.NewTester(func(c *ui.Context) {
		a.view(c)
		_, _, bottom, _ := phoneSafeArea(c)
		snap = a.buildChromeSnapshot(c, a.pl.Current(), bottom)
	}, 390, 844)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true, ReduceTransparency: true})
	tt.SetInsets(59, 0, 34, 0)
	tt.Frame()

	if !snap.Library.Visible || !snap.Library.SignedIn || snap.Library.Level != 9 || snap.Library.ListenSongs != 3420 {
		t.Fatalf("unexpected native library hero state: %+v", snap.Library)
	}
	if snap.Library.LikedID != 77 || snap.Library.LikedCount != 350 || snap.Library.LikedCoverURL == "" {
		t.Fatalf("expected liked song cover & count in native library state: %+v", snap.Library)
	}
	if snap.Library.CreatedCount != 1 || snap.Library.SavedCount != 1 || snap.Library.AlbumsCount != 1 {
		t.Fatalf("unexpected library collection counts: created=%d saved=%d albums=%d", snap.Library.CreatedCount, snap.Library.SavedCount, snap.Library.AlbumsCount)
	}
	if !snap.TopBar.Visible || snap.TopBar.LeftKind != "drawer" || snap.TopBar.RightKind != "" || snap.TopBar.Title != "我的" {
		t.Fatalf("expected top-left drawer orb with no top-right gear on 我的, got %+v", snap.TopBar)
	}
	if !snap.SettingsDrawer.Enabled || snap.SettingsDrawer.Level != 9 {
		t.Fatalf("expected SettingsDrawer enabled on root tab, got %+v", snap.SettingsDrawer)
	}

	// Native library events route cleanly.
	a.handleChromeEvent(phonechrome.Event{Type: "libraryTabSelected", Tab: 2})
	if a.phoneMineTab != 2 {
		t.Fatalf("expected phoneMineTab=2, got %d", a.phoneMineTab)
	}
	a.handleChromeEvent(phonechrome.Event{Type: "libraryQuickAction", ActionID: "recent"})
	if a.route.page != pageRecent {
		t.Fatalf("recent quick action opened %v, want pageRecent", a.route.page)
	}
	tt.Frame()
	if snap.SettingsDrawer.Enabled {
		t.Fatal("SettingsDrawer must disable on pushed detail pages so left-edge belongs to swipe-back")
	}
	a.back()
	a.handleChromeEvent(phonechrome.Event{Type: "libraryQuickAction", ActionID: "cloud"})
	if a.route.page != pageCloud {
		t.Fatalf("cloud quick action opened %v, want pageCloud", a.route.page)
	}
	a.back()
	a.handleChromeEvent(phonechrome.Event{Type: "libraryRankTapped"})
	if a.route.page != pageRank {
		t.Fatalf("rank tap opened %v, want pageRank", a.route.page)
	}
	a.back()
	a.handleChromeEvent(phonechrome.Event{Type: "libraryAlbumTapped", ID: 201})
	if a.route != (route{page: pageAlbum, id: 201}) {
		t.Fatalf("album tap opened %+v, want album 201", a.route)
	}
	a.back()

	// Native settings drawer edits update app settings directly.
	a.handleChromeEvent(phonechrome.Event{Type: "drawerSettingChanged", ActionID: "playerStyle", Text: "vinyl"})
	if a.settings.PlayerStyle != "vinyl" {
		t.Fatalf("expected PlayerStyle=vinyl, got %q", a.settings.PlayerStyle)
	}
	a.handleChromeEvent(phonechrome.Event{Type: "drawerSettingChanged", ActionID: "transition", Text: "gapless"})
	if a.settings.AdaptiveMix {
		t.Fatal("expected transition=gapless to disable AdaptiveMix")
	}
	a.handleChromeEvent(phonechrome.Event{Type: "drawerSettingChanged", ActionID: "quality", Text: "lossless"})
	if a.settings.Quality != "lossless" {
		t.Fatalf("expected Quality=lossless, got %q", a.settings.Quality)
	}
	a.handleChromeEvent(phonechrome.Event{Type: "drawerSettingChanged", ActionID: "interludeComments", Inline: true})
	if !a.settings.HotComments {
		t.Fatal("expected interludeComments=true to set HotComments")
	}
	a.handleChromeEvent(phonechrome.Event{Type: "drawerSettingChanged", ActionID: "appearance", Text: "dark"})
	if a.settings.Appearance != "dark" || gotTheme != string(mygo.ThemeDark) {
		t.Fatalf("expected Appearance=dark and ThemeDark applied, got %q / %q", a.settings.Appearance, gotTheme)
	}
	// On 推荐 the drawer is the only native inbox entry and carries its unread count.
	a.route, a.phoneTab = route{page: pageHome}, pageHome
	a.msgCounts, a.countsLoaded = netease.MessageCount{Notices: 3}, true
	tt.Frame()
	if snap.TopBar.Visible || !snap.SettingsDrawer.Enabled || snap.SettingsDrawer.InboxUnread != 3 {
		t.Fatalf("expected the drawer to own the inbox on 推荐, got top bar %+v and drawer %+v", snap.TopBar, snap.SettingsDrawer)
	}
	a.handleChromeEvent(phonechrome.Event{Type: "drawerInboxTapped"})
	if a.route.page != pageMessages {
		t.Fatalf("drawer inbox tap opened %v, want pageMessages", a.route.page)
	}
}

// Returning from an album keeps the cloud disk's loaded pages, and opening the disk from 我的 refreshes it.
func TestPhoneCloudBackKeepsLoadedPages(t *testing.T) {
	a, _ := albumApp()
	a.phone, a.phoneTab = true, pageLibrary
	a.profile = &netease.Profile{UserID: 1}
	a.users[1] = &userData{user: &netease.User{UserID: 1}, subsLoading: 1}
	a.savedAlbumsLoaded = true
	a.history = []route{{page: pageLibrary}}
	a.route = route{page: pageCloud}
	a.cloudLoaded, a.cloudMore = true, true
	a.cloudTracks = make([]netease.Track, 155)
	a.cloudTracks[154].ID = 155
	requested := make(chan int, 1)
	before := cloudTracksAPI
	cloudTracksAPI = func(_, offset int) ([]netease.Track, bool, error) {
		requested <- offset
		return nil, false, nil
	}
	defer func() { cloudTracksAPI = before }()

	a.open(route{page: pageAlbum, id: 8})
	a.handleChromeEvent(phonechrome.Event{Type: "swipeBackCommit"})
	if a.route.page != pageCloud || a.cloudLoading || len(a.cloudTracks) != 155 || a.cloudTracks[154].ID != 155 {
		t.Fatalf("returning to cloud disk left route %v, %d songs, loading %v", a.route.page, len(a.cloudTracks), a.cloudLoading)
	}
	a.handleChromeEvent(phonechrome.Event{Type: "swipeBackSettled"})
	a.back()
	a.handleChromeEvent(phonechrome.Event{Type: "libraryQuickAction", ActionID: "cloud"})
	if a.route.page != pageCloud || !a.cloudLoading {
		t.Fatalf("opening cloud disk from 我的 left route %v, loading %v", a.route.page, a.cloudLoading)
	}
	if offset := wait(t, requested, "the cloud refresh"); offset != 0 {
		t.Fatalf("fresh cloud visit requested offset %d, want 0", offset)
	}
}

// Listening Rank page switches between 最近一周 and 所有时间 and plays the chosen track.
func TestPhoneRankPageWeekAndAll(t *testing.T) {
	oldRank := playRecord
	defer func() { playRecord = oldRank }()
	playRecord = func(uid int64, week bool) ([]netease.PlayRankItem, error) {
		return nil, nil
	}

	a := newTestApp()
	a.phone = true
	a.profile = &netease.Profile{UserID: 1, Nickname: "thinkaba"}
	a.playRankWeek = []netease.PlayRankItem{
		{Track: netease.Track{ID: 11, Name: "Snooze"}, PlayCount: 42},
	}
	a.playRankWeekLoaded = true
	a.playRankAll = []netease.PlayRankItem{
		{Track: netease.Track{ID: 22, Name: "晴天"}, PlayCount: 286},
	}
	a.playRankAllLoaded = true
	a.route = route{page: pageRank}

	tt := ui.NewTester(a.view, 390, 844)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if _, ok := tt.Find("Snooze"); !ok {
		t.Fatal("expected Snooze in 最近一周 rank list")
	}
	tapPhone(t, tt, "所有时间")
	if a.playRankTab != 1 {
		t.Fatalf("expected playRankTab=1, got %d", a.playRankTab)
	}
	if _, ok := tt.Find("晴天"); !ok {
		t.Fatal("expected 晴天 in 所有时间 rank list")
	}
}

// In-flow grid and detail actions stay inside the Metal view tree (no detached
// scrolling overlays) while native modal callbacks still cancel/close cleanly.
func TestPhoneChromeInFlowActionsAndNativeModals(t *testing.T) {
	a := newTestApp()
	a.phone = true
	a.chromeActive = true
	a.profile = &netease.Profile{UserID: 1, Nickname: "乐迷"}
	a.mine = []netease.Playlist{
		{ID: 77, Name: "我喜欢的音乐", SpecialType: 5, TrackCount: 42},
		{ID: 10, Name: "自建歌单"},
	}
	a.phoneMineGrid = true
	a.route, a.phoneTab = route{page: pageLibrary}, pageLibrary

	tt := ui.NewTester(a.view, 390, 844)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true, ReduceTransparency: true})
	tt.SetInsets(59, 0, 34, 0)
	tt.Frame()
	tt.Frame()
	if len(a.chromeSurfaces) != 0 {
		t.Fatalf("grid-more should render in-flow rather than in detached chromeSurfaces, got %+v", a.chromeSurfaces)
	}
	if r, ok := tt.Find("歌单操作：自建歌单"); !ok || r.W < 30 {
		t.Fatalf("expected in-flow grid-more button, found=%v rect=%+v", ok, r)
	}

	// Open a savable playlist detail page and verify its hero action bar renders in-flow.
	pl := &netease.Playlist{
		ID:     999,
		Name:   "精选歌单",
		Tracks: []netease.Track{{ID: 1, Name: "歌一"}},
	}
	pl.Creator.UserID = 2
	pl.Creator.Nickname = "他人"
	a.playlists[999] = pl
	a.open(route{page: pagePlaylist, id: 999})
	tt.Frame()
	tt.Frame()
	if len(a.chromeSurfaces) != 0 {
		t.Fatalf("detail-actions should render in-flow rather than in detached chromeSurfaces, got %+v", a.chromeSurfaces)
	}
	if _, ok := tt.Find("收藏"); !ok {
		t.Fatal("expected in-flow 收藏 action on savable playlist detail")
	}
	if _, ok := tt.Find("分享"); !ok {
		t.Fatal("expected in-flow 分享 action on playlist detail")
	}

	// Verify native modal events cancel/close cleanly.
	a.naming = nameDialog{open: true}
	a.handleChromeEvent(phonechrome.Event{Type: "dialogCancelled", ActionID: "playlist-name"})
	if a.naming.open {
		t.Fatal("dialogCancelled should close naming dialog")
	}
	a.deleting = deleteDialog{open: true, id: 10, name: "自建歌单"}
	a.handleChromeEvent(phonechrome.Event{Type: "dialogCancelled", ActionID: "playlist-delete"})
	if a.deleting.open {
		t.Fatal("dialogCancelled should close delete dialog")
	}
	a.phoneDesc, a.phoneDescTitle = "简介正文", "标题"
	a.handleChromeEvent(phonechrome.Event{Type: "textSheetClosed"})
	if a.phoneDesc != "" || a.phoneDescTitle != "" {
		t.Fatal("textSheetClosed should clear description state")
	}
}

// Swiping back keeps in-flow header actions locked to the front page and reveals
// the underlying page with its native top bar during both drag and rebound.
func TestPhoneChromeSwipeBack(t *testing.T) {
	for _, tc := range []struct {
		name, control, anchor string
		detail                route
	}{
		{"detail-actions", "分享", "播放", route{page: pagePlaylist, id: 42}},
		{"user-artist", "歌手主页", "11 关注", route{page: pageUser, id: 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp()
			a.phone, a.chromeActive = true, true
			a.route, a.phoneTab = route{page: pageLibrary}, pageLibrary
			a.profile = &netease.Profile{UserID: 1, Nickname: "乐迷"}
			a.users[1] = &userData{user: &netease.User{UserID: 1, Nickname: "乐迷", ArtistID: 9, Follows: 11}, subsLoading: 1}
			a.playlists[42] = &netease.Playlist{ID: 42, Name: "喜欢的音乐", SpecialType: 5, Tracks: []netease.Track{{ID: 3, Name: "歌"}}}
			a.mine = []netease.Playlist{{ID: 10, Name: "自建歌单"}}
			a.phoneMineGrid = true
			library := a.ls()
			var libraryVisible bool
			var snap phonechrome.Snapshot
			tt := ui.NewTester(func(c *ui.Context) {
				a.view(c)
				libraryVisible = c.Resolve(library.Handle).Valid()
				_, _, bottom, _ := phoneSafeArea(c)
				snap = a.buildChromeSnapshot(c, a.pl.Current(), bottom)
			}, 390, 844)
			tt.SetInsets(59, 0, 34, 0)
			tt.Frame()
			restTabs, ok := tt.Find("新建歌单")
			if !ok || restTabs.W <= 0 || !snap.Library.Visible {
				t.Fatalf("resting library state invalid: found=%v rect=%+v lib=%+v", ok, restTabs, snap.Library)
			}
			a.open(tc.detail)
			tt.Frame()
			tt.Advance(600 * time.Millisecond)
			tt.Frame()
			positions := func() (float32, float32) {
				t.Helper()
				anchor, okA := tt.Find(tc.anchor)
				ctrl, okC := tt.Find(tc.control)
				if !okA || !okC {
					t.Fatalf("anchor(%q)=%v, control(%q)=%v", tc.anchor, okA, tc.control, okC)
				}
				return anchor.X, ctrl.X
			}
			x, ctrlX := positions()
			check := func() {
				t.Helper()
				if !libraryVisible || a.route != tc.detail || len(a.history) != 1 {
					t.Errorf("during swipe: library visible=%v route=%v history=%v", libraryVisible, a.route, a.history)
				}
				moved, ctrlMoved := positions()
				if moved <= x || abs32((ctrlMoved-ctrlX)-(moved-x)) > 1 {
					t.Errorf("page moved %.1f, header control moved %.1f", moved-x, ctrlMoved-ctrlX)
				}
				if !snap.PreviewTopBar.Visible || snap.PreviewTopBar.LeftKind != "drawer" || abs32(snap.PreviewTopBar.ClipRight-a.phoneSwipeX) > 0.5 || abs32(snap.PreviewTopBar.OffsetX-a.phonePreviewX) > 0.5 {
					t.Errorf("during swipe: unexpected preview top bar %+v", snap.PreviewTopBar)
				}
				if !snap.PreviewLibrary.Visible || snap.PreviewSurfaces.Visible {
					t.Errorf("during swipe: expected native preview library and no detached surfaces: lib=%+v surf=%+v", snap.PreviewLibrary, snap.PreviewSurfaces)
				}
			}
			tt.FingerDown(10, 430)
			tt.FingerMove(140, 430)
			check()
			tt.FingerCancel()
			tt.Advance(50 * time.Millisecond)
			check()
			tt.Advance(400 * time.Millisecond)
			_, restored := positions()
			if libraryVisible || abs32(restored-ctrlX) > 1 || a.route != tc.detail {
				t.Fatalf("cancel left preview=%v control x=%.1f route=%v", libraryVisible, restored, a.route)
			}
			if snap.PreviewTopBar.Visible {
				t.Fatalf("cancel left preview top bar visible: %+v", snap.PreviewTopBar)
			}

			tt.FingerDown(10, 430)
			tt.FingerMove(140, 430)
			tt.FingerUp(140, 430)
			tt.Advance(20 * time.Millisecond)
			check()
			tt.Advance(400 * time.Millisecond)
			tt.Frame()
			if !libraryVisible || a.route.page != pageLibrary || len(a.history) != 0 || len(a.forward) != 1 {
				t.Fatalf("completed swipe left route=%v history=%v forward=%v", a.route, a.history, a.forward)
			}
			endTabs, ok := tt.Find("新建歌单")
			if !ok || abs32(endTabs.X-restTabs.X) > 1 || abs32(endTabs.Y-restTabs.Y) > 1 {
				t.Fatalf("completed swipe library toolbar mismatch: got %+v (ok=%v) want %+v", endTabs, ok, restTabs)
			}
			if snap.PreviewTopBar.Visible || snap.TopBar.LeftKind != "drawer" || snap.TopBar.SwipeProgress != 0 {
				t.Fatalf("completed swipe top bar handoff mismatch: top=%+v previewTop=%+v", snap.TopBar, snap.PreviewTopBar)
			}
		})
	}
}

// Native dual-surface swipe-back renders the underlying page into its dedicated
// preview window with unclipped resting top bar and commits cleanly on swipeBackCommit
// without collapsing safe-area insets.
func TestPhoneChromeDualSurfaceSwipeBack(t *testing.T) {
	a := newTestApp()
	a.phone, a.chromeActive = true, true
	a.route, a.phoneTab = route{page: pageLibrary}, pageLibrary
	a.profile = &netease.Profile{UserID: 1, Nickname: "乐迷"}
	a.users[1] = &userData{user: &netease.User{UserID: 1, Nickname: "乐迷", ArtistID: 9, Follows: 11}, subsLoading: 1}
	a.mine = []netease.Playlist{{ID: 10, Name: "自建歌单"}}
	a.phoneMineGrid = true

	var snap phonechrome.Snapshot
	mainT := ui.NewTester(func(c *ui.Context) {
		a.view(c)
		_, _, bottom, _ := phoneSafeArea(c)
		snap = a.buildChromeSnapshot(c, a.pl.Current(), bottom)
	}, 390, 844)
	mainT.SetInsets(59, 0, 34, 0)
	mainT.Frame()
	restTabs, ok := mainT.Find("新建歌单")
	if !ok || restTabs.W <= 0 || snap.SwipeBack.Enabled {
		t.Fatalf("resting library state invalid: found=%v rect=%+v swipe=%+v", ok, restTabs, snap.SwipeBack)
	}

	prevT := ui.NewTester(func(c *ui.Context) {
		a.phoneBackPreviewWindowView(c)
	}, 390, 844)
	prevT.SetInsets(59, 0, 34, 0)

	a.open(route{page: pageUser, id: 1})
	mainT.Frame()
	prevT.Frame()
	mainT.Frame() // rebuilding front window must preserve prevWin's preview chrome state

	if !snap.SwipeBack.Enabled || snap.SwipeBack.Depth != 1 {
		t.Fatalf("expected native swipe-back enabled on pushed route, got %+v", snap.SwipeBack)
	}
	prevTabs, ok := prevT.Find("新建歌单")
	if !ok || abs32(prevTabs.X-restTabs.X) > 1 || abs32(prevTabs.Y-restTabs.Y) > 1 {
		t.Fatalf("dual-surface preview library toolbar mismatch: got %+v (ok=%v) want %+v", prevTabs, ok, restTabs)
	}
	if !snap.PreviewTopBar.Visible || snap.PreviewTopBar.LeftKind != "drawer" || snap.PreviewTopBar.OffsetX != 0 || snap.PreviewTopBar.ClipRight != 0 {
		t.Fatalf("dual-surface preview top bar mismatch: %+v", snap.PreviewTopBar)
	}
	if !snap.PreviewLibrary.Visible || snap.PreviewLibrary.ClipRight != 0 {
		t.Fatalf("dual-surface preview library should stay active and unclipped: %+v", snap.PreviewLibrary)
	}

	a.handleChromeEvent(phonechrome.Event{Type: "swipeBackBegan"})
	if !a.phoneNativeSwipe {
		t.Fatal("swipeBackBegan should mark phoneNativeSwipe active")
	}
	a.handleChromeEvent(phonechrome.Event{Type: "swipeBackCancel"})
	if a.phoneNativeSwipe || a.route.page != pageUser {
		t.Fatalf("swipeBackCancel should keep route=%v nativeSwipe=%v", a.route, a.phoneNativeSwipe)
	}

	// Simulate transient zero safe-area insets while frontContainer is translated
	// off-screen right before swipeBackCommit: cached hardware safe area must keep
	// the resting vertical geometry intact.
	a.handleChromeEvent(phonechrome.Event{Type: "swipeBackBegan"})
	mainT.SetInsets(0, 0, 0, 0)
	a.handleChromeEvent(phonechrome.Event{Type: "swipeBackCommit"})
	if !a.phoneNativeHandoff {
		t.Fatal("swipeBackCommit should hold phoneNativeHandoff until swipeBackSettled so prevWin does not overwrite the visible preview frame")
	}
	mainT.Frame()
	if a.phoneNativeSwipe || a.route.page != pageLibrary || len(a.history) != 0 {
		t.Fatalf("swipeBackCommit left route=%v history=%d nativeSwipe=%v", a.route, len(a.history), a.phoneNativeSwipe)
	}
	a.handleChromeEvent(phonechrome.Event{Type: "swipeBackSettled"})
	if a.phoneNativeHandoff {
		t.Fatal("swipeBackSettled should clear phoneNativeHandoff")
	}
	commitTabs, ok := mainT.Find("新建歌单")
	if snap.SwipeBack.Enabled || !ok || abs32(commitTabs.X-restTabs.X) > 1 || abs32(commitTabs.Y-restTabs.Y) > 1 {
		t.Fatalf("post-commit library state mismatch: tabs=%+v (ok=%v) want=%+v swipe=%+v", commitTabs, ok, restTabs, snap.SwipeBack)
	}
}
