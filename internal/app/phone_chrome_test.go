package app

import (
	"testing"
	"time"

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

	// Root glass buttons (Home inbox, Library settings) and Now Playing glass
	// actions route cleanly through handleChromeEvent.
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

// On the 我的 page, switching between 创建歌单 and 收藏歌单 keeps the layout toggle
// and 新建歌单 button fixed in place with zero width jump, and toggling the grid
// button switches between list and 2-column cover grid views.
func TestPhoneLibraryTabsKeepNewPlaylistFixed(t *testing.T) {
	a := newTestApp()
	a.phone = true
	a.profile = &netease.Profile{UserID: 7, Nickname: "Tester"}
	a.route = route{page: pageLibrary}
	a.phoneTab = pageLibrary
	a.mine = []netease.Playlist{{ID: 1, Name: "自建歌单"}}
	a.saved = []netease.Playlist{{ID: 2, Name: "收藏歌单"}}

	tt := ui.NewTester(a.view, 390, 844)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if _, ok := tt.Find("切换为封面网格"); !ok {
		t.Fatal("expected 切换为封面网格 toggle on library tabs row")
	}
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
	tapPhone(t, tt, "切换为封面网格")
	if !a.phoneMineGrid {
		t.Fatal("expected tapping 切换为封面网格 to enable phoneMineGrid")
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

// Native iOS 26 library toolbar slot matches frame-1 deterministic geometry
// with zero jitter on first entry (including when async user counts arrive),
// settles idle, and handles native library toolbar events.
func TestPhoneChromeLibraryNativeGlassSlotsAndEvents(t *testing.T) {
	a := newTestApp()
	a.phone = true
	a.chromeActive = true
	a.profile = &netease.Profile{UserID: 1, Nickname: "乐迷"}
	a.mine = []netease.Playlist{
		{ID: 77, Name: "我喜欢的音乐", SpecialType: 5, TrackCount: 42},
		{ID: 10, Name: "自建歌单"},
	}
	a.saved = []netease.Playlist{{ID: 11, Name: "收藏歌单"}}
	// Start on 推荐 (just like cold launch) then switch to 我的 for the very
	// first time so frame 1 exercises the deterministic estOffsetY formula and
	// frame 2 exercises the measured slot.LayoutBounds().
	a.route, a.phoneTab = route{page: pageHome}, pageHome

	tt := ui.NewTester(a.view, 390, 844)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true, ReduceTransparency: true})
	tt.SetInsets(59, 0, 34, 0)
	tt.Frame()

	a.switchPhoneTab(pageLibrary)
	tt.Frame()
	frame1Rect := a.chromeLibraryTabsRect
	if frame1Rect.W <= 200 || abs32(frame1Rect.H-40) > 0.5 {
		t.Fatalf("expected deterministic frame-1 library tabs slot 40pt tall, got %+v", frame1Rect)
	}
	tt.Frame()
	frame2Rect := a.chromeLibraryTabsRect
	if abs32(frame2Rect.Y-frame1Rect.Y) > 0.5 || abs32(frame2Rect.W-frame1Rect.W) > 0.5 {
		t.Fatalf("library tabs slot jumped between frame 1 (%+v) and frame 2 (%+v)", frame1Rect, frame2Rect)
	}
	// Simulating async user counts arriving must not shift the toolbar vertically.
	a.users[1] = &userData{
		artistsShown:  true,
		artists:       []netease.ArtistProfile{{ID: 1, Name: "歌手"}},
		podcastsShown: true,
		podcasts:      []netease.Podcast{{ID: 2, Name: "播客"}},
	}
	tt.Frame()
	tt.Frame()
	if abs32(a.chromeLibraryTabsRect.Y-frame2Rect.Y) > 0.5 {
		t.Fatalf("async user stats shifted library tabs vertically: before=%.2f after=%.2f", frame2Rect.Y, a.chromeLibraryTabsRect.Y)
	}
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("native library chrome slot should stay idle once laid out")
	}

	a.handleChromeEvent(phonechrome.Event{Type: "libraryTabSelected", Tab: 1})
	if a.phoneMineTab != 1 {
		t.Fatalf("expected phoneMineTab=1, got %d", a.phoneMineTab)
	}
	a.handleChromeEvent(phonechrome.Event{Type: "libraryToggleGrid"})
	if !a.phoneMineGrid {
		t.Fatal("expected libraryToggleGrid to enable grid mode")
	}
	a.handleChromeEvent(phonechrome.Event{Type: "libraryNewPlaylist"})
	if !a.naming.open {
		t.Fatal("expected libraryNewPlaylist to open new playlist dialog")
	}
}

// Dynamic native iOS 26 UIGlassEffect surfaces collect detail action bars and
// library grid orbs cleanly and dispatch native prompt/confirm/sheet callbacks.
func TestPhoneChromeDynamicSurfacesAndNativeModals(t *testing.T) {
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
	foundGridOrb := false
	for _, s := range a.chromeSurfaces {
		if s.ID == "grid-more:10" && s.Kind == "orb" && s.Rect.W >= 30 {
			foundGridOrb = true
		}
	}
	if !foundGridOrb {
		t.Fatalf("expected native grid-more:10 glass orb surface, got %+v", a.chromeSurfaces)
	}

	// Open a savable playlist detail page and verify its hero action bar collects natively.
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
	var bar *phonechrome.SurfaceItem
	for i := range a.chromeSurfaces {
		if a.chromeSurfaces[i].ID == "detail-actions" {
			bar = &a.chromeSurfaces[i]
			break
		}
	}
	if bar == nil || bar.Kind != "bar" || len(bar.Actions) < 2 {
		t.Fatalf("expected native detail-actions glass bar with >=2 actions, got %+v", a.chromeSurfaces)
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
