package app

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Shared iOS continuous-transition curves and spring presets (§3 Rendering & Timing).
var (
	// phoneExpandCurve is the fast-start, slow-finish cubic Bézier (.32, .72, 0, 1)
	// used across phone expansions, collapses, and directional entrances.
	phoneExpandCurve = ui.CubicBezier(0.32, 0.72, 0, 1)

	// Full-screen card/photo modals.
	phoneFullExpandAnim = ui.Animation{Duration: 520 * time.Millisecond, Ease: phoneExpandCurve}
	phoneCardSpring     = ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.06, Precision: 0.002}

	// Crisp native iOS page push/pop slide (260 ms fast-out, no cross-page element flights).
	phoneNavPushAnim = ui.Animation{Duration: 260 * time.Millisecond, Ease: phoneExpandCurve}
	phoneSubFadeAnim = ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}

	// Menus, corner panels, and compact drawers (350–500 ms on phone).
	phonePanelAnim   = ui.Animation{Duration: 400 * time.Millisecond, Ease: phoneExpandCurve}
	phonePanelSpring = ui.SpringOptions{Duration: 400 * time.Millisecond, Bounce: 0.08, Precision: 0.002}

	// Selection capsule dual springs: leading edge advances quickly while
	// trailing edge follows, settling in the 400–450 ms window.
	phonePillLeadAnim  = ui.Animation{Spring: ui.SpringOptions{Duration: 245 * time.Millisecond, Bounce: 0.10, Precision: 0.05}}
	phonePillTrailAnim = ui.Animation{Spring: ui.SpringOptions{Duration: 430 * time.Millisecond, Bounce: 0.04, Precision: 0.05}}
	phonePillSettle    = ui.Animation{Duration: 420 * time.Millisecond, Ease: phoneExpandCurve}

	// Same-screen filtering and layout reflows (ease-in-out / low-bounce spring).
	phoneReflowAnim   = ui.Animation{Duration: 400 * time.Millisecond, Ease: ui.EaseInOut}
	phoneReflowSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 400 * time.Millisecond, Bounce: 0.04, Precision: 0.05}}
)

// Shared-element Match keys for Pattern a (Page Navigation) & Pattern b (Card Expansion).
type phoneNavArtMatch struct{ r route }
type phoneNavTitleMatch struct{ r route }
type phoneCardFrameMatch struct{ r route }
type phoneNavBackMatch struct {
	tab   pageKind
	depth int
}

type phoneSearchBarMatch struct{}
type phonePlaylistSearchMatch struct{ pid int64 }

type phonePhotoGalleryState struct {
	eventID int64
	pics    []string
	index   int
	origins []ui.Rect
	pull    ui.Point
	built   bool
	closing bool
}

type phoneAnchoredPanelState struct {
	anchor    ui.Rect
	pull      ui.Point
	built     bool
	closing   bool
	rowCount  int
	hoverIdx  int
	hoverRect ui.Rect
	hasHover  bool
	hlInit    bool
}

func (a *app) setPhoneMenuAnchor(r ui.Rect) {
	if r.W > 0 && r.H > 0 {
		a.phoneMenuAnchor = r
	}
	for _, st := range a.phoneAnchoredPanels {
		if st != nil && st.closing {
			st.closing = false
			st.pull = ui.Point{}
			if r.W > 0 && r.H > 0 {
				st.anchor = r
			}
		}
	}
}

// phoneMatchActive reports whether shared-element flights should bind in this
// build: active on the phone whenever an interactive edge-swipe preview or
// full-screen Now Playing cover is not simultaneously building two pages.
func (a *app) phoneMatchActive() bool {
	return a.phone && !a.phoneReducedMotion && a.phonePreviewScroll == nil && a.phoneEdge.X == 0 && !a.nowPlaying
}

func (a *app) phoneClaimMatch(key any) bool {
	if !a.phoneMatchActive() {
		return false
	}
	if a.phoneMatchSeen == nil {
		a.phoneMatchSeen = make(map[any]bool, 16)
	}
	if a.phoneMatchSeen[key] {
		return false
	}
	a.phoneMatchSeen[key] = true
	return true
}

// Page push/pop uses a single crisp horizontal slide without detaching cards,
// artwork, titles, or badges into independent scaled flights.
func (a *app) phoneNavArt(el ui.Element, r route) ui.Element {
	return el
}

func (a *app) phoneNavTitle(el ui.Element, r route) ui.Element {
	return el
}

func (a *app) phoneCardFrame(el ui.Element, r route) ui.Element {
	return el
}

func (a *app) phoneDetailSecondaryFade(c *ui.Context, el ui.Element) ui.Element {
	return el
}

// phoneRouteShortTitle returns the concise title for any route in history so
// the [ < 上页标题 ] back capsule can name where Back leads.
func (a *app) phoneRouteShortTitle(r route) string {
	switch r.page {
	case pageHome:
		return "推荐"
	case pagePodcasts:
		return "播客"
	case pageFeed:
		return "动态"
	case pageLibrary:
		return "我的"
	case pageMessages:
		if r.id != 0 {
			if t := a.msgThreads[r.id]; t != nil && t.peer.Nickname != "" {
				return t.peer.Nickname
			}
		}
		return "消息"
	case pageRelations:
		return r.relation.title()
	case pageSettings:
		return "设置"
	case pageCharts:
		return "排行榜"
	case pageDaily:
		return "每日推荐"
	case pageFM:
		return "私人 FM"
	case pageLocal:
		return "本地音乐"
	case pageRank:
		return "听歌排行"
	case pageRecent:
		return "最近播放"
	case pageCloud:
		return "音乐云盘"
	case pageSearch:
		return "搜索"
	case pagePlaylist:
		if pl := a.playlists[r.id]; pl != nil && pl.Name != "" {
			return pl.Name
		}
		return "歌单"
	case pageAlbum:
		if d := a.albums[r.id]; d != nil && d.album != nil && d.album.Name != "" {
			return d.album.Name
		}
		return "专辑"
	case pageArtist:
		if d := a.artists[r.id]; d != nil && d.profile != nil && d.profile.Name != "" {
			return d.profile.Name
		}
		return "歌手"
	case pageUser:
		if d := a.users[r.id]; d != nil && d.user != nil && d.user.Nickname != "" {
			return d.user.Nickname
		}
		return "主页"
	case pagePodcast:
		if d := a.podcasts[r.id]; d != nil && d.podcast != nil && d.podcast.Name != "" {
			return d.podcast.Name
		}
		return "播客"
	}
	return ""
}

// phoneBackTitle returns the previous page's title for the active route.
func (a *app) phoneBackTitle() string {
	if len(a.history) == 0 {
		return ""
	}
	return a.phoneRouteShortTitle(a.history[len(a.history)-1])
}

// phoneBackCapsule renders the iOS Liquid Glass [ < 上页标题 ] back button,
// preserving the "返回" accessibility label while matching the previous page's
// title via phoneNavBackMatch so titles collapse into Back and expand back out.
func (a *app) phoneBackCapsule(c *ui.Context, onDark bool, onClick func()) ui.Element {
	prevTitle := a.phoneBackTitle()
	a.phoneBackTitleText = prevTitle
	if prevTitle == "" {
		return a.phoneGlassButtonStyled(c, iconBack, "返回", onDark, onClick)
	}
	p := a.pal
	fg := p.text
	kind := glassRegular
	if onDark {
		fg = white
		kind = glassClear
	}
	b := ui.ButtonBase(c).Height(36).Padding(0, 12, 0, 8).Gap(2).Radius(18).AlignItems(ui.Center).
		Material(liquidGlass{Kind: kind, Interactive: true, OnDark: onDark}).
		Label("返回").TextColor(fg).OnClick(onClick)
	if !onDark {
		b.Shadow(0, 4, 14, -4, glassShadowColor(p.dark))
	}
	phonePressScale(c, b, 0.92)
	b.Children(func() {
		ui.Icon(c, iconBack).Size(18, 18).Shrink(0)
		ui.Text(c.Key("back-label"), prevTitle).FontSize(14.5).FontWeight(600).MaxWidth(84).SingleLine()
	})
	return b
}

// phoneCollapsingLargeTitle returns (title, baseFontSize, restYOffsetFromTop, active)
// when the current phone page uses a single-node scroll-collapsing large title
// that scales & translates directly into the centered 17pt navigation bar slot.
func (a *app) phoneCollapsingLargeTitle(c *ui.Context, safeTop float32) (string, float32, float32, bool) {
	switch a.route.page {
	case pageHome:
		return greeting(c.Now()), 32, safeTop + 3, true
	case pagePodcasts:
		if !a.podcastTab.hotPage.loaded && !a.podcastTab.loading {
			return "", 0, 0, false
		}
		topPad := safeTop + 44 + pageGap
		if a.phoneInlineRoot() {
			topPad = safeTop + 3
		}
		return "播客", 32, topPad, true
	case pageFeed:
		topPad := safeTop + 44 + pageGap
		if a.phoneInlineRoot() {
			topPad = safeTop + 3
		}
		return "动态", 32, topPad, true
	case pageCharts:
		if len(a.charts) == 0 && !a.homeLoading {
			return "", 0, 0, false
		}
		// Descriptor "每日更新" (13pt + 2pt gap ≈ 19pt) sits above the 34pt large title.
		return "排行榜", 34, safeTop + 44 + pageGap + 19, true
	case pageLocal:
		return "本地音乐", 34, safeTop + 44 + pageGap + 19, true
	case pageRank:
		return "听歌排行", 34, safeTop + 44 + pageGap, true
	case pageRecent:
		return "最近播放", 34, safeTop + 44 + pageGap + 19, true
	case pageCloud:
		return "音乐云盘", 34, safeTop + 44 + pageGap + 19, true
	case pageSettings:
		return "设置", 34, safeTop + 44 + pageGap, true
	case pageFM:
		return "私人 FM", 34, safeTop + 44 + pageGap + 19, true
	case pageRelations:
		return relationHeading(a.route.relation), 34, safeTop + 44 + pageGap + 19, true
	}
	return "", 0, 0, false
}

// phoneLargeTitleSpacer reserves the exact vertical space of a collapsible
// large title inside the page's scroll container while the single text node
// itself lives in phoneNavBar so it scales & translates without duplicate nodes
// or list-virtualization unmount.
func (a *app) phoneLargeTitleSpacer(c *ui.Context, fontSize, bottomMargin float32) ui.Element {
	slot := ui.Box(c.Key("large-title-slot")).Height(fontSize * 1.2).Margin(0, 0, bottomMargin, 0).AccessHidden(true)
	if a.phonePreviewScroll == nil {
		if b := slot.Bounds(); b.H > 0 {
			a.phoneLargeTitleSlot = b
		}
	}
	return slot
}

type phonePillStateKey struct{}

type phonePillState struct {
	ready bool
	lastL float32
	lastR float32
	span  float32
	dir   int
}

// phoneElasticPillRect drives a shared selection capsule's local rectangle
// inside host without mutating layout geometry: when target [targetL, targetR]
// shifts, the leading edge advances on phonePillLeadAnim while the trailing
// edge follows on phonePillTrailAnim, stretching mid-flight and compressing
// height by ~15% at peak elongation before settling cleanly back to baseH.
func phoneElasticPillRect(host ui.Element, targetL, targetR, baseY, baseH float32, instant bool) ui.Rect {
	st := ui.Local(host, phonePillStateKey{}, func() phonePillState { return phonePillState{} })
	targetW := max(1, targetR-targetL)
	if !st.ready || targetR <= targetL {
		host.Jump("pill-l", targetL)
		host.Jump("pill-r", targetR)
		*st = phonePillState{
			ready: true,
			lastL: targetL,
			lastR: targetR,
			span:  targetW,
		}
		return ui.Rect{X: targetL, Y: baseY, W: targetW, H: baseH}
	}
	if dL := targetL - st.lastL; abs32(dL) > 0.5 || abs32(targetR-st.lastR) > 0.5 {
		if dL >= 0 {
			st.dir = 1
		} else {
			st.dir = -1
		}
		st.span = max(abs32(dL), targetW)
		st.lastL, st.lastR = targetL, targetR
	}

	lAnim, rAnim := phonePillTrailAnim, phonePillTrailAnim
	switch {
	case instant:
		lAnim, rAnim = phoneTabTouch, phoneTabTouch
	case st.dir >= 0:
		rAnim = phonePillLeadAnim
	default:
		lAnim = phonePillLeadAnim
	}

	curL := host.AnimateTo("pill-l", targetL, lAnim)
	curR := host.AnimateTo("pill-r", targetR, rAnim)
	l, r := min(curL, curR), max(curL, curR)
	w := max(min(targetW, 12), r-l)

	denom := max(st.span*0.36, targetW*0.34, 10)
	stretch := clamp01((w - targetW) / denom)
	h := baseH * (1 - 0.15*stretch)
	y := baseY + (baseH-h)*0.5
	return ui.Rect{X: l, Y: y, W: w, H: h}
}

type phoneDirSlotKey struct{}

// phoneDirectionalDeck wraps a segmented body on the phone with a brief fade
// without drifting content sideways across the screen.
func phoneDirectionalDeck(c *ui.Context, key any, slot int, build func()) {
	deck := ui.Column(c.Key(key)).MinWidth(0).PassThrough()
	reduced := c.Preferences().ReduceMotion
	deck.Children(func() {
		pane := ui.Column(c.Key(slot)).MinWidth(0)
		if !reduced {
			pane.Transition(ui.ElementTransition{
				Animation:    &phoneSubFadeAnim,
				ExitDuration: 90 * time.Millisecond,
				Enter:        &ui.Motion{Opacity: 0},
				Exit:         &ui.Motion{Opacity: 0},
			})
		}
		pane.Children(build)
	})
}

// phoneCardModalState tracks an expanding/collapsing Pattern b card popup
// (description card, episode notes card) so it expands opaquely from its
// trigger card's origin rect over 520ms, shrinks toward 0.82 during a 1:1
// downward drag, preserves release velocity, and supports mid-flight reversal.
type phoneCardModalState struct {
	origin       ui.Rect
	originRadius float32
	pull         ui.Point
	built        bool
	closing      bool
}

func (a *app) openPhoneDesc(title, desc string, origin ui.Rect, radius float32) {
	a.phoneDescTitle = title
	a.phoneDesc = desc
	if origin.W > 0 && origin.H > 0 {
		a.phoneCardOrigin = origin
		a.phoneCardRadius = radius
	}
	if a.phoneCardModals != nil {
		if st := a.phoneCardModals["desc-card"]; st != nil && st.closing {
			st.closing = false
			st.pull = ui.Point{}
		}
	}
	mygo.Haptics.Light()
}

func (a *app) phoneCardModal(c *ui.Context, modalKey, title, subTitle string, playbackColors bool, dismiss func(), body func()) {
	width, height := c.Size()
	top, right, bottom, left := phoneSafeArea(c)
	room := max(0, width-left-right)
	panelW := min(max(260, room-32), 500)
	availH := max(220, height-top-bottom-48)
	panelH := min(availH, 480)
	targetX := left + (room-panelW)*0.5
	targetY := top + (height-top-bottom-panelH)*0.5

	p := a.pal
	fg := p.text
	if playbackColors {
		fg = white
	}
	if a.phoneCardModals == nil {
		a.phoneCardModals = make(map[string]*phoneCardModalState)
	}
	callerDismiss := dismiss
	cleanDismiss := func() {
		delete(a.phoneCardModals, modalKey)
		a.phoneCardAlpha, a.phoneCardBodyAlpha, a.phoneCardDragScale = 0, 0, 1
		callerDismiss()
	}

	st := a.phoneCardModals[modalKey]
	reduced := c.Preferences().ReduceMotion
	if st == nil {
		orig := a.phoneCardOrigin
		rad := a.phoneCardRadius
		if orig.W <= 0 || orig.H <= 0 {
			orig = ui.Rect{X: left + 36, Y: top + 96, W: max(120, room-72), H: 48}
			rad = 12
		}
		st = &phoneCardModalState{
			origin:       orig,
			originRadius: rad,
		}
		a.phoneCardModals[modalKey] = st
	}

	requestClose := func() {
		if reduced {
			cleanDismiss()
			return
		}
		st.closing = true
	}

	open := true
	ui.DialogBase(c, &open, func(backdrop, panel ui.Element) {
		if !st.built {
			st.built = true
			if reduced {
				panel.Jump("card-k", 1)
			} else {
				panel.Jump("card-k", 0)
			}
		}
		targetK := float32(1)
		if st.closing {
			targetK = 0
		}
		k := panel.AnimateTo("card-k", targetK, phoneFullExpandAnim)

		closeTravel := max(240, height-targetY)
		panel.Draggable(&st.pull, ui.DraggableOptions{
			Axis:   ui.Vertical,
			Bounds: &ui.Rect{H: closeTravel},
			Rigid:  true,
			Snap: func(projected ui.Point) ui.Point {
				if st.pull.Y > 84 || projected.Y > 135 {
					st.closing = true
					return ui.Point{Y: closeTravel}
				}
				return ui.Point{}
			},
			Animation: ui.Animation{Spring: phoneCardSpring},
		})

		pullY := max(0, panel.DragOffset().Y)
		dragT := clamp01(pullY / 220)
		dragScale := lerp(1.0, 0.82, dragT)
		a.phoneCardDragScale = dragScale

		if st.closing && (reduced || k <= 0.008 || pullY >= closeTravel-4) {
			cleanDismiss()
			return
		}

		// Concentric card geometry: 100% opaque surface at all times (§3 Rule 3).
		const outerRadius = 28
		const cardPad = 16
		curRadius := lerp(max(6, st.originRadius), outerRadius, k)
		origCX, origCY := st.origin.X+st.origin.W*0.5, st.origin.Y+st.origin.H*0.5
		targCX, targCY := targetX+panelW*0.5, targetY+panelH*0.5
		baseScale := clampL(min(st.origin.W/max(1, panelW), max(st.origin.H*2.2, 110)/max(1, panelH)), 0.28, 0.90)
		morphScale := lerp(baseScale, 1.0, k) * dragScale
		dx := (origCX - targCX) * (1 - k)
		dy := (origCY - targCY) * (1 - k)

		scrimK := k * (1 - dragT*0.65)
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46*clamp01(scrimK)))

		a.phoneCardAlpha = 1.0
		panel.Absolute().Left(targetX).Top(targetY).Width(panelW).Height(panelH).
			Radius(curRadius).Clip().
			Material(liquidGlass{Kind: glassSheet, OnDark: playbackColors}).
			TextColor(fg).
			Shadow(0, 20, 48, -12, ui.RGBA(0, 0, 0, 0.36)).
			TransformOrigin(0.5, 0.5).
			Scale(morphScale, morphScale).Translate(dx, dy).
			Label(title)
		if st.closing {
			panel.IgnoreInput(true)
		}

		// Fade windows (§3 Rule 2): body enters after 50% of expansion completes
		// and exits within the first 30% of collapse.
		var bodyAlpha float32
		switch {
		case reduced:
			bodyAlpha = 1
		case st.closing:
			bodyAlpha = clamp01((k - 0.70) / 0.30)
		default:
			bodyAlpha = clamp01((k - 0.50) / 0.50)
		}
		a.phoneCardBodyAlpha = bodyAlpha
		titleScale := lerp(0.88, 1.0, k)

		ui.Box(c).Height(14).Shrink(0).Center().Children(func() {
			ui.Box(c).Size(36, 5).Radius(2.5).Background(fg.Alpha(0.22)).Margin(6, 0, 0, 0)
		})
		ui.Row(c).Height(48).Shrink(0).Padding(0, 10, 0, cardPad).Gap(8).AlignItems(ui.Center).Children(func() {
			headTitle := title
			if subTitle != "" {
				headTitle = subTitle
			}
			ui.Text(c.Key("card-title"), headTitle).Grow(1).MinWidth(0).FontSize(18).FontWeight(700).SingleLine().
				TransformOrigin(0, 0.5).Scale(titleScale, titleScale)
			ui.ButtonBase(c.Key("dismiss")).Size(44, 44).Center().Label("关闭" + title).OnClick(requestClose).Children(func() {
				ui.Box(c).Size(30, 30).Radius(15).Center().Background(fg.Alpha(0.10)).Children(func() {
					ui.Icon(c, iconX).Size(13, 13).TextColor(fg.Alpha(0.85))
				})
			})
		})
		ui.Column(c.Key("card-body")).Grow(1).MinHeight(0).Padding(2, cardPad, cardPad, cardPad).
			Opacity(bodyAlpha).Children(body)
	})
	if !open {
		requestClose()
	}
}

// phoneAnchoredPanel opens an opaque menu/picker panel from the triggering
// control's corner over 400ms (phoneExpandCurve), staggers items in every 25ms
// once 50% open, tracks finger/pointer hover with a concentric sliding pill,
// and supports 1:1 pull-down shrink (to 0.82) or mid-flight close reversal.
func (a *app) phoneAnchoredPanel(c *ui.Context, panelKey, title string, heightLimit float32, playbackColors bool, dismiss, leading, body func()) {
	width, height := c.Size()
	top, right, bottom, left := phoneSafeArea(c)
	room := max(0, width-left-right)
	panelW := min(max(256, room-28), 348)
	maxH := max(180, height-top-bottom-20)
	panelH := min(maxH, height*0.68)
	if heightLimit > 0 {
		panelH = min(maxH, heightLimit)
	}

	p := a.pal
	fg := p.text
	if playbackColors {
		fg = white
	}
	if a.phoneAnchoredPanels == nil {
		a.phoneAnchoredPanels = make(map[string]*phoneAnchoredPanelState)
	}
	callerDismiss := dismiss
	cleanDismiss := func() {
		delete(a.phoneAnchoredPanels, panelKey)
		a.phonePanelAlpha, a.phonePanelFirstAlpha = 0, 0
		a.phonePanelHighlight = ui.Rect{}
		callerDismiss()
	}

	st := a.phoneAnchoredPanels[panelKey]
	reduced := c.Preferences().ReduceMotion
	if st == nil {
		anc := a.phoneMenuAnchor
		if anc.W <= 0 || anc.H <= 0 {
			anc = ui.Rect{X: width - right - 52, Y: top + 6, W: 36, H: 36}
		}
		st = &phoneAnchoredPanelState{
			anchor:   anc,
			hoverIdx: -1,
		}
		a.phoneAnchoredPanels[panelKey] = st
	}

	// Anchor panel to the triggering control's corner while clamping inside safe area.
	var panelX, panelY, originU, originV float32
	if st.anchor.X+st.anchor.W*0.5 >= width*0.5 {
		panelX = clampL(st.anchor.X+st.anchor.W-panelW, left+12, max(left+12, width-right-12-panelW))
		originU = clampL((st.anchor.X+st.anchor.W-panelX)/max(1, panelW), 0.68, 1.0)
	} else {
		panelX = clampL(st.anchor.X, left+12, max(left+12, width-right-12-panelW))
		originU = clampL((st.anchor.X-panelX)/max(1, panelW), 0.0, 0.32)
	}
	if st.anchor.Y+st.anchor.H*0.5 <= height*0.50 {
		panelY = clampL(st.anchor.Y+st.anchor.H+6, top+6, max(top+6, height-bottom-8-panelH))
		originV = clampL((st.anchor.Y+st.anchor.H-panelY)/max(1, panelH), 0.0, 0.30)
	} else if st.anchor.Y-panelH-6 >= top+8 {
		panelY = st.anchor.Y - panelH - 6
		originV = 1.0
	} else {
		// Tall lower-screen menu: rest against the bottom safe margin and set
		// TransformOrigin directly at the triggering control's vertical slot.
		panelY = max(top+6, height-bottom-8-panelH)
		originV = clampL((st.anchor.Y+st.anchor.H*0.5-panelY)/max(1, panelH), 0.45, 1.0)
	}
	a.phonePanelOriginU, a.phonePanelOriginV = originU, originV

	requestClose := func() {
		if reduced {
			cleanDismiss()
			return
		}
		st.closing = true
	}

	open := true
	ui.DialogBase(c, &open, func(backdrop, panel ui.Element) {
		if !st.built {
			st.built = true
			if reduced {
				panel.Jump("panel-k", 1)
			} else {
				panel.Jump("panel-k", 0)
			}
		}
		targetK := float32(1)
		if st.closing {
			targetK = 0
		}
		k := panel.AnimateTo("panel-k", targetK, phonePanelAnim)

		closeTravel := max(200, height-panelY)
		panel.Draggable(&st.pull, ui.DraggableOptions{
			Axis:   ui.Vertical,
			Bounds: &ui.Rect{H: closeTravel},
			Rigid:  true,
			Snap: func(projected ui.Point) ui.Point {
				if st.pull.Y > 72 || projected.Y > 120 {
					st.closing = true
					return ui.Point{Y: closeTravel}
				}
				return ui.Point{}
			},
			Animation: ui.Animation{Spring: phonePanelSpring},
		})
		pullY := max(0, panel.DragOffset().Y)
		dragT := clamp01(pullY / 200)
		dragScale := lerp(1.0, 0.82, dragT)

		if st.closing && (reduced || k <= 0.01 || pullY >= closeTravel-4) {
			cleanDismiss()
			return
		}

		// Concentric corner geometry: outerRadius = 24, innerPad = 8 -> item innerRadius = 16.
		const outerRadius = 24
		const innerPad = 8
		morphScale := lerp(0.24, 1.0, k) * dragScale
		backdrop.Background(ui.RGBA(0, 0, 0, 0.30*clamp01(k*(1-dragT*0.65))))

		a.phonePanelAlpha = 1.0
		panel.Absolute().Left(panelX).Top(panelY).Width(panelW).Height(panelH).
			Radius(outerRadius).Clip().
			Material(liquidGlass{Kind: glassSheet, OnDark: playbackColors}).
			TextColor(fg).
			Shadow(0, 18, 44, -10, ui.RGBA(0, 0, 0, 0.34)).
			TransformOrigin(originU, originV).
			Scale(morphScale, morphScale).
			Label(title)
		if st.closing {
			panel.IgnoreInput(true)
		}

		headerH := float32(46)
		ui.Box(c).Height(headerH).Shrink(0).BorderWidth(0, 0, 0.5, 0).BorderColor(fg.Alpha(0.09)).Children(func() {
			ui.Box(c).Absolute().Top(0).Bottom(0).Left(48).Right(48).Center().PassThrough().Children(func() {
				ui.Text(c, title).FontSize(15.5).FontWeight(650).SingleLine()
			})
			ui.Row(c).Fill().PaddingX(6).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Box(c).MinWidth(38).AlignItems(ui.Start).Children(func() {
					if leading != nil {
						leading()
					}
				})
				ui.Spacer(c)
				ui.ButtonBase(c.Key("dismiss")).Size(40, 40).Center().Label("关闭" + title).OnClick(requestClose).Children(func() {
					ui.Box(c).Size(28, 28).Radius(14).Center().Background(fg.Alpha(0.10)).Children(func() {
						ui.Icon(c, iconX).Size(12, 12).TextColor(fg.Alpha(0.85))
					})
				})
			})
		})

		bodyHost := ui.Column(c.Key("anchored-body")).Grow(1).MinHeight(0).Padding(6, innerPad, innerPad, innerPad)
		hostBounds := bodyHost.LayoutBounds()
		prevBodyTop := a.phoneActiveBodyTop
		if hostBounds.H > 0 {
			a.phoneActiveBodyTop = hostBounds.Y
		} else {
			a.phoneActiveBodyTop = panelY + headerH
		}
		if st.hasHover && !st.hlInit {
			st.hlInit = true
			bodyHost.Jump("hl-y", st.hoverRect.Y)
			bodyHost.Jump("hl-h", st.hoverRect.H)
		}
		hlY := bodyHost.AnimateTo("hl-y", st.hoverRect.Y, ui.Snappy)
		hlH := bodyHost.AnimateTo("hl-h", max(36, st.hoverRect.H), ui.Snappy)
		hlA := bodyHost.AnimateTo("hl-a", b2f(st.hasHover), ui.Snappy)
		if st.hasHover {
			a.phonePanelHighlight = ui.Rect{X: innerPad, Y: hlY, W: max(0, panelW-2*innerPad), H: hlH}
		} else {
			a.phonePanelHighlight = ui.Rect{}
		}
		bodyHost.Draw(func(pt *ui.Painter, r ui.Rect) {
			if hlA <= 0.01 {
				return
			}
			hl := ui.Rect{
				X: r.X + innerPad,
				Y: r.Y + hlY,
				W: max(0, r.W-2*innerPad),
				H: hlH,
			}
			// Concentric inner radius: outerRadius (22) - innerPad (8) = 14.
			pt.Fill(hl, fg.Alpha(0.10*hlA), 14)
		})

		prevPanel := a.activePanel
		st.rowCount = 0
		a.activePanel = st
		bodyHost.Children(body)
		a.activePanel = prevPanel
		a.phoneActiveBodyTop = prevBodyTop
	})
	if !open {
		requestClose()
	}
}

type phonePanelItemInitKey struct{}

// decoratePhonePanelRow applies Pattern f's 50%-delayed 25ms staggered entrance
// and sliding highlight tracking to an option row inside an active anchored panel.
func (a *app) decoratePhonePanelRow(c *ui.Context, row ui.Element, fg ui.Color) ui.Element {
	st := a.activePanel
	if st == nil {
		if row.Pressed() || row.Hovered() {
			row.Background(fg.Alpha(0.08))
		}
		return row
	}
	idx := st.rowCount
	st.rowCount++
	reduced := c.Preferences().ReduceMotion
	inited := ui.Local(row, phonePanelItemInitKey{}, func() bool { return false })
	if !*inited {
		*inited = true
		if reduced {
			row.Jump("item-in", 1)
		} else {
			row.Jump("item-in", 0)
		}
	}
	var itemAnim ui.Animation
	target := float32(1)
	if st.closing {
		target = 0
		itemAnim = ui.Animation{Duration: 115 * time.Millisecond, Ease: phoneExpandCurve}
	} else {
		// Staggered fade-in starts once 50% of the 400ms panel expansion (200ms)
		// completes, stepping by 25ms per row (§3 Rules 2 & 4).
		delay := 200*time.Millisecond + time.Duration(min(idx, 8))*25*time.Millisecond
		itemAnim = ui.Animation{Delay: delay, Duration: 165 * time.Millisecond, Ease: phoneExpandCurve}
	}
	alpha := row.AnimateTo("item-in", target, itemAnim)
	if reduced {
		alpha = 1
	}
	if idx == 0 {
		a.phonePanelFirstAlpha = alpha
	}
	row.Radius(14).Opacity(alpha).Translate(0, (1-alpha)*6)

	if row.Hovered() || row.Pressed() {
		if rb := row.LayoutBounds(); rb.H > 0 {
			localY := rb.Y - a.phoneActiveBodyTop
			if st.hoverIdx != idx && st.hoverIdx >= 0 {
				mygo.Haptics.Selection()
			}
			st.hoverIdx = idx
			st.hoverRect = ui.Rect{Y: localY, W: rb.W, H: rb.H}
			st.hasHover = true
		}
	}
	return row
}

// Pattern e (Data Summary & Photo Gallery) & Pattern h (Layout Reflow & Corridor Wrap).

type phonePhotoMatch struct {
	eventID int64
	idx     int
}

type phoneFMBarsMatch struct{}
type phonePlayCountMatch struct{ r route }
type phoneQueueCoverMatch struct{ idx int }
type phoneLibraryCoverMatch struct{ id int64 }
type phoneLibraryTitleMatch struct{ id int64 }

func (a *app) phoneFMBars(el ui.Element) ui.Element {
	return el
}

func (a *app) phonePlayCount(el ui.Element, r route) ui.Element {
	return el
}

func (a *app) phoneQueueCover(el ui.Element, idx int) ui.Element {
	if a.phone && !a.phoneReducedMotion {
		el.Transition(ui.ElementTransition{
			Match:        phoneQueueCoverMatch{idx: idx},
			Fly:          true,
			ScaleContent: true,
			Animation:    &phoneReflowAnim,
			ExitDuration: 130 * time.Millisecond,
		})
	}
	return el
}

func (a *app) openPhonePhotoGallery(eventID int64, pics []string, index int, origins []ui.Rect) {
	if len(pics) == 0 {
		return
	}
	index = max(0, min(index, len(pics)-1))
	a.phonePhotoGallery = &phonePhotoGalleryState{
		eventID: eventID,
		pics:    pics,
		index:   index,
		origins: origins,
	}
	if index < len(origins) && origins[index].W > 0 {
		a.phonePhotoReturnRect = origins[index]
	}
	mygo.Haptics.Light()
}

// phonePhotoViewer expands a tapped feed/event thumbnail into a fullscreen
// swipeable photo gallery over 520ms, scales the "1 / N" counter directly as a
// single node, shrinks toward 0.82 during a 1:1 downward drag, and returns
// cleanly into the currently viewed photo's thumbnail slot on close.
func (a *app) phonePhotoViewer(c *ui.Context) {
	g := a.phonePhotoGallery
	if g == nil || len(g.pics) == 0 {
		return
	}
	width, height := c.Size()
	top, right, bottom, left := phoneSafeArea(c)
	room := max(0, width-left-right)
	cardSize := min(max(220, room-24), max(220, height-top-bottom-140))
	targetX := left + (room-cardSize)*0.5
	targetY := top + (height-top-bottom-cardSize)*0.5

	ret := ui.Rect{X: targetX + cardSize*0.25, Y: targetY + cardSize*0.25, W: cardSize * 0.5, H: cardSize * 0.5}
	if g.index >= 0 && g.index < len(g.origins) && g.origins[g.index].W > 0 {
		ret = g.origins[g.index]
	}
	a.phonePhotoReturnRect = ret

	reduced := c.Preferences().ReduceMotion
	cleanDismiss := func() {
		a.phonePhotoGallery = nil
		a.phonePhotoDragScale = 1
	}
	requestClose := func() {
		if reduced {
			cleanDismiss()
			return
		}
		g.closing = true
	}

	open := true
	ui.DialogBase(c.Key("photo-viewer"), &open, func(backdrop, panel ui.Element) {
		if !g.built {
			g.built = true
			if reduced {
				panel.Jump("photo-k", 1)
			} else {
				panel.Jump("photo-k", 0)
			}
		}
		targetK := float32(1)
		if g.closing {
			targetK = 0
		}
		k := panel.AnimateTo("photo-k", targetK, phoneFullExpandAnim)

		closeTravel := max(240, height-targetY)
		panel.Draggable(&g.pull, ui.DraggableOptions{
			Axis:   ui.Vertical,
			Bounds: &ui.Rect{H: closeTravel},
			Rigid:  true,
			Snap: func(projected ui.Point) ui.Point {
				if g.pull.Y > 80 || projected.Y > 130 {
					g.closing = true
					return ui.Point{Y: closeTravel}
				}
				return ui.Point{}
			},
			Animation: ui.Animation{Spring: phoneCardSpring},
		})
		pullY := max(0, panel.DragOffset().Y)
		dragT := clamp01(pullY / 220)
		dragScale := lerp(1.0, 0.82, dragT)
		a.phonePhotoDragScale = dragScale

		if g.closing && (reduced || k <= 0.01 || pullY >= closeTravel-4) {
			cleanDismiss()
			return
		}

		backdrop.Background(ui.RGBA(0, 0, 0, 0.88*clamp01(k*(1-dragT*0.55))))

		// Opaque stage frame flying between active thumbnail slot ret and centered card.
		origCX, origCY := ret.X+ret.W*0.5, ret.Y+ret.H*0.5
		targCX, targCY := targetX+cardSize*0.5, targetY+cardSize*0.5
		baseScale := clampL(ret.W/max(1, cardSize), 0.18, 0.92)
		morphScale := lerp(baseScale, 1.0, k) * dragScale
		dx := (origCX - targCX) * (1 - k)
		dy := (origCY - targCY) * (1 - k)
		curRad := lerp(8, 20, k)

		panel.Absolute().Left(0).Top(0).Width(width).Height(height).
			Background(ui.Transparent).TextColor(white).Label("图片预览")
		if g.closing {
			panel.IgnoreInput(true)
		}

		// Top chrome fades in after 50% open and out in first 30% close; counter scales on one node.
		var chromeAlpha float32
		switch {
		case reduced:
			chromeAlpha = 1
		case g.closing:
			chromeAlpha = clamp01((k - 0.70) / 0.30)
		default:
			chromeAlpha = clamp01((k - 0.50) / 0.50)
		}
		counterScale := lerp(0.84, 1.0, k)
		ui.Row(c.Key("photo-bar")).Absolute().Top(top + 6).Left(16).Right(16).Height(44).
			AlignItems(ui.Center).Opacity(chromeAlpha).ZIndex(3).Children(func() {
			ui.Box(c).Padding(5, 12).Radius(14).Background(white.Alpha(0.14)).Children(func() {
				ui.Textf(c.Key("photo-counter"), "%d / %d", g.index+1, len(g.pics)).
					FontSize(14).FontWeight(700).FontFeatures("tnum").SingleLine().
					TransformOrigin(0.5, 0.5).Scale(counterScale, counterScale)
			})
			ui.Spacer(c)
			ui.ButtonBase(c.Key("close-photo")).Size(40, 40).Radius(20).Center().
				Background(white.Alpha(0.16)).Label("关闭图片预览").OnClick(requestClose).Children(func() {
				ui.Icon(c, iconX).Size(15, 15).TextColor(white)
			})
		})

		// Opaque photo card itself (100% alpha, zero underlying text bleed).
		stage := ui.Box(c.Key("photo-stage")).Absolute().Left(targetX).Top(targetY).
			Size(cardSize, cardSize).Radius(curRad).Clip().
			Background(ui.Hex("#141418")).
			Shadow(0, 22, 54, -12, ui.RGBA(0, 0, 0, 0.55)).
			TransformOrigin(0.5, 0.5).Scale(morphScale, morphScale).Translate(dx, dy)

		// Horizontal swipe between photos.
		swipeDX := ui.Local(stage, "swipe-dx", func() float32 { return 0 })
		if sdx, sdy, held := stage.Dragged(); held && abs32(sdx) > abs32(sdy) {
			*swipeDX += sdx
		}
		if vx, _, ended := stage.DragEnded(); ended {
			proj := *swipeDX + vx*0.08
			if proj < -48 && g.index+1 < len(g.pics) {
				g.index++
				if g.index < len(g.origins) && g.origins[g.index].W > 0 {
					a.phonePhotoReturnRect = g.origins[g.index]
				}
				mygo.Haptics.Selection()
			} else if proj > 48 && g.index > 0 {
				g.index--
				if g.index < len(g.origins) && g.origins[g.index].W > 0 {
					a.phonePhotoReturnRect = g.origins[g.index]
				}
				mygo.Haptics.Selection()
			}
			*swipeDX = 0
		}

		stage.Children(func() {
			phoneDirectionalDeck(c, "photo-slide", g.index, func() {
				ui.Box(c).Size(cardSize, cardSize).Children(func() {
					a.coverFill(c, g.pics[g.index], 800, curRad)
				})
			})
		})

		if len(g.pics) > 1 {
			ui.Row(c.Key("photo-nav")).Absolute().Bottom(max(24, bottom+18)).Left(24).Right(24).
				Height(44).AlignItems(ui.Center).Justify(ui.SpaceBetween).Opacity(chromeAlpha).ZIndex(3).Children(func() {
				prev := ui.ButtonBase(c.Key("photo-prev")).Size(44, 44).Radius(22).Center().
					Background(white.Alpha(0.16)).Label("上一张图片").Disabled(g.index == 0).
					OnClick(func() {
						if g.index > 0 {
							g.index--
							if g.index < len(g.origins) && g.origins[g.index].W > 0 {
								a.phonePhotoReturnRect = g.origins[g.index]
							}
							mygo.Haptics.Selection()
						}
					})
				if g.index == 0 {
					prev.Opacity(0.35)
				}
				prev.Children(func() { ui.Icon(c, iconBack).Size(18, 18).TextColor(white) })

				next := ui.ButtonBase(c.Key("photo-next")).Size(44, 44).Radius(22).Center().
					Background(white.Alpha(0.16)).Label("下一张图片").Disabled(g.index >= len(g.pics)-1).
					OnClick(func() {
						if g.index+1 < len(g.pics) {
							g.index++
							if g.index < len(g.origins) && g.origins[g.index].W > 0 {
								a.phonePhotoReturnRect = g.origins[g.index]
							}
							mygo.Haptics.Selection()
						}
					})
				if g.index >= len(g.pics)-1 {
					next.Opacity(0.35)
				}
				next.Children(func() { ui.Icon(c, iconForward).Size(18, 18).TextColor(white) })
			})
		}
	})
	if !open {
		requestClose()
	}
}

type phoneGridSlot struct {
	row, col int
	rect     ui.Rect // grid-local rect
}

type phoneGridMove struct {
	from, to phoneGridSlot
}

type phoneGridReflowStateKey struct{}

type phoneGridReflowState struct {
	prev   map[any]phoneGridSlot
	moves  map[any]phoneGridMove
	cellH  float32
	moving bool
}

// phoneGridCorridorPos computes a moving grid item's local (x, y, alpha) at
// normalized progress t in [0, 1]. Same-row moves interpolate X linearly;
// cross-row moves strictly follow a two-phase corridor — exiting the trailing
// end of oldRow at constant oldRow Y, then entering the leading start of newRow
// at constant newRow Y (mirrored when moving up a row) — never cutting
// diagonally across the grid (§3, §4-h).
func phoneGridCorridorPos(from, to phoneGridSlot, gridW, t float32) (x, y, alpha float32) {
	t = clamp01(t)
	if from.row == to.row {
		return lerp(from.rect.X, to.rect.X, t), to.rect.Y, 1
	}
	const split = float32(0.48)
	const margin = float32(18)
	if to.row > from.row {
		if t < split {
			u := ui.EaseIn(t / split)
			return lerp(from.rect.X, gridW+margin, u), from.rect.Y, 1 - 0.30*u
		}
		v := ui.EaseOut((t - split) / (1 - split))
		return lerp(-to.rect.W-margin, to.rect.X, v), to.rect.Y, 0.70 + 0.30*v
	}
	// Moving up to an earlier row: exit leading edge of oldRow, enter trailing edge of newRow.
	if t < split {
		u := ui.EaseIn(t / split)
		return lerp(from.rect.X, -from.rect.W-margin, u), from.rect.Y, 1 - 0.30*u
	}
	v := ui.EaseOut((t - split) / (1 - split))
	return lerp(gridW+margin, to.rect.X, v), to.rect.Y, 0.70 + 0.30*v
}

// phoneReflowGrid renders a multi-column grid whose items glide continuously
// on insert, delete, sort, or filter, routing cross-row wraps along row ends
// via phoneGridCorridorPos without diagonal grid traversal.
func (a *app) phoneReflowGrid(c *ui.Context, gridKey any, cols int, gapX, gapY float32, keys []any, buildItem func(i int)) {
	cols = max(1, cols)
	host := ui.Column(c.Key(gridKey)).Clip()
	st := ui.Local(host, phoneGridReflowStateKey{}, func() phoneGridReflowState {
		return phoneGridReflowState{
			prev:  make(map[any]phoneGridSlot),
			moves: make(map[any]phoneGridMove),
		}
	})
	winW, _ := c.Size()
	gridBounds := host.LayoutBounds()
	gridW := gridBounds.W
	if gridW <= 0 {
		gridW = max(160, winW-2*a.pagePadding())
	}
	colW := max(40, (gridW-float32(cols-1)*gapX)/float32(cols))
	cellH := st.cellH
	if cellH <= 0 {
		cellH = colW + 46
	}

	curSlots := make([]phoneGridSlot, len(keys))
	startedMove := false
	reduced := c.Preferences().ReduceMotion
	for i, k := range keys {
		r, col := i/cols, i%cols
		slot := phoneGridSlot{
			row: r,
			col: col,
			rect: ui.Rect{
				X: float32(col) * (colW + gapX),
				Y: float32(r) * (cellH + gapY),
				W: colW,
				H: cellH,
			},
		}
		curSlots[i] = slot
		if old, ok := st.prev[k]; ok && !reduced && (old.row != slot.row || old.col != slot.col) {
			st.moves[k] = phoneGridMove{from: old, to: slot}
			startedMove = true
		}
	}
	nextPrev := make(map[any]phoneGridSlot, len(keys))
	for i, k := range keys {
		nextPrev[k] = curSlots[i]
	}
	st.prev = nextPrev

	if startedMove {
		st.moving = true
		host.Jump("reflow-t", 0)
	}
	t := float32(1)
	if st.moving && !reduced {
		t = host.AnimateTo("reflow-t", 1, phoneReflowAnim)
		if t >= 0.999 {
			st.moving = false
			clear(st.moves)
		}
	} else {
		st.moving = false
		clear(st.moves)
	}

	if a.phoneGridRects == nil {
		a.phoneGridRects = make(map[any]ui.Rect, len(keys))
	}
	originX, originY := gridBounds.X, gridBounds.Y

	host.Children(func() {
		ui.Grid(c.Key("grid")).Columns(cols).GapX(gapX).GapY(gapY).Children(func() {
			for i, k := range keys {
				slot := curSlots[i]
				wrap := ui.Column(c.Key(k)).MinWidth(0)
				if wb := wrap.LayoutBounds(); wb.H > 10 && !st.moving {
					st.cellH = wb.H
				}
				curX, curY, alpha := slot.rect.X, slot.rect.Y, float32(1)
				if mv, ok := st.moves[k]; ok && st.moving {
					curX, curY, alpha = phoneGridCorridorPos(mv.from, slot, gridW, t)
					wrap.Translate(curX-slot.rect.X, curY-slot.rect.Y).Opacity(alpha).ZIndex(2)
				}
				a.phoneGridRects[k] = ui.Rect{
					X: originX + curX,
					Y: originY + curY,
					W: slot.rect.W,
					H: slot.rect.H,
				}
				idx := i
				wrap.Children(func() { buildItem(idx) })
			}
		})
	})
}
