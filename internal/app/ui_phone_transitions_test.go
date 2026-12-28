package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// Switching tabs stretches the shared selection capsule leading-edge-first, compresses its height by ~15% at peak stretch, supports mid-flight reversal, and settles with zero pending frames.
func TestPhoneElasticPillStretchAndIdle(t *testing.T) {
	a := newTestApp()
	a.phone = true
	a.profile = &netease.Profile{UserID: 1, Nickname: "乐迷"}
	a.mine = []netease.Playlist{{ID: 10, Name: "自建歌单"}}
	a.saved = []netease.Playlist{{ID: 11, Name: "收藏歌单"}}
	a.podcastTab = &podcastTab{hotPage: paged{loaded: true}}
	a.feedPage = paged{loaded: true}

	tt := ui.NewTester(a.view, 390, 844)
	tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
	tt.SetInsets(47, 0, 34, 0)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("phone view requested frames at rest before tab switch")
	}

	rest := a.phoneTabPillRect
	if rest.W <= 0 || rest.H <= 0 {
		t.Fatalf("expected non-empty resting tab pill rect, got %+v", rest)
	}

	// Switch from 推荐 (0) to 我的 (3): leading edge advances first, stretching width and compressing height ~15%.
	tapPhone(t, tt, "我的")
	minH := rest.H
	maxW := rest.W
	for range 8 {
		tt.Advance(25 * time.Millisecond)
		tt.Frame()
		cur := a.phoneTabPillRect
		if cur.W > maxW {
			maxW = cur.W
		}
		if cur.H > 0 && cur.H < minH {
			minH = cur.H
		}
	}
	if maxW < rest.W*1.25 {
		t.Fatalf("expected tab pill to stretch mid-flight: rest.W=%.2f maxW=%.2f", rest.W, maxW)
	}
	squash := 1 - minH/rest.H
	if squash < 0.08 || squash > 0.20 {
		t.Fatalf("expected ~15%% peak height compression during stretch, got %.1f%% (rest.H=%.2f minH=%.2f)", squash*100, rest.H, minH)
	}

	// Mid-flight interruption: reverse to 播客 before settling — input must never lock.
	tapPhone(t, tt, "播客")
	if a.phoneTab != pagePodcasts {
		t.Fatalf("mid-flight tab tap was ignored: phoneTab=%v", a.phoneTab)
	}

	tt.Advance(time.Second)
	tt.Frame()
	tt.Advance(time.Second)
	if tt.FramePending() {
		t.Fatal("elastic tab pill kept requesting frames after settling")
	}
	settled := a.phoneTabPillRect
	if abs32(settled.H-rest.H) > 0.5 || abs32(settled.W-rest.W) > 1.0 {
		t.Fatalf("settled tab pill did not restore dimensions: rest=%+v settled=%+v", rest, settled)
	}

	// Segmented control on 听歌排行 shares the same elastic stretch & ~15% height squash.
	oldRank := playRecord
	playRecord = func(int64, bool) ([]netease.PlayRankItem, error) { return nil, nil }
	defer func() { playRecord = oldRank }()
	a.playRankWeekLoaded, a.playRankAllLoaded = true, true
	a.open(route{page: pageRank})
	tt.Advance(time.Second)
	tt.Frame()
	segRest := a.phoneSegPillRect
	if segRest.W <= 0 || segRest.H <= 0 {
		t.Fatalf("expected non-empty segmented pill rect on 听歌排行, got %+v", segRest)
	}
	tapPhone(t, tt, "所有时间")
	segMaxW, segMinH := segRest.W, segRest.H
	for range 8 {
		tt.Advance(25 * time.Millisecond)
		tt.Frame()
		cur := a.phoneSegPillRect
		if cur.W > segMaxW {
			segMaxW = cur.W
		}
		if cur.H > 0 && cur.H < segMinH {
			segMinH = cur.H
		}
	}
	if segMaxW < segRest.W*1.15 || 1-segMinH/segRest.H < 0.08 {
		t.Fatalf("segmented pill did not stretch/squash: rest=%+v maxW=%.2f minH=%.2f", segRest, segMaxW, segMinH)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("segmented pill kept requesting frames after settling")
	}

	// ReduceMotion jumps directly to target without stretching.
	a.back()
	tt.SetPreferences(ui.Preferences{ReduceMotion: true, ReduceTransparency: true})
	tapPhone(t, tt, "推荐")
	tt.Frame()
	if abs32(a.phoneTabPillRect.W-rest.W) > 1.0 || abs32(a.phoneTabPillRect.H-rest.H) > 0.5 {
		t.Fatalf("ReduceMotion did not jump tab pill cleanly: %+v vs %+v", a.phoneTabPillRect, rest)
	}
}

// Expanding the mini player keeps the panel opaque, scales the underlying page to 0.94 with a 30% dim, flies cover/title/play button, shrinks to 0.82 on 1:1 downward drag, and handles mid-flight interruption.
func TestPhoneMiniPlayerOpaqueMorphAndUnderPageScale(t *testing.T) {
	a := newTestApp()
	a.phone = true
	a.podcastTab = &podcastTab{hotPage: paged{loaded: true}}
	a.pl.Cue([]netease.Track{{ID: 1, Name: "春日影", Artists: []netease.Artist{{Name: "MyGO!!!!!"}}}})

	tt := ui.NewTester(a.view, 390, 844)
	tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
	tt.SetInsets(47, 0, 34, 0)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	if a.phoneMiniTitleRect.W <= 0 || a.phoneMiniPlayRect.W <= 0 {
		t.Fatalf("expected mini player title and play rects to be captured, got title=%+v play=%+v", a.phoneMiniTitleRect, a.phoneMiniPlayRect)
	}

	tapPhone(t, tt, "打开正在播放")
	tt.Frame()
	if a.phoneSurfaceAlpha < 0.99 {
		t.Fatalf("expanding player panel must stay 100%% opaque, got alpha=%.3f", a.phoneSurfaceAlpha)
	}

	// Mid-expansion: underlying page scales toward 0.94 and dims toward 30%, while title & play rects are captured for flight.
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	if a.phoneUnderScale >= 0.99 || a.phoneUnderScale < 0.93 {
		t.Fatalf("expected underlying page scale approaching 0.94 mid-morph, got %.3f", a.phoneUnderScale)
	}
	if a.phoneUnderDim <= 0.05 || a.phoneUnderDim > 0.31 {
		t.Fatalf("expected underlying page dim approaching 0.30 mid-morph, got %.3f", a.phoneUnderDim)
	}
	if a.phoneFullTitleRect.W <= 0 || a.phoneFullPlayRect.W <= 0 {
		t.Fatalf("expected full player title and play rects during morph, got title=%+v play=%+v", a.phoneFullTitleRect, a.phoneFullPlayRect)
	}

	// Mid-flight interruption: start closing before open settles, then immediately reopen!
	a.startPhoneClose()
	tt.Advance(60 * time.Millisecond)
	tt.Frame()
	a.openPhonePlayer()
	tt.Frame()
	if !a.nowPlaying || a.phoneClosing {
		t.Fatalf("mid-flight reopen failed: nowPlaying=%v closing=%v", a.nowPlaying, a.phoneClosing)
	}

	// Settle open: idle budget must have zero pending frames.
	tt.Advance(time.Second)
	tt.Frame()
	tt.Advance(time.Second)
	if tt.FramePending() {
		t.Fatal("settled full-screen player kept requesting frames")
	}

	// 1:1 downward drag shrinks the dragged player card toward 0.82.
	if touch, ok := any(tt).(interface {
		FingerDown(float32, float32)
		FingerMove(float32, float32)
		FingerUp(float32, float32)
	}); ok {
		touch.FingerDown(195, 120)
		for step := 1; step <= 5; step++ {
			tt.Advance(16 * time.Millisecond)
			touch.FingerMove(195, 120+float32(step)*48)
			tt.Frame()
		}
		if a.phoneDragScale > 0.92 || a.phoneDragScale < 0.80 {
			t.Fatalf("expected 1:1 dragged player card to shrink toward 0.82, got %.3f", a.phoneDragScale)
		}
		touch.FingerUp(195, 360)
		tt.Advance(time.Second)
		tt.Frame()
		if a.nowPlaying {
			t.Fatal("releasing a 240pt downward drag did not close Now Playing")
		}
	}
}

// Pushing pages carries the previous page title into the [ < 上页标题 ] back capsule, collapses the large title continuously into the centered top bar on scroll via a single scaled node, and pops cleanly.
func TestPhoneNavBackTitleAndScrollCollapse(t *testing.T) {
	a := newTestApp()
	a.phone = true
	a.podcastTab = &podcastTab{hotPage: paged{loaded: true}}
	a.feedPage = paged{loaded: true}
	var tracks []netease.Track
	for i := range 20 {
		tracks = append(tracks, netease.Track{ID: int64(100 + i), Name: "曲目", Artists: []netease.Artist{{Name: "歌手"}}})
	}
	a.playlists[42] = &netease.Playlist{
		ID:          42,
		Name:        "深夜书房",
		Description: "给深夜读书的一张歌单，安静、缓慢，偶有钢琴。",
		Tracks:      tracks,
	}
	a.recPlaylists = []netease.Playlist{*a.playlists[42]}
	var charts []netease.Playlist
	for i := range 8 {
		charts = append(charts, netease.Playlist{ID: int64(200 + i), Name: "官方榜"})
	}
	a.charts = charts

	tt := ui.NewTester(a.view, 390, 844)
	tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
	tt.SetInsets(47, 0, 34, 0)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	// Push 排行榜 from 推荐: back capsule carries previous title "推荐".
	tapPhone(t, tt, "排行榜")
	tt.Frame()
	if a.route.page != pageCharts || a.phoneBackTitleText != "推荐" {
		t.Fatalf("expected pushed pageCharts with back title 推荐, got route=%+v backTitle=%q", a.route, a.phoneBackTitleText)
	}
	tt.Advance(time.Second)
	tt.Frame()
	restScale := a.phoneNavTitleScale
	restX := a.phoneNavTitleRect.X
	if abs32(restScale-1.0) > 0.05 || restX > 40 {
		t.Fatalf("expected resting large title at scale~1.0 and left X~20, got scale=%.2f rect=%+v", restScale, a.phoneNavTitleRect)
	}

	// Scroll down: the single title node scales toward 17pt (~0.50-0.55) and centers horizontally in the top bar.
	tt.Scroll(195, 420, 0, 90)
	tt.Frame()
	if a.phoneNavTitleScale > 0.65 || a.phoneNavTitleScale < 0.45 {
		t.Fatalf("expected scrolled title scale collapsed toward ~0.50, got %.3f", a.phoneNavTitleScale)
	}
	if a.phoneNavTitleRect.X < 100 {
		t.Fatalf("expected scrolled title X centered in top bar (>100), got %.1f", a.phoneNavTitleRect.X)
	}

	// Pop back via the [ < 推荐 ] capsule (kept accessible as "返回").
	tapPhone(t, tt, "返回")
	tt.Advance(time.Second)
	tt.Frame()
	if a.route.page != pageHome || len(a.history) != 0 {
		t.Fatalf("tapping 返回 left route=%+v history=%d", a.route, len(a.history))
	}
	tt.Advance(time.Second)
	if tt.FramePending() {
		t.Fatal("navigation kept requesting frames after returning to root")
	}

	// Shared-element push from shelf card into playlist detail.
	tapPhone(t, tt, "深夜书房")
	tt.Frame()
	if a.route != (route{page: pagePlaylist, id: 42}) || a.phoneBackTitleText != "推荐" {
		t.Fatalf("expected playlist 42 with back title 推荐, got route=%+v backTitle=%q", a.route, a.phoneBackTitleText)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("playlist detail kept requesting frames at rest")
	}
}

// Tapping a card description expands an opaque card from its origin, fades body in after 50%, shrinks toward 0.82 on 1:1 downward drag, and returns to origin on release.
func TestPhoneCardSheetPullShrinksToOrigin(t *testing.T) {
	a := newTestApp()
	a.phone = true
	a.playlists[42] = &netease.Playlist{
		ID:          42,
		Name:        "深夜书房",
		Description: "给深夜读书的一张歌单，安静、缓慢，偶有钢琴。",
		Tracks:      []netease.Track{{ID: 11, Name: "第一首"}},
	}
	a.route = route{page: pagePlaylist, id: 42}
	a.history = []route{{page: pageHome}}

	tt := ui.NewTester(a.view, 390, 844)
	tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
	tt.SetInsets(47, 0, 34, 0)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	tapPhone(t, tt, "简介")
	tt.Frame()
	if a.phoneDesc == "" || a.phoneCardOrigin.W <= 0 {
		t.Fatalf("expected phoneDesc and non-empty phoneCardOrigin, got desc=%q origin=%+v", a.phoneDesc, a.phoneCardOrigin)
	}
	if a.phoneCardAlpha < 0.99 {
		t.Fatalf("card modal must stay 100%% opaque, got alpha=%.3f", a.phoneCardAlpha)
	}
	// Early in the 520ms expansion (<50%), end-only body text has not faded in yet.
	tt.Advance(80 * time.Millisecond)
	tt.Frame()
	if a.phoneCardBodyAlpha > 0.05 {
		t.Fatalf("expected body alpha ~0 before 50%% expansion, got %.3f", a.phoneCardBodyAlpha)
	}
	// Settle open.
	tt.Advance(time.Second)
	tt.Frame()
	tt.Advance(time.Second)
	if a.phoneCardBodyAlpha < 0.99 || tt.FramePending() {
		t.Fatalf("settled card modal bodyAlpha=%.3f framePending=%v", a.phoneCardBodyAlpha, tt.FramePending())
	}

	// 1:1 downward drag shrinks the card toward 0.82 and closes on release.
	if touch, ok := any(tt).(interface {
		FingerDown(float32, float32)
		FingerMove(float32, float32)
		FingerUp(float32, float32)
	}); ok {
		touch.FingerDown(195, 260)
		for step := 1; step <= 5; step++ {
			tt.Advance(16 * time.Millisecond)
			touch.FingerMove(195, 260+float32(step)*44)
			tt.Frame()
		}
		if a.phoneCardDragScale > 0.89 || a.phoneCardDragScale < 0.80 {
			t.Fatalf("expected 1:1 dragged card modal to shrink toward 0.82, got %.3f", a.phoneCardDragScale)
		}
		touch.FingerUp(195, 480)
		tt.Advance(time.Second)
		tt.Frame()
		if a.phoneDesc != "" {
			t.Fatalf("releasing downward card drag did not close phoneDesc: %q", a.phoneDesc)
		}
		tt.Advance(time.Second)
		if tt.FramePending() {
			t.Fatal("closed card modal kept requesting frames")
		}
	}
}

// Tapping a ••• control opens an opaque Liquid Glass panel from the trigger's corner over 400ms, staggers items in after 50% at 25ms intervals, glides its highlight pill across rows, and closes cleanly.
func TestPhoneAnchoredPanelCornerStaggerAndGlide(t *testing.T) {
	a := newTestApp()
	a.phone = true
	a.profile = &netease.Profile{UserID: 1, Nickname: "乐迷"}
	pl := netease.Playlist{
		ID:     10,
		Name:   "通勤",
		Tracks: []netease.Track{{ID: 1, Name: "春日影"}, {ID: 2, Name: "迷星叫"}},
	}
	pl.Creator.UserID = 1
	pl.Creator.Nickname = "乐迷"
	a.mine = []netease.Playlist{pl}
	a.playlists[10] = &pl
	a.route = route{page: pagePlaylist, id: 10}
	a.history = []route{{page: pageLibrary}}

	tt := ui.NewTester(a.view, 390, 844)
	tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
	tt.SetInsets(47, 0, 34, 0)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	tapPhone(t, tt, "歌单操作：通勤")
	tt.Frame()
	if a.phoneMenuAnchor.W <= 0 {
		t.Fatalf("expected non-empty phoneMenuAnchor from ••• control, got %+v", a.phoneMenuAnchor)
	}
	if a.phonePanelOriginU < 0.65 || a.phonePanelOriginV > 0.35 {
		t.Fatalf("expected top-right corner transform origin for toolbar •••, got (%.2f, %.2f)", a.phonePanelOriginU, a.phonePanelOriginV)
	}
	if a.phonePanelAlpha < 0.99 {
		t.Fatalf("expected 100%% opaque anchored panel, got alpha=%.3f", a.phonePanelAlpha)
	}

	// Before 50% of 400ms (<200ms), staggered option rows have not faded in yet.
	tt.Advance(80 * time.Millisecond)
	tt.Frame()
	if a.phonePanelFirstAlpha > 0.05 {
		t.Fatalf("expected staggered items still hidden at 80ms (<50%% of 400ms), got %.3f", a.phonePanelFirstAlpha)
	}

	// Settle open.
	tt.Advance(time.Second)
	tt.Frame()
	tt.Advance(time.Second)
	if a.phonePanelFirstAlpha < 0.99 || tt.FramePending() {
		t.Fatalf("settled anchored panel firstAlpha=%.3f framePending=%v", a.phonePanelFirstAlpha, tt.FramePending())
	}

	// Sliding pointer/finger across rows glides the highlight pill smoothly.
	row1, ok1 := tt.Find("分享歌单")
	row2, ok2 := tt.Find("重命名…")
	if !ok1 || !ok2 {
		t.Fatalf("missing panel option rows: share=%v rename=%v", ok1, ok2)
	}
	tt.Move(row1.X+row1.W*0.5, row1.Y+row1.H*0.5)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	hl1 := a.phonePanelHighlight.Y
	tt.Move(row2.X+row2.W*0.5, row2.Y+row2.H*0.5)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	hl2 := a.phonePanelHighlight.Y
	if a.phonePanelHighlight.H <= 0 || hl2 <= hl1+10 {
		t.Fatalf("expected sliding highlight pill to move down from row1 to row2: hl1=%.1f hl2=%.1f rect=%+v", hl1, hl2, a.phonePanelHighlight)
	}

	tapPhone(t, tt, "关闭歌单操作")
	tt.Advance(time.Second)
	tt.Frame()
	if a.phonePlaylistTarget != 0 || tt.FramePending() {
		t.Fatalf("closing anchored panel left target=%d framePending=%v", a.phonePlaylistTarget, tt.FramePending())
	}
}

// Tapping the dock search orb flies into the top search bar, and filtering songs inside a playlist glides matching rows smoothly from their prior Y coordinates to the filtered list.
func TestPhoneSearchFilterSmoothMove(t *testing.T) {
	a := newTestApp()
	a.phone = true
	a.podcastTab = &podcastTab{hotPage: paged{loaded: true}}
	a.feedPage = paged{loaded: true}
	pl := &netease.Playlist{
		ID:   42,
		Name: "练习曲",
		Tracks: []netease.Track{
			{ID: 1, Name: "春日影", Artists: []netease.Artist{{Name: "MyGO!!!!!"}}},
			{ID: 2, Name: "迷星叫", Artists: []netease.Artist{{Name: "MyGO!!!!!"}}},
			{ID: 3, Name: "碧天伴走", Artists: []netease.Artist{{Name: "MyGO!!!!!"}}},
		},
	}
	a.playlists[42] = pl

	tt := ui.NewTester(a.view, 390, 844)
	tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
	tt.SetInsets(47, 0, 34, 0)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	tapPhone(t, tt, "搜索歌曲、歌手、播客")
	tt.Frame()
	if a.route.page != pageSearch {
		t.Fatalf("expected pageSearch after tapping search orb, got route=%+v", a.route)
	}
	tapPhone(t, tt, "返回")
	tt.Advance(time.Second)
	tt.Frame()

	// Open playlist 42 and activate in-playlist search.
	a.open(route{page: pagePlaylist, id: 42})
	tt.Advance(time.Second)
	tt.Frame()
	tapPhone(t, tt, "在歌单内搜索")
	tt.Advance(time.Second)
	tt.Frame()

	beforeRow, ok := tt.Find("碧天伴走")
	if !ok {
		t.Fatal("missing third track 碧天伴走 before filter")
	}

	// Filter to "碧天": row 3 becomes row 1, gliding smoothly upward via MoveAnimation rather than snapping on frame 0.
	a.playlistFilter.query = "碧天"
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	midRow, ok := tt.Find("碧天伴走")
	if !ok {
		t.Fatal("missing filtered track 碧天伴走 mid-glide")
	}
	tt.Advance(time.Second)
	tt.Frame()
	afterRow, ok := tt.Find("碧天伴走")
	if !ok {
		t.Fatal("missing filtered track 碧天伴走 after settle")
	}
	if !(midRow.Y < beforeRow.Y-4 && midRow.Y > afterRow.Y+4) {
		t.Fatalf("expected matching row to glide smoothly upward: before=%.1f mid=%.1f after=%.1f", beforeRow.Y, midRow.Y, afterRow.Y)
	}
	tt.Advance(time.Second)
	if tt.FramePending() {
		t.Fatal("filtered playlist kept requesting frames after settling")
	}
}

// Tapping a feed thumbnail expands an opaque fullscreen photo viewer, switching to photo 2 updates the return slot to thumbnail 2, and 1:1 downward drag shrinks toward 0.82 back into thumbnail 2.
func TestPhonePhotoGallerySharedThumbReturn(t *testing.T) {
	a := newTestApp()
	a.phone = true
	a.phoneTab = pageFeed
	a.route = route{page: pageFeed}
	a.profile = &netease.Profile{UserID: 1, Nickname: "乐迷"}
	a.podcastTab = &podcastTab{hotPage: paged{loaded: true}}
	ev := netease.Event{
		ID:       88,
		ThreadID: "R_EVENT_88",
		Time:     1700000000000,
		User:     netease.User{UserID: 2, Nickname: "摄影师"},
	}
	ev.Content.Msg = "演出现场返图"
	for _, u := range []string{"pic-1", "pic-2", "pic-3"} {
		ev.Pictures = append(ev.Pictures, struct {
			SquareURL string `json:"squareUrl"`
		}{SquareURL: u})
	}
	a.feedEvents = []netease.Event{ev}
	a.feedPage = paged{loaded: true}

	tt := ui.NewTester(a.view, 390, 844)
	tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
	tt.SetInsets(47, 0, 34, 0)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	thumb1, ok1 := tt.Find("动态图片 1")
	thumb2, ok2 := tt.Find("动态图片 2")
	if !ok1 || !ok2 || thumb2.X <= thumb1.X+20 {
		t.Fatalf("expected horizontal feed thumbnails, got thumb1=%+v (%v) thumb2=%+v (%v)", thumb1, ok1, thumb2, ok2)
	}

	tapPhone(t, tt, "动态图片 1")
	tt.Frame()
	if a.phonePhotoGallery == nil || a.phonePhotoGallery.index != 0 {
		t.Fatalf("expected open photo gallery at index 0, got %+v", a.phonePhotoGallery)
	}
	if abs32(a.phonePhotoReturnRect.X-thumb1.X) > 2 {
		t.Fatalf("expected return rect at thumb1 (%+v), got %+v", thumb1, a.phonePhotoReturnRect)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("photo gallery kept requesting frames at rest")
	}

	// Switch to photo 2: return target must follow to thumb2's slot.
	tapPhone(t, tt, "下一张图片")
	tt.Advance(time.Second)
	tt.Frame()
	if a.phonePhotoGallery.index != 1 || abs32(a.phonePhotoReturnRect.X-thumb2.X) > 2 {
		t.Fatalf("expected gallery index 1 returning to thumb2 (%+v), got idx=%d rect=%+v", thumb2, a.phonePhotoGallery.index, a.phonePhotoReturnRect)
	}

	// 1:1 downward drag shrinks toward 0.82 and closes back into thumb2.
	if touch, ok := any(tt).(interface {
		FingerDown(float32, float32)
		FingerMove(float32, float32)
		FingerUp(float32, float32)
	}); ok {
		touch.FingerDown(195, 340)
		for step := 1; step <= 5; step++ {
			tt.Advance(16 * time.Millisecond)
			touch.FingerMove(195, 340+float32(step)*44)
			tt.Frame()
		}
		if a.phonePhotoDragScale > 0.89 || a.phonePhotoDragScale < 0.80 {
			t.Fatalf("expected 1:1 dragged photo card to shrink toward 0.82, got %.3f", a.phonePhotoDragScale)
		}
		touch.FingerUp(195, 560)
		tt.Advance(time.Second)
		tt.Frame()
		if a.phonePhotoGallery != nil || tt.FramePending() {
			t.Fatalf("expected photo gallery closed & idle, got gallery=%+v pending=%v", a.phonePhotoGallery, tt.FramePending())
		}
	}
}

// Toggling grid/list on 我的 reflows playlists, and prepending an item in the 2-column grid wraps cross-row items strictly out the old row's trailing end and in the next row's leading start (zero diagonal Y interpolation).
func TestPhoneGridReflowCorridorNoDiagonal(t *testing.T) {
	a := newTestApp()
	a.phone = true
	items := []int64{101, 102, 103}

	tt := ui.NewTester(func(c *ui.Context) {
		keys := make([]any, len(items))
		for i, id := range items {
			keys[i] = id
		}
		ui.Column(c).Fill().Padding(16).Children(func() {
			a.phoneReflowGrid(c, "test-grid", 2, 14, 16, keys, func(idx int) {
				ui.Box(c).Height(120)
			})
		})
	}, 390, 844)
	tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
	tt.SetInsets(47, 0, 34, 0)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	// Item 102 is at (row 0, col 1); item 103 is at (row 1, col 0).
	old102 := a.phoneGridRects[int64(102)]
	row1Ref := a.phoneGridRects[int64(103)]
	if old102.W <= 0 || row1Ref.Y <= old102.Y+40 {
		t.Fatalf("unexpected initial 2-col grid rects: 102=%+v 103=%+v", old102, row1Ref)
	}

	// Insert item 100 at index 0: item 102 wraps from (row 0, col 1) -> (row 1, col 0)!
	items = append([]int64{100}, items...)
	tt.Frame()

	sawPhase1Right := false
	sawPhase2Left := false
	for range 16 {
		tt.Advance(25 * time.Millisecond)
		tt.Frame()
		cur := a.phoneGridRects[int64(102)]
		onOldRow := abs32(cur.Y-old102.Y) < 1.5
		onNewRow := abs32(cur.Y-row1Ref.Y) < 1.5
		if !onOldRow && !onNewRow {
			t.Fatalf("cross-row item 102 cut diagonally across grid! cur.Y=%.1f (oldRowY=%.1f, newRowY=%.1f)", cur.Y, old102.Y, row1Ref.Y)
		}
		if onOldRow && cur.X > old102.X+4 {
			sawPhase1Right = true
		}
		if onNewRow && cur.X < row1Ref.X-4 {
			sawPhase2Left = true
		}
	}
	if !sawPhase1Right || !sawPhase2Left {
		t.Fatalf("expected two-phase corridor exit-right & enter-left: phase1Right=%v phase2Left=%v", sawPhase1Right, sawPhase2Left)
	}

	tt.Advance(time.Second)
	tt.Frame()
	settled102 := a.phoneGridRects[int64(102)]
	if abs32(settled102.X-row1Ref.X) > 1.5 || abs32(settled102.Y-row1Ref.Y) > 1.5 {
		t.Fatalf("item 102 did not land cleanly at (row 1, col 0): settled=%+v want=%+v", settled102, row1Ref)
	}
	tt.Advance(time.Second)
	if tt.FramePending() {
		t.Fatal("reflow grid kept requesting frames after settling")
	}
}





