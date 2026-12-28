package app

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/phonechrome"
	"netease-music-mygo/internal/player"
)

var phoneTabs = []struct {
	page  pageKind
	title string
	icon  *ui.SVG
}{
	{pageHome, "推荐", iconHome},
	{pagePodcasts, "播客", iconPodcast},
	{pageFeed, "动态", iconFeed},
	{pageLibrary, "我的", iconUser},
}

type phoneNavigation struct {
	route            route
	history, forward []route
}

func (a *app) switchPhoneTab(page pageKind) {
	a.phoneEdge, a.phoneBackArmed = ui.Point{}, false
	if page == a.phoneTab {
		// Tapping the tab again pops its navigation to the root, as
		// Apple's tabs do; at the root already, it scrolls back to the top.
		if len(a.history) > 0 {
			a.phoneNavDir = -1
			a.history, a.forward = nil, nil
			a.dropPhoneScrolls(1)
			a.show(a.phoneTabRoot(page))
			return
		}
		r := a.phoneTabRoot(page)
		if r == a.route {
			a.ls().ScrollTo(0, ui.Start)
			a.ps().ScrollTo(0, 0, ui.Smooth)
			if page == pageFeed {
				a.refreshFeed()
			}
			return
		}
		a.phoneNavDir = 0
		a.show(r)
		return
	}
	a.phoneNavDir = 0
	r := route{page: page}
	history, forward := []route(nil), []route(nil)
	if a.phoneRoutes == nil {
		a.phoneRoutes = make(map[pageKind]phoneNavigation)
	}
	a.phoneRoutes[a.phoneTab] = phoneNavigation{a.route, a.history, a.forward}
	if previous, ok := a.phoneRoutes[page]; ok {
		r, history, forward = previous.route, previous.history, previous.forward
	}
	a.phoneTab, a.history, a.forward, a.nowPlaying = page, history, forward, false
	a.show(r)
	mygo.Haptics.Selection()
}

// phoneTabRoot is the route a tab's root page shows.
func (a *app) phoneTabRoot(page pageKind) route {
	return route{page: page}
}

func (a *app) phoneView(c *ui.Context) {
	c.Root().Background(a.pal.bg)
	a.phoneReducedMotion = c.Preferences().ReduceMotion
	clear(a.phoneMatchSeen)
	if a.chromeActive {
		a.beginChromeSurfaces(c)
	}
	tr := a.pl.Current()
	if tr == nil {
		a.phoneIslandOpen = false
	}
	if a.nowPlaying && tr != nil && !a.chromeActive {
		if !a.phoneShown {
			// The player rises into view on the pull machinery, which
			// starts it under the fold and brings it up in paint-only frames.
			// A drag on the mini player drives the morph itself.
			a.phoneShown = true
			a.phoneOpening = a.phoneMiniAxis != phoneAxisY
			if a.phoneOpening {
				mygo.Haptics.Light()
			}
		}
		var revealPage bool
		ui.Overlay(c, func() { revealPage = a.phoneNowPlaying(c, tr) })
		if revealPage {
			a.phonePages(c, tr, true)
		}
		if !a.phoneClosing {
			a.phonePlaybackSheet(c, tr)
		}
	} else {
		if !a.chromeActive {
			a.phonePull, a.phoneClosing, a.phoneShown = ui.Point{}, false, false
			a.phoneCoverOff = 0
			a.phoneSheetHeld, a.phoneSheetAxis, a.phoneSheetDX, a.phoneSheetDY = "", 0, 0, 0
			if a.phoneMiniHeld == "" {
				// A press holding the mini player still owns its totals.
				a.phoneMiniAxis, a.phoneMiniDX, a.phoneMiniDY = 0, 0, 0
				a.phoneOpenPull = 0
			}
			a.phonePaneAnim = false
			a.phoneMorph = phoneMorph{}
			a.phoneGhostLive = false
			a.phoneStaged, a.phonePullOpen, a.phoneClosingRides = false, false, false
			a.phoneCoverRect, a.phonePlayerMoving = ui.Rect{}, false
			a.phoneFullTitleRect, a.phoneFullTitleSz, a.phoneFullPlayRect = ui.Rect{}, 0, ui.Rect{}
			a.phoneDragBox, a.phoneDragRadius, a.phoneDragStartK = ui.Rect{}, 0, 0
			a.phoneSurfaceAlpha, a.phoneUnderScale, a.phoneUnderDim, a.phoneDragScale = 0, 1, 0, 1
		}
		a.phonePages(c, tr, false)
	}
	if !a.chromeActive || !a.nowPlaying {
		a.phoneAlbumComments(c.Key("album-comments-sheet"))
		a.phoneEventComments(c.Key("event-comments-sheet"))
		a.phoneTrackSheet(c.Key("track-actions-sheet"))
		a.phoneProgramSheet(c.Key("program-sheet"))
		a.phonePlaylistActionsSheet(c.Key("playlist-actions-sheet"))
		a.phonePlaylistPicker(c.Key("playlist-picker"))
		if a.phoneDesc != "" {
			if a.chromeActive && a.chrome != nil {
				key := a.phoneDescTitle + "\x00" + a.phoneDesc
				if a.chromeNativeDescKey != key {
					a.chromeNativeDescKey = key
					a.chrome.PresentTextSheet("简介", a.phoneDescTitle, a.phoneDesc, a.pal.dark)
				}
			} else {
				desc := a.phoneDesc
				a.phoneCardModal(c.Key("desc-sheet"), "desc-card", "简介", a.phoneDescTitle, false, func() {
					a.phoneDesc, a.phoneDescTitle = "", ""
				}, func() {
					ui.Scroll(c.Key("desc-body")).Grow(1).MinHeight(0).Padding(4, 4).Children(func() {
						ui.Text(c, desc).FontSize(15).LineHeight(1.58).Selectable()
					})
				})
			}
		} else {
			a.chromeNativeDescKey = ""
		}
		a.phonePhotoViewer(c)
		a.loginDialog(c)
		a.playlistNameDialog(c)
		a.deletePlaylistDialog(c)
	}
	if !a.chromeActive || !a.nowPlaying {
		a.flushPhoneToast(c)
	}
	if a.chromeActive {
		_, _, bottom, _ := a.phoneWindowSafeArea(c)
		a.syncPhoneChrome(c, tr, bottom)
	}
}

// npCoverMatch is the shared element the player's cover and the lyrics
// header's thumbnail are for their Magic Move, of one track.
// phonePressScale gives a phone control the little give of a press: it
// shrinks toward amount while held and springs back on release.
func phonePressScale(c *ui.Context, e ui.Element, amount float32) {
	pose := ui.Pose{Scale: 1}
	if e.Pressed() {
		pose.Scale = amount
	}
	e.AnimatePose(pose, ui.Snappy)
}

const (
	phoneDockInset    = 16
	phoneDockGap      = 8
	phonePlayerCorner = 36
	phoneMiniSize     = 56
	phoneMiniRadius   = 22
	phoneTabHeight    = 58
)

// phoneDock floats over the current tab and gives Now Playing a measured
// destination to return to, pairing the 4-tab Liquid Glass capsule with
// the standalone floating Search orb.
func (a *app) phoneDock(c *ui.Context, tr *netease.Track, bottom float32, covered bool) {
	p := a.pal
	_, right, _, left := phoneSafeArea(c)
	winW, winH := c.Size()
	inset := max(phoneDockInset, (winW-left-right-560)/2)
	foot := max(10, bottom-14)
	if !covered && !(a.route.page == pageMessages && a.route.id != 0) {
		edge := ui.Box(c.Key("phone-bottom-edge")).Absolute().Left(0).Right(0).Bottom(0).
			Height(bottom + a.phoneDockHeight(bottom, winW, winH)).PassThrough().
			Material(glass.ScrollEdge{Bottom: true, Background: p.bg})
		edge.Opacity(edgeShown(edge, a.underBottom))
	}
	if a.chromeActive {
		// Native iOS 26 UIGlassContainerEffect dock renders the floating Tab bar,
		// Search orb, MiniPlayer, and SortBar above the Metal surface.
		return
	}
	dock := ui.Column(c.Key("phone-dock")).Absolute().Left(left + inset).Right(right + inset).
		Bottom(foot).Gap(phoneDockGap).AccessHidden(covered)
	dock.Children(func() {
		if a.route.page == pagePlaylist && a.sortingFor(a.route.id) {
			a.phoneSortBar(c)
		}
		if tr != nil {
			a.phoneMiniPlayer(c, tr)
		}
		totalW := min(winW-left-right-2*inset, 560)
		ui.Row(c.Key("dock-bar")).Gap(8).AlignItems(ui.Center).Children(func() {
			a.phoneTabBar(c.Key("phone-tabs"), max(1, totalW-phoneTabHeight-8))
			a.phoneSearchOrb(c.Key("search-orb"))
		})
	})
}

// phoneSearchOrb is the standalone circular Liquid Glass search button at
// the right of the dock, reachable from every page with one thumb.
func (a *app) phoneSearchOrb(c *ui.Context) {
	p := a.pal
	active := a.route.page == pageSearch
	var tint ui.Color
	fg := p.text
	if active {
		tint, fg = p.accent.Alpha(0.88), p.onAccent
	}
	orb := ui.ButtonBase(c).Size(phoneTabHeight, phoneTabHeight).Shrink(0).Radius(phoneTabHeight/2).Center().
		Material(liquidGlass{Interactive: true, Tint: tint}).
		Shadow(0, 6, 24, -6, glassShadowColor(p.dark)).
		Label("搜索歌曲、歌手、播客").TextColor(fg).
		OnClick(func() {
			a.phoneSearchEditing = true
			mygo.Haptics.Light()
			if a.route.page == pageSearch {
				a.searchBox.Focus(c)
				return
			}
			a.open(route{page: pageSearch})
		})
	phonePressScale(c, orb, 0.91)
	orb.Children(func() {
		ui.Icon(c, iconSearch).Size(21, 21)
	})
}

// phoneSortBar sits above the dock while sorting: it says what is chosen
// and offers the one-step way to the end, for a song the finger cannot
// carry that far.
func (a *app) phoneSortBar(c *ui.Context) {
	p := a.pal
	s := &a.sorting
	bar := ui.Row(c.Key("sort-bar")).Height(48).Shrink(0).PaddingX(16).Gap(10).Radius(24).AlignItems(ui.Center).
		Material(liquidGlass{}).Shadow(0, 6, 24, -6, glassShadowColor(p.dark))
	bar.Children(func() {
		if s.track != 0 {
			ui.Text(c, "已选 1 首").FontSize(13).FontWeight(650).TextColor(p.text)
			ui.Spacer(c)
			topBtn := pillButton(c.Key("sort-to-top"), nil, "置顶", p.hover.Over(p.bg), p.text).Height(34).PaddingX(12).Label("置顶")
			if s.sending {
				topBtn.Disabled(true).Opacity(0.4)
			} else if topBtn.Clicked() {
				a.moveSortTrackToTop()
			}
			end := pillButton(c.Key("sort-to-end"), nil, "置底", p.hover.Over(p.bg), p.text).Height(34).PaddingX(12).Label("置底")
			if s.sending {
				end.Disabled(true).Opacity(0.4)
			} else if end.Clicked() {
				a.moveSortTrackToEnd()
			}
			return
		}
		ui.Text(c, "长按歌曲可拖动，点选可置顶或置底").FontSize(12.5).TextColor(p.muted).Grow(1).SingleLine()
	})
}

var phoneTabSnap = ui.Animation{Spring: ui.SpringOptions{Duration: 310 * time.Millisecond, Bounce: 0.18}}
var phoneTabTouch = ui.Animation{Duration: time.Nanosecond}

type phoneTabDrag struct {
	from, last int
	dx, dy     float32
}

func (d phoneTabDrag) horizontal() bool {
	return d.from >= 0 && abs32(d.dx) > 8 && abs32(d.dx) > abs32(d.dy)
}

func (d phoneTabDrag) slot(slotW float32) float32 {
	return clampL(float32(d.from)+d.dx/slotW, 0, float32(len(phoneTabs)-1))
}

func phoneTabIndex(page pageKind) int {
	for i, tab := range phoneTabs {
		if page == tab.page {
			return i
		}
	}
	return 0
}

func (a *app) phoneTabBar(c *ui.Context, fallbackW float32) {
	const padding = float32(4)
	const outerRadius = phoneTabHeight / 2
	const innerRadius = outerRadius - padding // Concentric: 29 - 4 = 25
	p := a.pal
	bar := ui.Row(c.Key("tab-capsule")).Grow(1).MinWidth(0).Height(phoneTabHeight).Radius(outerRadius).Padding(padding).
		Material(liquidGlass{}).Shadow(0, 6, 24, -6, glassShadowColor(p.dark))
	drag := ui.Local(bar, "drag", func() phoneTabDrag { return phoneTabDrag{from: -1, last: -1} })
	width := bar.LayoutBounds().W
	if width <= 0 {
		width = fallbackW
	}
	slotW := max(1, (width-2*padding)/float32(len(phoneTabs)))
	selected := phoneTabIndex(a.phoneTab)
	onSearch := a.route.page == pageSearch

	showLens := !onSearch || drag.horizontal()
	slot := float32(selected)
	instant := false
	liftTarget := float32(0)
	if drag.horizontal() {
		slot = drag.slot(slotW)
		instant = true
		liftTarget = 1
	}
	baseH := float32(phoneTabHeight - 2*padding)
	targetL := padding + 1 + slot*slotW
	targetR := targetL + max(1, slotW-2)
	pill := phoneElasticPillRect(bar, targetL, targetR, padding, baseH, instant)
	lift := bar.AnimateTo("drag-lift", liftTarget, ui.Snappy)
	if showLens {
		if lift > 0 {
			growX, growY := 2.5*lift, 1.8*lift
			pill = ui.Rect{X: pill.X - growX, Y: pill.Y - growY, W: pill.W + 2*growX, H: pill.H + 2*growY}
		}
		a.phoneTabPillRect = pill
	} else {
		a.phoneTabPillRect = ui.Rect{}
	}
	dark := p.dark
	bar.Draw(func(pt *ui.Painter, r ui.Rect) {
		if !showLens || pill.W <= 0 || pill.H <= 0 {
			return
		}
		box := ui.Rect{X: r.X + pill.X, Y: r.Y + pill.Y, W: pill.W, H: pill.H}
		rad := min(innerRadius+2*lift, min(box.W, box.H)*0.5)
		if !dark {
			pt.Shadow(box, rad, 0, 2, 10, -3, ui.RGBA(0, 0, 0, 0.08+0.06*lift))
		}
		liquidGlass{Kind: glassLens, Lift: lift}.PaintMaterial(pt, box, [4]float32{rad, rad, rad, rad})
	})

	bar.Children(func() {
		held := false
		for i, tab := range phoneTabs {
			isSel := i == selected && !onSearch
			fg := p.text
			if isSel {
				fg = p.accent
			}
			b := ui.ButtonBase(c.Key(tab.page)).Column().Grow(1).Basis(0).MinWidth(0).Radius(innerRadius).Center().
				Role(ui.RoleTab).Checked(isSel).Label(tab.title).TextColor(fg).
				OnClick(func() { a.switchPhoneTab(tab.page) })
			if dx, dy, ok := b.Dragged(); ok {
				held = true
				if drag.from < 0 {
					*drag = phoneTabDrag{from: i, last: i}
				}
				drag.dx, drag.dy = drag.dx+dx, drag.dy+dy
				if drag.horizontal() {
					nearest := int(math.Round(float64(drag.slot(slotW))))
					if nearest != drag.last {
						drag.last = nearest
						mygo.Haptics.Selection()
					}
				}
			}
			if vx, _, ended := b.DragEnded(); ended && drag.horizontal() {
				projected := *drag
				projected.dx += vx * 0.10
				i := int(math.Round(float64(projected.slot(slotW))))
				if i != selected || onSearch {
					a.switchPhoneTab(phoneTabs[i].page)
				}
			}
			// Adjacent tabs shift subtly outward via paint-only Pose while the
			// active tab's label stands slightly taller — zero layout reflow.
			neighborShift := float32(0)
			if !onSearch && i != selected {
				if i < selected {
					neighborShift = -2.5
				} else {
					neighborShift = 2.5
				}
			}
			b.Children(func() {
				pose := ui.Pose{X: neighborShift, Scale: 1}
				if b.Pressed() {
					pose.Scale = 0.90
				} else if isSel {
					pose.Scale = 1.03
				}
				label := ui.Column(c).Center().Gap(3).AnimatePose(pose, phonePillSettle)
				label.Children(func() {
					ui.Icon(c, tab.icon).Size(20, 20)
					ui.Text(c, tab.title).FontSize(10).FontWeight(600)
				})
			})
		}
		if !held {
			*drag = phoneTabDrag{from: -1, last: -1}
		}
	})
}

func clampL(v, lo, hi float32) float32 {
	return max(lo, min(v, hi))
}

// phoneHeaderInFlow reports whether the page keeps the header in its
// column: the search field and the playlist search sit in it, the other
// routes under the collapsing navigation bar.
func (a *app) phoneHeaderInFlow() bool {
	return a.route.page == pageSearch || (a.route.page == pagePlaylist && a.phonePlaylistSearch && a.phonePreviewScroll == nil)
}

// phoneDetailBackdrop reports whether the current route begins with a dark
// blurred artwork header behind the top navigation bar.
func (a *app) phoneDetailBackdrop() bool {
	switch a.route.page {
	case pagePlaylist, pageAlbum, pagePodcast, pageArtist, pageUser, pageDaily:
		return true
	}
	return false
}

// phoneNavBar is the collapsing bar over the top of the phone's pages:
// on inline root tabs it stays completely clear at rest (no hollow band)
// and frosts in once scrolled; on pushed pages it carries Back and the
// page's single canonical toolbar actions.
func (a *app) phoneNavBar(c *ui.Context, top float32, canBack bool) {
	p := a.pal
	winW, _ := c.Size()
	scrollY := a.ps().Y
	sorting := a.route.page == pagePlaylist && a.sortingFor(a.route.id)
	inlineRoot := !canBack && a.phoneInlineRoot()
	if !canBack {
		a.phoneBackTitleText = ""
	}
	largeTitle, baseSize, restY, hasLarge := "", float32(0), float32(0), false
	if !sorting {
		largeTitle, baseSize, restY, hasLarge = a.phoneCollapsingLargeTitle(c, top)
	}
	edgeH := top + 56
	if a.chromeActive && a.route.page == pageMessages && a.route.id == 0 && a.profile != nil {
		// Extend the frosted scroll edge beneath the pinned native Messages category bar.
		edgeH = top + 108
	}
	edge := ui.Box(c.Key("phone-top-edge")).Absolute().Top(0).Left(0).Right(0).Height(edgeH).PassThrough()
	var shown float32
	switch {
	case a.route.page == pagePlaylist || a.route.page == pageAlbum || a.route.page == pagePodcast:
		shown = clamp01(scrollY / 56)
		edge.Material(phoneTopEdge{Background: p.bg})
		edge.Opacity(shown)
	case hasLarge:
		// Frost the top edge in 1:1 scroll lockstep with the collapsing large title
		// so the shrinking title never floats unbacked over scrolling cards.
		shown = clamp01(scrollY / 56)
		edge.Material(phoneTopEdge{Background: p.bg})
		edge.Opacity(shown)
	case a.route.page == pageMessages && a.route.id == 0:
		// Compact pushed inbox header: always shows its inline title.
		shown = 1
		edge.Material(phoneTopEdge{Background: p.bg})
		edge.Opacity(edgeShown(edge, a.underTop))
	default:
		edge.Material(phoneTopEdge{Background: p.bg})
		shown = edgeShown(edge, a.underTop)
		edge.Opacity(shown)
	}
	if sorting {
		shown = 1
		edge.Opacity(1)
	}

	if hasLarge {
		// Single-node scroll-collapsing title (§3 Rule 2): scales & translates
		// directly from its large resting slot into the centered 17pt top bar
		// without duplicating a second cross-fading text node.
		collapseT := clamp01(scrollY / 56)
		x0 := a.pagePadding()
		overscroll := max(0, -scrollY)
		if slot := a.phoneLargeTitleSlot; a.phonePreviewScroll == nil && a.phoneEdge.X == 0 && slot.H > 0 {
			if slot.X > 0 {
				x0 = slot.X
			}
			// MyGo clamps ScrollState.Y to >= 0 and applies rubberband pull-down
			// via Scroll contentOver, which shifts slot.Bounds().Y below restY.
			if scrollY <= 0.5 && slot.Y > restY {
				overscroll = slot.Y - restY
			}
		}
		targetScale := float32(17.0) / baseSize
		scale := lerp(1.0, targetScale, collapseT)
		if overscroll > 0 {
			scale = 1.0 + min(0.05, overscroll/500)
		}
		var tw, th float32
		if a.phoneNavTitleKey.text == largeTitle && a.phoneNavTitleKey.size == baseSize {
			tw, th = a.phoneNavTitleDim.w, a.phoneNavTitleDim.h
		} else {
			tw, th = c.MeasureText(0, ui.Span{Text: largeTitle, Size: baseSize, Weight: 800, LetterSpacing: -0.5})
			if th <= 0 {
				th = baseSize * 1.2
			}
			a.phoneNavTitleKey.text, a.phoneNavTitleKey.size = largeTitle, baseSize
			a.phoneNavTitleDim.w, a.phoneNavTitleDim.h = tw, th
		}
		cy0 := restY + th*0.5 + overscroll
		visW := tw * targetScale
		minCenterLeft := float32(64)
		if canBack {
			minCenterLeft = 104
		}
		x1 := clampL((winW-visW)*0.5, minCenterLeft, max(minCenterLeft, winW-64-visW))
		cy1 := top + 22
		curX := lerp(x0, x1, collapseT)
		curCY := lerp(cy0, cy1, collapseT)
		a.phoneNavTitleScale = scale
		a.phoneNavTitleRect = ui.Rect{X: curX, Y: curCY - th*scale*0.5, W: tw * scale, H: th * scale}

		// Scale BEFORE Translate: MyGo's Transform.Then applies earlier ops first,
		// so scaling first keeps (curX-x0, curCY-cy0) in unscaled screen DIPs.
		ui.Text(c.Key("nav-large-title"), largeTitle).
			Absolute().Left(x0).Top(cy0-th*0.5).
			FontSize(baseSize).FontWeight(800).LetterSpacing(-0.5).SingleLine().
			IgnoreInput(true).TransformOrigin(0, 0.5).
			Scale(scale, scale).Translate(curX-x0, curCY-cy0)
	}

	if inlineRoot && shown <= 0.01 {
		return
	}
	if !hasLarge {
		// End-only compact inline title fades in once ~50% of the header collapse completes.
		titleOpacity := clamp01((shown - 0.48) / 0.52)
		if (a.route.page == pageMessages && a.route.id == 0) || sorting {
			titleOpacity = 1
		}
		if title := a.phoneTitle(); title != "" {
			ui.Box(c).Absolute().Top(top).Left(96).Right(96).Height(44).Center().PassThrough().Children(func() {
				ui.Text(c.Key("nav-inline-title"), title).FontSize(17).FontWeight(600).SingleLine().Opacity(titleOpacity)
			})
		}
	}
	if a.chromeActive {
		// Native iOS 26 PhoneGlassTopBarView renders fixed top-bar glass capsules
		// (Back, Playlist toolbar, Read-All pill, Sort cancel/done) above Metal.
		return
	}
	onDark := a.phoneDetailBackdrop() && shown < 0.55 && !sorting
	row := ui.Row(c).Absolute().Top(top).Left(0).Right(0).Height(44).PaddingX(16).Gap(8).AlignItems(ui.Center)
	if inlineRoot {
		row.Opacity(shown).PassThrough()
	}
	row.Children(func() {
		if sorting {
			cancel := ui.ButtonBase(c.Key("sort-cancel")).Height(36).PaddingX(6).Radius(18).Label("取消排序").OnClick(a.cancelSorting)
			if a.sorting.sending {
				cancel.Disabled(true).Opacity(0.4)
			}
			cancel.Children(func() { ui.Text(c, "取消").FontSize(15).TextColor(p.accent) })
		} else if canBack {
			a.phoneBackCapsule(c.Key("back"), onDark, a.back)
		}
		ui.Spacer(c)
		if sorting {
			label := "完成"
			if a.sorting.sending {
				label = "保存中…"
			}
			done := ui.ButtonBase(c.Key("sort-done")).Height(36).PaddingX(6).Radius(18).Label("完成排序").OnClick(a.confirmSorting)
			if a.sorting.sending {
				done.Disabled(true).Opacity(0.4)
			}
			done.Children(func() { ui.Text(c, label).FontSize(15).FontWeight(650).TextColor(p.accent) })
			return
		}
		if inlineRoot {
			return
		}
		switch a.route.page {
		case pagePlaylist:
			if pl := a.playlists[a.route.id]; pl != nil {
				a.phonePlaylistToolbar(c, pl, onDark)
			}
		case pageMessages:
			if a.route.id == 0 && a.profile != nil {
				a.phoneReadAllPill(c)
			}
		}
	})
}

// phonePlaylistToolbar renders the playlist page's top-right actions as one
// unified Liquid Glass capsule: in-playlist search plus, when the listener
// owns or saved the playlist, its unified ••• menu.
func (a *app) phonePlaylistToolbar(c *ui.Context, pl *netease.Playlist, onDark bool) {
	canManage := a.ownsPlaylist(pl.ID) != nil || (a.savable(pl) && a.isSaved(pl))
	if !canManage {
		a.phoneGlassButtonStyled(c.Key("search-playlist"), iconSearch, "在歌单内搜索", onDark, func() {
			a.phonePlaylistSearch, a.phonePlaylistEditing = true, true
			a.ls().ScrollTo(0, ui.Start)
		})
		return
	}
	p := a.pal
	fg := p.text
	kind := glassRegular
	if onDark {
		fg = white
		kind = glassClear
	}
	pill := ui.Row(c.Key("playlist-toolbar")).Height(36).PaddingX(4).Gap(2).Radius(18).AlignItems(ui.Center).
		Material(liquidGlass{Kind: kind, OnDark: onDark})
	if !onDark {
		pill.Shadow(0, 4, 14, -4, glassShadowColor(p.dark))
	}
	pill.Children(func() {
		search := ui.ButtonBase(c.Key("search-playlist")).Size(34, 30).Radius(15).Center().
			Label("在歌单内搜索").TextColor(fg).OnClick(func() {
			a.phonePlaylistSearch, a.phonePlaylistEditing = true, true
			a.ls().ScrollTo(0, ui.Start)
		})
		phonePressScale(c, search, 0.91)
		search.Children(func() { ui.Icon(c, iconSearch).Size(17, 17) })

		ui.Box(c).Width(0.5).Height(14).Background(fg.Alpha(0.18)).AccessHidden(true)

		more := ui.ButtonBase(c.Key("playlist-more")).Size(34, 30).Radius(15).Center().
			Label("歌单操作：" + pl.Name).TextColor(fg)
		phonePressScale(c, more, 0.91)
		more.Children(func() { ui.Icon(c, iconMore).Size(17, 17) })
		if more.Clicked() {
			a.setPhoneMenuAnchor(more.Bounds())
			a.phonePlaylistTarget = pl.ID
		}
	})
}

// phoneReadAllPill sits in the compact top bar of the phone's 私信 inbox.
func (a *app) phoneReadAllPill(c *ui.Context) {
	p := a.pal
	label := "全部已读"
	if a.msgCleaning {
		label = "正在清理…"
	}
	b := ui.ButtonBase(c.Key("read-all")).Height(34).PaddingX(12).Radius(17).Gap(5).AlignItems(ui.Center).
		Material(liquidGlass{Interactive: true}).
		Shadow(0, 4, 14, -4, glassShadowColor(p.dark)).
		Label(label).Disabled(a.msgCleaning)
	if a.msgCleaning {
		b.Opacity(0.45)
	}
	phonePressScale(c, b, 0.94)
	b.Children(func() {
		ui.Icon(c, iconCheck).Size(14, 14).TextColor(p.accent)
		ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(p.text).SingleLine()
	})
	if b.Clicked() {
		a.readAllMessages()
	}
}

// phoneInFlowOrbButton is a 40x40 in-flow translucent circular button styled to
// match iOS 26 Liquid Glass capsules while scrolling pixel-locked inside Metal
// lists with zero cross-thread jitter.
func (a *app) phoneInFlowOrbButton(c *ui.Context, icon *ui.SVG, label string, onClick func()) ui.Element {
	p := a.pal
	bg := ui.RGBA(255, 255, 255, 0.72)
	bgPress := ui.RGBA(255, 255, 255, 0.88)
	rim := ui.RGBA(0, 0, 0, 0.09)
	fg := p.text
	if p.dark {
		bg = ui.RGBA(255, 255, 255, 0.06)
		bgPress = ui.RGBA(255, 255, 255, 0.14)
		rim = ui.RGBA(255, 255, 255, 0.16)
		fg = white
	}
	b := ui.ButtonBase(c).Size(40, 40).Radius(20).Center().
		Background(bg).Border(0.5, rim).
		Label(label).TextColor(fg).FocusRing(false).OnClick(onClick)
	if b.Pressed() {
		b.Background(bgPress)
	}
	if !p.dark {
		b.Shadow(0, 2, 10, -3, ui.RGBA(0, 0, 0, 0.08))
	}
	phonePressScale(c, b, 0.92)
	b.Children(func() {
		ui.Icon(c, icon).Size(16.5, 16.5)
	})
	return b
}

// phoneGlassButton is one of the round Liquid Glass buttons of the phone's
// headers and navigation bars.
func (a *app) phoneGlassButton(c *ui.Context, icon *ui.SVG, label string, onClick func()) ui.Element {
	return a.phoneGlassButtonStyled(c, icon, label, false, onClick)
}

func (a *app) phoneGlassButtonStyled(c *ui.Context, icon *ui.SVG, label string, onDark bool, onClick func()) ui.Element {
	p := a.pal
	fg := p.text
	kind := glassRegular
	if onDark {
		fg = white
		kind = glassClear
	}
	b := ui.ButtonBase(c).Size(36, 36).Radius(18).Center().
		Material(liquidGlass{Kind: kind, Interactive: true, OnDark: onDark}).
		Label(label).TextColor(fg).OnClick(onClick)
	if !onDark {
		b.Shadow(0, 4, 14, -4, glassShadowColor(p.dark))
	}
	phonePressScale(c, b, 0.92)
	b.Children(func() {
		ui.Icon(c, icon).Size(18, 18)
	})
	return b
}

// phoneTitle is the inline title of the collapsing navigation bar, which
// shows once the page has scrolled under it.
func (a *app) phoneTitle() string {
	switch a.route.page {
	case pageHome:
		return "推荐"
	case pagePodcasts:
		return "播客"
	case pageFeed:
		return "动态"
	case pageMessages:
		if a.route.id != 0 {
			if t := a.msgThreads[a.route.id]; t != nil && t.peer.Nickname != "" {
				return t.peer.Nickname
			}
		}
		return "消息"
	case pageRelations:
		return a.route.relation.title()
	case pageLibrary:
		return "我的"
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
	case pagePlaylist:
		if a.sortingFor(a.route.id) {
			if a.sorting.track != 0 {
				return "已选 1 首"
			}
			return "排序"
		}
		if pl := a.playlists[a.route.id]; pl != nil {
			return pl.Name
		}
	case pageAlbum:
		if d := a.albums[a.route.id]; d != nil && d.album != nil {
			return d.album.Name
		}
	case pageArtist:
		if d := a.artists[a.route.id]; d != nil && d.profile != nil {
			return d.profile.Name
		}
	case pageUser:
		if d := a.users[a.route.id]; d != nil && d.user != nil {
			return d.user.Nickname
		}
	case pagePodcast:
		if d := a.podcasts[a.route.id]; d != nil && d.podcast != nil {
			return d.podcast.Name
		}
	}
	return ""
}

func (a *app) phoneHeader(c *ui.Context, canBack bool) {
	p := a.pal
	top, _, _, _ := phoneSafeArea(c)
	if a.route.page == pageSearch {
		ui.Column(c.Key("phone-header")).Padding(top+8, 20, 10, 20).Shrink(0).Children(func() {
			ui.Row(c.Key("search-row")).Gap(8).AlignItems(ui.Center).Children(func() {
				if canBack {
					// KeepFocus: taking the tap's focus would blur the
					// field, the binding would clear editing, and the
					// header's rebuild mid-press could lose the click.
					iconButton(c.Key("back"), iconBack, 20, p.accent, "返回").Size(44, 44).KeepFocus().OnClick(func() {
						a.query = a.route.query
						a.endPhoneSearch()
						a.back()
					})
				}
				ui.Column(c.Key("search-field")).Grow(1).MinWidth(0).Children(func() {
					if a.phonePreviewScroll == nil {
						a.searchField(c)
						return
					}
					a.phoneSearchPreview(c)
				})
			})
		})
		return
	}
	ui.Row(c.Key("phone-header")).Padding(top+4, 12, 4, 12).MinHeight(top + 48).Shrink(0).Gap(6).AlignItems(ui.Center).Children(func() {
		if canBack {
			iconButton(c.Key("back"), iconBack, 20, p.accent, "返回").Size(44, 44).OnClick(a.back)
		}
		if a.route.page == pagePlaylist && a.phonePlaylistSearch {
			a.playlistSearch(c.Key("playlist-search"))
			cancelBtn := ui.ButtonBase(c.Key("cancel-playlist-search")).MinWidth(44).Height(44).Shrink(0).Center().Label("取消歌单搜索").OnClick(func() {
				a.phonePlaylistSearch, a.phonePlaylistEditing = false, false
				a.clearPlaylistSearch()
			})
			cancelBtn.Children(func() { ui.Text(c, "取消").FontSize(14).TextColor(p.accent) })
		}
	})
}

func (a *app) phoneSearchPreview(c *ui.Context) {
	p := a.pal
	text, color := a.route.query, p.text
	if text == "" {
		text, color = "搜索歌曲、歌手、播客", p.muted
	}
	preview := ui.Row(c).Height(40).Radius(12).PaddingX(10).Gap(7).AlignItems(ui.Center).Background(phoneSearchFill(p))
	preview.Children(func() {
		ui.Icon(c, iconSearch).Size(14, 14).TextColor(p.muted)
		ui.Text(c, text).FontSize(15).TextColor(color).SingleLine().MinWidth(0).Shrink(1)
	})
}

// phoneSearchHistory is the search tab's idle body: the searches lately
// made and a grid of charts to browse.
func (a *app) phoneSearchHistory(c *ui.Context) {
	if len(a.charts) == 0 && !a.homeLoading && !a.searchBrowseAsked {
		a.searchBrowseAsked = true
		a.loadHome()
	}
	if len(a.hotSearches) == 0 && !a.hotLoading && !a.hotAsked && !a.hotFailed {
		a.hotAsked, a.hotLoading = true, true
		go func() {
			list, err := fetchHotSearches()
			a.post(func() {
				a.hotLoading = false
				if err != nil || len(list) == 0 {
					// Hides silently; showing the page again retries.
					a.hotFailed = true
					return
				}
				a.hotSearches = list
			})
		}()
	}
	p := a.pal
	a.scrollPage(c, func() {
		if len(a.settings.SearchHistory) > 0 {
			ui.Row(c).AlignItems(ui.Center).Margin(0, 0, 8, 0).Children(func() {
				ui.Text(c, "搜索历史").FontSize(16).FontWeight(700).Grow(1)
				iconButton(c.Key("clear-history"), iconTrash, 17, p.muted, "清除搜索历史").Size(44, 32).
					OnClick(a.clearSearchHistory)
			})
			// The chips wrap by hand, two rows at most: there is no flow
			// element, so the first row's break is measured up front and
			// whatever is left clips after the second row.
			winW, _ := c.Size()
			budget := winW - 2*a.pagePadding()
			split := len(a.settings.SearchHistory)
			x := float32(0)
			for i, q := range a.settings.SearchHistory {
				w, _ := c.MeasureText(0, ui.Span{Text: q, Size: 13})
				w += 28
				if x > 0 && x+8+w > budget {
					split = i
					break
				}
				x += w + 8
			}
			ui.Column(c).Gap(8).Children(func() {
				x = 0
				ui.Row(c).Gap(8).Children(func() {
					for _, q := range a.settings.SearchHistory[:split] {
						a.phoneHistoryChip(c, q)
					}
				})
				if split < len(a.settings.SearchHistory) {
					ui.Row(c).Gap(8).Children(func() {
						for _, q := range a.settings.SearchHistory[split:] {
							w, _ := c.MeasureText(0, ui.Span{Text: q, Size: 13})
							w += 28
							if x > 0 && x+8+w > budget {
								break
							}
							x += w + 8
							a.phoneHistoryChip(c, q)
						}
					})
				}
			})
		}
		a.phoneHotSearches(c)
		if len(a.charts) == 0 {
			return
		}
		ui.Text(c, "浏览榜单").FontSize(16).FontWeight(700).Margin(20, 0, 12, 0)
		ui.Grid(c).Columns(2).Gap(12).Children(func() {
			for i := range a.charts {
				pl := &a.charts[i]
				b := ui.ButtonBase(c.Key(pl.ID)).AspectRatio(1.6).Radius(12).Clip().Label(pl.Name).
					OnClick(func() { a.open(route{page: pagePlaylist, id: pl.ID}) })
				phonePressScale(c, b, 0.97)
				b.Children(func() {
					a.coverFill(c, pl.Cover(), 400, 12)
					ui.Box(c).Absolute().Left(0).Right(0).Bottom(0).Height(56).PassThrough().
						LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
							{Color: ui.RGBA(0, 0, 0, 0), At: 0},
							{Color: ui.RGBA(0, 0, 0, 0.62), At: 1},
						}})
					ui.Text(c, pl.Name).Absolute().Left(10).Bottom(8).Right(10).FontSize(15).FontWeight(700).
						TextColor(white).SingleLine()
				})
			}
		})
	})
}

// endPhoneSearch leaves the field's editing: the popup closes, and the
// focus parks on the anchor so its return to the input can't rearm it.
func (a *app) endPhoneSearch() {
	a.phoneSearchEditing = false
	a.dismissSuggestions()
	if a.phoneSearchPopup != nil {
		a.phoneSearchPopup(false)
	}
	if a.phoneSearchBlur != nil {
		a.phoneSearchBlur()
	}
}

// phoneHistoryChip is one past search, tapped to run it again.
func (a *app) phoneHistoryChip(c *ui.Context, q string) {
	// KeepFocus: a tap that blurs the field ends editing mid-press, which
	// rekeys the header and loses the click before it lands.
	b := ui.ButtonBase(c.Key("history:" + q)).Height(32).PaddingX(14).Radius(16).Center().KeepFocus().FocusRing(false).
		Label(q).OnClick(func() {
		a.endPhoneSearch()
		a.search(q)
	})
	if b.Pressed() {
		b.Background(a.pal.press)
	} else {
		b.Background(a.pal.hover)
	}
	b.Children(func() {
		ui.Text(c, q).FontSize(13).SingleLine()
	})
}

// phoneHotSearches is the 热搜榜 card of NetEase's trending keywords.
func (a *app) phoneHotSearches(c *ui.Context) {
	p := a.pal
	if len(a.hotSearches) == 0 {
		if !a.hotLoading || a.hotFailed {
			return
		}
		s := a.pageShimmer(c)
		ui.Column(c).Radius(14).Background(p.hover).Padding(14).Gap(2).Margin(20, 0, 0, 0).Children(func() {
			s.text(c, 16, 1.3).Width(64).Margin(0, 0, 6, 0)
			for range 10 {
				ui.Row(c).Height(40).Gap(10).AlignItems(ui.Center).Children(func() {
					s.text(c, 15, 1.3).Width(14)
					s.text(c, 15, 1.3).Grow(1).MaxWidth(160)
				})
			}
		})
		return
	}
	ui.Column(c).Radius(14).Background(p.hover).Padding(14).Margin(20, 0, 0, 0).Children(func() {
		ui.Text(c, "热搜榜").FontSize(16).FontWeight(700).Margin(0, 0, 6, 0)
		for i, h := range a.hotSearches[:min(10, len(a.hotSearches))] {
			word := h.Word
			b := ui.ButtonBase(c.Key("hot:" + word)).Height(40).Gap(10).AlignItems(ui.Center).KeepFocus().FocusRing(false).
				Label(word).OnClick(func() {
				a.endPhoneSearch()
				a.search(word)
			})
			if b.Pressed() {
				b.Background(p.press)
			}
			rank := i + 1
			b.Children(func() {
				ui.Box(c).Width(24).Center().Children(func() {
					t := ui.Text(c, fmt.Sprint(rank)).FontSize(15).FontWeight(700).FontFeatures("tnum")
					if rank <= 3 {
						t.TextColor(p.accent)
					} else {
						t.TextColor(p.muted)
					}
				})
				ui.Text(c, word).FontSize(15).Grow(1).Shrink(1).MinWidth(0).SingleLine()
				if badge := hotBadge(h.Icon); badge != "" {
					ui.Text(c, badge).FontSize(10).FontWeight(700).TextColor(p.accent).
						Padding(2, 6).Radius(8).Border(0.5, p.accent.Alpha(0.4))
				}
			})
		}
	})
}

// hotBadge reads the icon type NetEase marks a hot search with.
func hotBadge(icon int) string {
	switch icon {
	case 1:
		return "热"
	case 2:
		return "新"
	case 4:
		return "爆"
	}
	return ""
}

// phoneLikedCard is the 我喜欢的音乐 card of the 我的 page: an accent
// heart square, the name over its count, and the heart-mode pill.
func (a *app) phoneLikedCard(c *ui.Context, pl *netease.Playlist) {
	p := a.pal
	target := route{page: pagePlaylist, id: pl.ID}
	card := ui.ButtonBase(c.Key("liked")).Height(72).Radius(14).PaddingX(14).Gap(12).AlignItems(ui.Center).Margin(0, 0, 4, 0).
		Background(p.hover).Label("我喜欢的音乐")
	if card.Pressed() {
		card.Background(p.press)
	}
	phonePressScale(c, card, 0.98)
	card.Children(func() {
		art := ui.Box(c.Key("liked-art")).Size(48, 48).Radius(10).Center().
			LinearGradient(ui.LinearGradient{Angle: 145, From: p.accent, To: p.accent.Mix(ui.RGB(0, 0, 0), 0.35)})
		a.phoneNavArt(art, target)
		art.Children(func() {
			ui.Icon(c, iconHeartFill).Size(22, 22).TextColor(white)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			title := ui.Text(c.Key("liked-title"), "我喜欢的音乐").FontSize(16).FontWeight(600).SingleLine()
			a.phoneNavTitle(title, target)
			n := a.playlistTrackCount(pl)
			ui.Textf(c, "%d 首", n).FontSize(13).TextColor(p.muted).SingleLine()
		})
		icon, text, run := a.heartModeAction()
		pill := ui.ButtonBase(c.Key("heart")).Height(38).PaddingX(12).Gap(5).Radius(19).AlignItems(ui.Center).
			Background(p.bg).Label(text)
		phonePressScale(c, pill, 0.95)
		pill.Children(func() {
			ui.Icon(c, icon).Size(13, 13).TextColor(p.accent)
			ui.Text(c, text).FontSize(12.5).FontWeight(600).TextColor(p.accent).SingleLine()
		})
		if pill.Clicked() {
			mygo.Haptics.Light()
			run()
		}
	})
	if card.Clicked() {
		a.open(route{page: pagePlaylist, id: pl.ID})
	}
}

// phonePlaylistRows lists playlists on the 我的 page: a cover, the name
// over a count, the actions control, divided by hairlines.
func (a *app) phonePlaylistRows(c *ui.Context, lists []netease.Playlist, manage bool) {
	p := a.pal
	for i := range lists {
		pl := &lists[i]
		if i > 0 {
			ui.Box(c).Height(1).Margin(0, 0, 0, 62).Background(p.hairline)
		}
		b := ui.ButtonBase(c.Key(pl.ID)).Height(68).Gap(10).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).Label(pl.Name)
		if b.Pressed() || b.Hovered() {
			b.Background(p.hover)
		}
		canManage := manage && pl.SpecialType != 5
		target := route{page: pagePlaylist, id: pl.ID}
		b.Children(func() {
			cov := a.cover(c.Key("cov"), pl.Cover(), 120, 52, 6)
			a.phoneNavArt(cov, target)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				title := ui.Text(c.Key("title"), pl.Name).FontSize(16).SingleLine()
				a.phoneNavTitle(title, target)
				n := a.playlistTrackCount(pl)
				ui.Textf(c, "歌单 · %d 首", n).FontSize(13).TextColor(p.muted).SingleLine()
			})
			if canManage {
				a.phonePlaylistActions(c.Key("playlist-actions"), pl)
			}
		})
		if b.Clicked() {
			a.open(route{page: pagePlaylist, id: pl.ID})
		}
	}
}

// phoneTabs is a row of capsule tabs on the phone (artist, user, FM):
// they share one elastic selection capsule that leads with its front edge,
// compresses ~15% at peak stretch, and settles cleanly.
func (a *app) phoneTabs(c *ui.Context, selected *int, labels ...string) bool {
	p := a.pal
	before := *selected
	n := len(labels)
	if n == 0 {
		return false
	}
	const height, pad = 34, 3
	row := ui.Row(c).Gap(2).Padding(pad).Radius(height / 2).AlignItems(ui.Center).
		Background(p.hover).AlignSelf(ui.Start)
	type tabGeom struct{ l, r float32 }
	geoms := ui.Local(row, "tab-geoms", func() []tabGeom { return nil })
	var targetL, targetR float32
	if *selected >= 0 && *selected < len(*geoms) && (*geoms)[*selected].r > (*geoms)[*selected].l {
		targetL, targetR = (*geoms)[*selected].l, (*geoms)[*selected].r
	} else {
		estW := float32(56)
		targetL = pad + float32(*selected)*(estW+2)
		targetR = targetL + estW
	}
	pill := phoneElasticPillRect(row, targetL, targetR, pad, height-2*pad, false)
	dark := p.dark
	pillFill := ui.RGB(255, 255, 255)
	if dark {
		pillFill = ui.RGBA(255, 255, 255, 0.18)
	}
	row.Draw(func(pt *ui.Painter, r ui.Rect) {
		if pill.W <= 0 || pill.H <= 0 {
			return
		}
		box := ui.Rect{X: r.X + pill.X, Y: r.Y + pill.Y, W: pill.W, H: pill.H}
		rad := box.H * 0.5
		if !dark {
			pt.Shadow(box, rad, 0, 1, 4, 0, ui.RGBA(0, 0, 0, 0.12))
		}
		pt.Fill(box, pillFill, rad)
		paintPillHighlight(pt, box, rad, dark)
	})
	rowR := row.LayoutBounds()
	nextGeoms := make([]tabGeom, n)
	row.Children(func() {
		for i, l := range labels {
			on := i == *selected
			b := ui.ButtonBase(c.Key(l)).Height(height - 2*pad).PaddingX(14).Radius((height - 2*pad) / 2).Center().
				Role(ui.RoleTab).Checked(on).Label(l)
			if br := b.LayoutBounds(); br.W > 0 && rowR.W > 0 {
				nextGeoms[i] = tabGeom{l: br.X - rowR.X, r: br.X - rowR.X + br.W}
			}
			fg, weight := p.muted, 500
			if on {
				fg, weight = p.text, 650
			}
			b.Children(func() {
				ui.Text(c, l).FontSize(14).FontWeight(weight).TextColor(fg).SingleLine()
			})
			if b.Clicked() {
				*selected = i
			}
		}
	})
	if len(nextGeoms) > 0 && nextGeoms[0].r > nextGeoms[0].l {
		*geoms = nextGeoms
	}
	if *selected != before {
		mygo.Haptics.Selection()
		return true
	}
	return false
}

// phoneSegmented is a full-width zero-lag in-flow Liquid Glass segmented
// control with an elastic leading-edge-first sliding pill and concentric radii.
func (a *app) phoneSegmented(c *ui.Context, selected *int, labels []string, display ...string) bool {
	p := a.pal
	const height, inset, radius = 40, 3, 20
	const innerRadius = radius - inset // Concentric full pill: 20 - 3 = 17
	divider := ui.RGBA(60, 60, 67, 0.14)
	if p.dark {
		divider = ui.RGBA(255, 255, 255, 0.14)
	}
	before := *selected
	n := len(labels)
	parts := ui.SegmentedBase(c, selected, n)
	// Drive the elastic pill in normalized slot units (0..n*100) rather than raw
	// pixels so mounting (frame 1 LayoutBounds().W == 0 -> measured width on frame 2)
	// or rotation never triggers a spurious spring jump on the pill.
	const slotUnit = float32(100)
	normL := float32(*selected) * slotUnit
	normR := normL + slotUnit
	normPill := phoneElasticPillRect(parts.Track, normL, normR, inset, height-2*inset, false)
	lift := clamp01(abs32(normPill.X-normL) / (slotUnit * 0.35))
	trackW := parts.Track.LayoutBounds().W
	if trackW <= 2*inset {
		winW, _ := c.Size()
		trackW = max(120, winW-2*a.pagePadding())
	}
	segW := max(1, (trackW-2*inset)/float32(max(1, n)))
	a.phoneSegPillRect = ui.Rect{
		X: inset + (normPill.X/slotUnit)*segW,
		Y: normPill.Y,
		W: (normPill.W / slotUnit) * segW,
		H: normPill.H,
	}
	dark := p.dark
	trackBg := ui.RGBA(255, 255, 255, 0.72)
	trackRim := ui.RGBA(0, 0, 0, 0.09)
	if dark {
		trackBg = ui.RGBA(255, 255, 255, 0.06)
		trackRim = ui.RGBA(255, 255, 255, 0.16)
	}
	parts.Track.Grow(1).MinWidth(0).Height(height).Padding(inset).Radius(radius).
		Background(trackBg).Border(0.5, trackRim)
	if !dark {
		parts.Track.Shadow(0, 2, 10, -3, ui.RGBA(0, 0, 0, 0.08))
	}
	parts.Track.Draw(func(pt *ui.Painter, r ui.Rect) {
		if n == 0 || r.W <= 2*inset {
			return
		}
		realSegW := (r.W - 2*inset) / float32(n)
		pill := ui.Rect{
			X: r.X + inset + (normPill.X/slotUnit)*realSegW,
			Y: r.Y + normPill.Y,
			W: (normPill.W / slotUnit) * realSegW,
			H: normPill.H,
		}
		for i := 1; i < n; i++ {
			x := r.X + inset + float32(i)*realSegW
			if x >= pill.X-4 && x <= pill.X+pill.W+4 {
				continue
			}
			pt.Fill(ui.Rect{X: x - 0.4, Y: r.Y + 10, W: 0.8, H: r.H - 20}, divider, 0)
		}
		rad := min(float32(innerRadius), pill.H*0.5)
		if !dark {
			pt.Shadow(pill, rad, 0, 1.5, 5, 0, ui.RGBA(0, 0, 0, 0.10))
			pt.Fill(pill, ui.RGBA(255, 255, 255, lerp(0.82, 0.90, lift)), rad)
		} else {
			pt.Fill(pill, ui.RGBA(255, 255, 255, lerp(0.16, 0.22, lift)), rad)
		}
	}).Children(func() {
		for i, l := range labels {
			shown := l
			if i < len(display) && display[i] != "" {
				shown = display[i]
			}
			on := i == *selected
			seg := parts.Segment(i).Grow(1).Basis(0).MinWidth(0).Height(height - 2*inset).Center().Radius(innerRadius).Label(l)
			weight := 500
			fg := p.muted
			if dark {
				fg = ui.RGBA(255, 255, 255, 0.64)
			}
			if on {
				weight = 600
				fg = p.text
				if dark {
					fg = white
				}
			}
			seg.Children(func() {
				ui.Text(c, shown).FontSize(13).FontWeight(weight).TextColor(fg).FontFeatures("tnum").SingleLine()
			})
		}
	})
	if *selected != before {
		mygo.Haptics.Selection()
		return true
	}
	return false
}

// heartModeAction is the 心动模式 pill's icon, text and click, shared by
// the liked card and the playlist action bar.
func (a *app) heartModeAction() (*ui.SVG, string, func()) {
	switch {
	case a.pl.Radio() == heartRadio:
		return iconX, "退出心动模式", a.exitRadio
	case a.startingRadio() == heartRadio:
		return iconHeartFill, "取消开启心动模式", a.startHeartMode
	default:
		return iconHeartFill, "心动模式", a.startHeartMode
	}
}

func (a *app) openPhonePlayer() {
	a.dismissSuggestions()
	a.phoneSearchEditing, a.phonePlaylistEditing = false, false
	a.phoneDetails = false
	a.phoneSheet = phoneSheetClosed
	if a.chromeActive {
		a.nowPlaying = true
		a.chromeMorphing = true
		if a.chrome != nil {
			a.chrome.RequestOpenPlayer(true)
		}
		if a.npWin != nil {
			a.npWin.Invalidate()
		}
		return
	}
	if a.nowPlaying && a.phoneClosing {
		// Mid-flight interruption: take over from the current closing frame
		// without resetting or waiting for the close to land.
		a.phoneClosing, a.phoneClosingRides = false, false
		a.phoneDragBox, a.phoneDragRadius, a.phoneDragStartK = ui.Rect{}, 0, 0
		a.phoneOpening = true
		return
	}
	// A tap opens the player staged: its inside shows in groups on the
	// morph's spring. A pull that crosses the fold opens it riding the
	// finger, which the drag machinery sees to.
	a.phoneStaged = a.phoneMiniAxis == 0 && a.phoneSheetAxis == 0
	a.nowPlaying = true
}

func (a *app) phoneMiniPlayer(c *ui.Context, tr *netease.Track) {
	p := a.pal
	open := func() {
		if a.phoneMiniAxis != 0 || a.phoneMiniAte {
			// The press was a drag the mini player read — a pull up or a
			// track swipe — not the tap this button would answer.
			a.phoneMiniAte = false
			return
		}
		a.openPhonePlayer()
	}
	bar := ui.Row(c.Key("mini-player")).Height(phoneMiniSize).Shrink(0).Padding(0, 8).
		AlignItems(ui.Center).Radius(phoneMiniRadius).
		Material(liquidGlass{}).
		Shadow(0, 6, 24, -6, glassShadowColor(p.dark))
	if !a.nowPlaying {
		if r := bar.LayoutBounds(); r.W > 0 && r.H > 0 {
			a.phonePlatter = r
		}
	}
	a.phoneMiniDrag(c, "mini-player", bar)
	bar.Children(func() {
		openButton := ui.ButtonBase(c.Key("open-player")).Grow(1).MinWidth(0).Height(phoneMiniSize).Gap(10).
			AlignItems(ui.Center).Justify(ui.Start).Label("打开正在播放").OnClick(open)
		a.phoneMiniDrag(c, "open-player", openButton)
		pillPose := ui.Pose{Scale: 1}
		if openButton.Pressed() {
			pillPose.Scale = 0.92
		} else if a.phoneClosing && !c.Preferences().ReduceMotion {
			// Liquid Glass Catch: as the closing Now Playing sheet enters its
			// final 30% of landing approach, the mini capsule swells to absorb
			// the landing momentum and springs home on npGlassPress (Bounce 0.45).
			k := float32(a.phoneMorph.k(c.Now()))
			if k < 0.30 {
				catch := 1 - clamp01(k/0.30)
				pillPose.Scale = 1 + 0.045*catch
			}
		}
		bar.AnimatePose(pillPose, ui.Animation{Spring: npGlassPress})
		pressPose := ui.Pose{Scale: 1}
		if openButton.Pressed() {
			pressPose.Scale = 0.96
		}
		openButton.AnimatePose(pressPose, ui.Animation{Spring: npGlassPress})
		slide, slideAnim := float32(0), ui.Snappy
		if a.phoneMiniAxis == phoneAxisX {
			slide = ui.Rubberband(a.phoneMiniDX, -120, 120, 300) * 0.45
			if a.phoneMiniHeld == "open-player" {
				slideAnim = ui.Animation{Duration: time.Nanosecond}
			}
		}
		openButton.AnimatePose(ui.Pose{X: slide}, slideAnim)
		openButton.Children(func() {
			a.miniRing(c, tr, open)
			titleCol := ui.Column(c).Grow(1).MinWidth(0).Justify(ui.Center).IgnoreInput(true)
			if !a.nowPlaying {
				if r := titleCol.LayoutBounds(); r.W > 0 && r.H > 0 {
					a.phoneMiniTitleRect = r
				}
			}
			titleCol.Children(func() {
				a.phoneMarquee(c, tr.Name)
			})
		})
		miniPlay := playButton(c.Key("mini-play"), a.pl.Playing(), 21, p.text).Size(44, 44).OnClick(a.pl.TogglePlay)
		if !a.nowPlaying {
			if r := miniPlay.LayoutBounds(); r.W > 0 && r.H > 0 {
				a.phoneMiniPlayRect = r
			}
		}
		iconButton(c.Key("mini-next"), iconNext, 20, p.text, "下一首").Size(44, 44).OnClick(a.pl.Next)
	})
}

// A drag's locked direction on the phone's touch surfaces: up on the
// mini player opens the player, down on the sheet pulls it back, across
// changes the track, as the iPhone's own does.
const (
	phoneAxisY = 1
	phoneAxisX = 2
)

func absf(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// phoneMiniDrag reads a drag on the mini player: straight up opens the
// player by hand — the sheet grows out of the capsule as far as the
// finger takes it and locks open past halfway or a fast enough fling —
// and across changes the track. A touch that ends before it moves far
// stays the button's own tap, which opens the player at once.
func (a *app) phoneMiniDrag(c *ui.Context, key string, e ui.Element) {
	dx, dy, held := e.Dragged()
	vx, vy, ended := e.DragEnded()
	canceled := e.PressCanceled()
	switch {
	case held && (a.phoneMiniHeld == key || (!a.nowPlaying && a.phoneMiniHeld == "")):
		if a.phoneMiniHeld != key {
			// A press on this part starts the totals over.
			a.phoneMiniHeld, a.phoneMiniAxis, a.phoneMiniDX, a.phoneMiniDY = key, 0, 0, 0
			a.phoneMiniAte = false
		}
		a.phoneMiniDX += dx
		a.phoneMiniDY += dy
		if a.phoneMiniAxis == 0 {
			if ax, ay := absf(a.phoneMiniDX), absf(a.phoneMiniDY); max(ax, ay) >= 8 {
				if ay > ax {
					a.phoneMiniAxis = phoneAxisY
				} else {
					a.phoneMiniAxis = phoneAxisX
				}
			}
		}
		if a.phoneMiniAxis == phoneAxisY {
			a.phoneOpenPull = max(0, -a.phoneMiniDY)
			if a.phoneOpenPull > 4 && !a.nowPlaying {
				a.openPhonePlayer()
			}
			if a.nowPlaying {
				a.phoneMorph = phoneMorph{to: float64(clamp01(a.phoneOpenPull / a.phoneMorphTravel(c)))}
			}
		}
	case a.phoneMiniHeld == key:
		if ended && !canceled {
			switch a.phoneMiniAxis {
			case phoneAxisY:
				travel := a.phoneMorphTravel(c)
				if a.nowPlaying && phonePullCommits(a.phoneOpenPull, -vy, travel) {
					a.phoneMorph.aim(1, c.Now(), -vy/travel)
					a.phonePullOpen = true
					mygo.Haptics.Light()
				} else if a.nowPlaying {
					a.phoneClosing = true
					a.phoneClosingRides = true
					a.phoneMorph.aim(0, c.Now(), -vy/travel)
				}
			case phoneAxisX:
				if total := a.phoneMiniDX; absf(total) >= 48 || absf(vx) >= 800 {
					if total < 0 {
						a.pl.Next()
					} else {
						a.pl.Prev()
					}
					mygo.Haptics.Selection()
				}
			}
		} else if a.phoneMiniAxis == phoneAxisY && a.nowPlaying && !a.phoneClosing {
			a.phoneClosing = true
			a.phoneClosingRides = true
			a.phoneMorph.aim(0, c.Now(), 0)
		}
		// The press's own click lands on a later build; a drag's is no tap.
		a.phoneMiniAte = a.phoneMiniAxis != 0
		a.phoneMiniHeld, a.phoneMiniAxis, a.phoneMiniDX, a.phoneMiniDY = "", 0, 0, 0
		a.phoneOpenPull = 0
	}
}

// miniRing is the mini player's cover thumbnail: a plain rounded square
// like Apple Music's, so the flight to the big cover keeps one shape. A
// tap opens the player, as pressing the title beside it does.
func (a *app) miniRing(c *ui.Context, tr *netease.Track, open func()) {
	const size = 40
	art := ui.ButtonBase(c.Key("mini-ring")).Size(size, size).Radius(7).FocusRing(false).
		Label("迷你播放进度").Cursor(ui.CursorPointer).OnClick(open)
	a.phoneMiniDrag(c, "mini-ring", art)
	phonePressScale(c, art, 0.94)
	art.Children(func() {
		cover := a.coverTile(c, a.phoneThumbBitmap(tr), size, 7).IgnoreInput(true)
		if !a.nowPlaying {
			if r := cover.LayoutBounds(); r.W > 0 && r.H > 0 {
				a.phoneMiniArt = r
			}
		}
	})
}

// marqueeFrame is the repaint interval while the title is on the move.
const marqueeFrame = 1000 * time.Millisecond / 60

// phoneMarqueeOffset is how far the mini title is scrolled at now, the
// way Apple's MarqueeView does it: it holds for a beat, runs sideways at
// a steady rate, holds at the far end, and comes back. It returns the
// offset and how long until the next frame is needed, so a held title
// asks for no frames at all. (MusicApplication's marqueeDelay ≈ 3 s and
// marqueeScrollRate ≈ 30 pt/s, from the MarqueeView const pool.)
func phoneMarqueeOffset(now, start time.Time, overflow float32) (off float32, wait time.Duration) {
	const (
		delay = 3000 * time.Millisecond
		rate  = 30.0
		dwell = 900 * time.Millisecond
	)
	if overflow <= 0 {
		return 0, delay
	}
	travel := time.Duration(float64(overflow) / rate * float64(time.Second))
	cycle := 2*travel + 2*dwell
	t := now.Sub(start)
	if t < delay {
		return 0, delay - t
	}
	ph := (t - delay) % cycle
	leg := func(d time.Duration) float32 { return float32(float64(d) / float64(travel) * float64(overflow)) }
	switch {
	case ph < travel:
		return leg(ph), marqueeFrame
	case ph < travel+dwell:
		return overflow, travel + dwell - ph
	case ph < 2*travel+dwell:
		return overflow - leg(ph-travel-dwell), marqueeFrame
	default:
		return 0, cycle - ph
	}
}

// phoneMarquee is the mini player's song title. When the name is
// wider than the room the column gives it, the line scrolls sideways the
// way Apple's does instead of truncating; a name that fits draws once
// and asks for no frames.
func (a *app) phoneMarquee(c *ui.Context, title string) {
	const size, weight = 15, 600
	// Shaped once per title: this runs on every build of the mini player,
	// and the morph asks for dozens of builds a second.
	layout := a.phoneMarqueeLayout
	if layout == nil || a.phoneMarqueeTitle != title {
		layout = ui.ShapeText(title, ui.Font{Size: size, Weight: weight}, 0)
		a.phoneMarqueeLayout = layout
		a.phoneMarqueeTitle, a.phoneMarqueeAt = title, c.Now()
	}
	tw, th := layout.Size()
	start := a.phoneMarqueeAt
	ui.Box(c.Key("mini-title")).Height(th).MinWidth(0).Label(title).Draw(func(p *ui.Painter, r ui.Rect) {
		if tw <= r.W+0.5 || a.nowPlaying || a.phonePlayerMoving {
			p.TextLayout(layout, r.X, r.Y, p.Theme().Text)
			return
		}
		off, wait := phoneMarqueeOffset(p.Now(), start, tw-r.W)
		p.Clip(r, 0, func() {
			p.TextLayout(layout, r.X-off, r.Y, p.Theme().Text)
			// _applyMarqueeFade: feather overflowing leading/trailing edges.
			bg := p.Theme().Surface
			if bg.A == 0 {
				bg = p.Theme().Background
			}
			const fadeW = float32(10)
			if off > 0.5 {
				p.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: min(fadeW, r.W*0.25), H: r.H}, ui.LinearGradient{
					Angle: 90,
					Stops: []ui.GradientStop{{Color: bg.Alpha(0.75), At: 0}, {Color: bg.Alpha(0), At: 1}},
				}, 0)
			}
			if tw-r.W-off > 0.5 {
				fw := min(fadeW, r.W*0.25)
				p.FillGradient(ui.Rect{X: r.X + r.W - fw, Y: r.Y, W: fw, H: r.H}, ui.LinearGradient{
					Angle: 90,
					Stops: []ui.GradientStop{{Color: bg.Alpha(0), At: 0}, {Color: bg.Alpha(0.75), At: 1}},
				}, 0)
			}
		})
		p.After(wait)
	})
}

func (a *app) phonePlaybackStatus(tr *netease.Track) string {
	heard := a.pickupHint(tr)
	if err := a.pl.Err(); err != "" {
		return err
	}
	if heard != "" {
		return heard
	}
	if a.pl.Loading() {
		return "正在缓冲…"
	}
	return ""
}

type phonePlayerSheet int

const (
	phoneSheetClosed phonePlayerSheet = iota
	phoneSheetQueue
	phoneSheetComments
	phoneSheetOptions
	phoneSheetDisplay
)

// phoneSheetDrag is a bottom sheet's pull: it starts under the fold and
// springs up, and a drag or a dismiss sends it back down before it goes.
type phoneSheetDrag struct {
	pull    ui.Point
	built   bool // shown under the fold for a frame already
	closing bool
}

func (a *app) openPhoneComments(tr *netease.Track) {
	if tr == nil || tr.LocalPath != "" {
		return
	}
	cs := a.commentsFor(tr)
	cs.name = tr.Name
	a.phoneSheet = phoneSheetComments
}

// openTrackComments shows tr's comments: a sheet on the phone, or Now
// Playing's comments pane on the desktop. A desktop song other than the one
// playing keeps its comments pinned until the song or pane changes.
func (a *app) openTrackComments(tr *netease.Track) {
	if tr == nil || tr.LocalPath != "" {
		return
	}
	if a.phone {
		a.openPhoneComments(tr)
		if !a.nowPlaying {
			a.openPhonePlayer()
		}
		return
	}
	cur := a.pl.Current()
	if cur == nil {
		a.toast = "先播放一首歌再查看评论"
		return
	}
	cs := a.commentsFor(tr)
	cs.name = tr.Name
	if !cs.matchesTrack(cur) {
		a.commentsPinned, a.commentsPinnedOn, a.commentsPinnedOK = *tr, *cur, true
	} else {
		a.commentsPinnedOK = false
	}
	a.openNowPlaying(paneComments)
}

func sameTrack(a, b netease.Track) bool {
	return a.ID == b.ID && a.ProgramID == b.ProgramID && a.LocalPath == b.LocalPath
}

func (a *app) phonePlaybackSheet(c *ui.Context, tr *netease.Track) {
	sheet := a.phoneSheet
	var title string
	heightLimit := float32(0)
	switch sheet {
	case phoneSheetQueue:
		title = "待播清单"
	case phoneSheetComments:
		title = "评论"
	case phoneSheetOptions:
		title = "更多操作"
	case phoneSheetDisplay:
		title = "播放显示"
		switch {
		case tr.ProgramID != 0:
			heightLimit = 232
		case a.settings.LyricsStage:
			heightLimit = 540
		default:
			heightLimit = 396
		}
	default:
		return
	}
	if sheet == phoneSheetOptions || sheet == phoneSheetDisplay {
		a.phoneAnchoredPanel(c.Key(sheet), "player-options", title, heightLimit, true, func() { a.phoneSheet = phoneSheetClosed }, func() {
			if sheet == phoneSheetDisplay {
				iconButton(c.Key("back"), iconBack, 18, white.Alpha(0.85), "返回更多操作").Size(38, 38).
					OnClick(func() { a.phoneSheet = phoneSheetOptions })
			}
		}, func() {
			if sheet == phoneSheetOptions {
				a.phonePlayerOptions(c, tr)
			} else {
				a.phoneDisplayOptions(c, tr.ProgramID == 0)
			}
		})
		return
	}
	a.phoneBottomSheet(c.Key(sheet), title, heightLimit, true, func() { a.phoneSheet = phoneSheetClosed }, nil, nil, func() {
		switch sheet {
		case phoneSheetQueue:
			// The queue's tools take a row of their own under the header:
			// up there beside the title they would cover it.
			ui.Row(c.Key("queue-tools")).Gap(8).Shrink(0).Padding(0, 0, 4, 0).Children(func() {
				ui.Spacer(c)
				pillButton(c.Key("queue-current"), nil, "当前", white.Alpha(0.08), white.Alpha(0.85)).
					Height(44).PaddingX(10).Label("定位当前歌曲").OnClick(func() { a.queueAt = -1 })
				label := "封面网格"
				if a.phoneQueueGrid {
					label = "列表"
				}
				pillButton(c.Key("queue-layout"), nil, label, white.Alpha(0.08), white.Alpha(0.85)).
					Height(44).PaddingX(12).Label(label).
					OnClick(func() {
						a.phoneQueueGrid = !a.phoneQueueGrid
						a.queueAt = -1
					})
			})
			a.phoneQueuePlaybackModes(c.Key("queue-modes"))
			if a.phoneQueueGrid {
				a.phoneCoverQueue(c)
			} else {
				a.queuePane(c)
			}
		case phoneSheetComments:
			ui.Text(c.Key("comment-track"), a.comments.name).FontSize(14).FontWeight(650).
				TextColor(white.Alpha(0.75)).SingleLine().Padding(8, 12).Shrink(0)
			a.commentsPane(c)
			if a.comments != nil && a.comments.thread != "" {
				a.commentEditor(c.Key("np-comment-editor"), a.comments, "歌曲评论", "写下你的评论…", "发表评论", func() {
					a.publishComment(a.comments)
				})
			}
		}
	})
}

func (a *app) phoneQueuePlaybackModes(c *ui.Context) {
	pl := a.pl
	repeatIcon, repeatLabel := iconRepeat, "关闭"
	switch pl.Repeat() {
	case player.RepeatAll:
		repeatLabel = "列表循环"
	case player.RepeatOne:
		repeatIcon, repeatLabel = iconRepeat1, "单曲循环"
	}
	ui.Row(c).Gap(8).Shrink(0).Padding(2, 2, 4, 2).Children(func() {
		phoneQueueMode(c.Key("shuffle"), iconShuffle, "随机播放", pl.Shuffle(), pl.ToggleShuffle).
			Role(ui.RoleToggleButton).Checked(pl.Shuffle())
		phoneQueueMode(c.Key("repeat"), repeatIcon, "循环", pl.Repeat() != player.RepeatOff, pl.CycleRepeat).
			Value(repeatLabel)
	})
}

func phoneQueueMode(c *ui.Context, icon *ui.SVG, label string, selected bool, run func()) ui.Element {
	bg, fg := white.Alpha(0.07), white.Alpha(0.76)
	if selected {
		bg, fg = white.Alpha(0.19), white
	}
	return pillButton(c, icon, label, bg, fg).Height(44).PaddingX(8).
		Grow(1).Basis(0).Justify(ui.Center).Label(label).OnClick(run)
}

func (a *app) phonePlayerOptions(c *ui.Context, tr *netease.Track) {
	a.phoneTrackOptions(c, tr, 0, white, func() { a.phoneSheet = phoneSheetClosed }, func() {
		if tr.ProgramID != 0 {
			a.phoneOptionRow(c.Key("program"), "节目简介", iconPodcast, iconForward, white,
				func() {
					a.phoneSheet = phoneSheetClosed
					a.openPhoneProgramFrom(tr, a.phoneMenuAnchor, 14)
				})
		}
		a.phoneOptionRow(c.Key("display"), "播放显示", iconSettings, iconForward, white,
			func() { a.phoneSheet = phoneSheetDisplay })
		phoneOptionDivider(c.Key("track-actions"), white)
	})
}

func (a *app) phoneTrackSheet(c *ui.Context) {
	target := a.phoneTrackTarget
	if target == nil {
		return
	}
	tr := &target.track
	dismiss := func() { a.phoneTrackTarget = nil }
	fg := a.pal.text
	if a.nowPlaying {
		fg = white
	}
	a.phoneAnchoredPanel(c, "track-actions", trackActionsTitle(tr), 420, a.nowPlaying, dismiss, nil, func() {
		a.phoneTrackOptions(c, tr, target.from, fg, dismiss, func() {
			if tr.ProgramID != 0 {
				a.phoneOptionRow(c.Key("program"), "节目简介", iconPodcast, iconForward, fg, func() {
					dismiss()
					a.openPhoneProgramFrom(tr, a.phoneMenuAnchor, 14)
				})
			}
		})
	})
}

func (a *app) phoneTrackOptions(c *ui.Context, tr *netease.Track, pid int64, fg ui.Color, dismiss, leading func()) {
	ui.Row(c.Key("track")).MinHeight(62).Shrink(0).Padding(7, 10, 9, 10).Gap(12).
		AlignItems(ui.Center).Children(func() {
		a.cover(c, tr.Album.PicURL, 120, 46, 7)
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, tr.Name).FontSize(16).FontWeight(700).SingleLine()
			ui.Text(c, tr.ArtistNames()).FontSize(13).TextColor(fg.Alpha(0.65)).SingleLine()
		})
	})
	ui.Scroll(c.Key("actions")).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).Children(func() {
			if leading != nil {
				leading()
			}
			if tr.ProgramID == 0 && a.profile != nil {
				a.phoneOptionRow(c.Key("playlist"), "添加到歌单…", iconPlus, iconForward, fg, func() {
					dismiss()
					a.phoneAddTo = &trackSelection{track: *tr, from: pid}
				})
			}
			index := 0
			a.songActions(tr, func(label string, disabled bool, run func()) {
				a.phoneOptionRow(c.Key(index), label, nil, nil, fg, func() {
					dismiss()
					run()
				}).Disabled(disabled)
				index++
			}, func() {
				phoneOptionDivider(c.Key(index), fg)
				index++
			})
			if tr.ProgramID == 0 && a.profile != nil && a.editable(pid) != nil {
				phoneOptionDivider(c.Key("remove-divider"), fg)
				a.phoneOptionRow(c.Key("remove"), "从歌单中移除", iconTrash, nil, fg, func() {
					dismiss()
					a.removeFrom(pid, tr)
				})
			}
		})
	})
}

func (a *app) phoneDisplayOptions(c *ui.Context, song bool) {
	ui.Scroll(c.Key("display-options")).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).Children(func() {
			if song {
				mode := a.lyricsPaneChosen()
				for _, choice := range []struct {
					pane  int
					label string
				}{{paneLyrics, "滚动歌词"}, {paneStage, "律动"}} {
					a.phoneDisplayChoice(c.Key(choice.pane), choice.label, mode == choice.pane, func() {
						a.phoneDetails = true
						a.choosePane(choice.pane)
						a.phoneSheet = phoneSheetClosed
					}).Role(ui.RoleRadio)
				}
				phoneOptionDivider(c.Key("lyric-options"), white)
				if mode == paneStage {
					for _, s := range stageStyles {
						a.phoneDisplayChoice(c.Key(s.id), s.label, a.settings.StageStyle == s.id, func() {
							if a.settings.StageStyle != s.id {
								a.settings.StageStyle = s.id
								a.settings.save()
							}
						}).Role(ui.RoleRadio)
					}
					a.phoneDisplayChoice(c.Key("sparks"), "火花", a.settings.StageSparks, func() {
						a.settings.StageSparks = !a.settings.StageSparks
						a.settings.save()
					})
				} else {
					a.phoneDisplayChoice(c.Key("blur"), "歌词模糊", a.settings.LyricsBlur, func() {
						a.settings.LyricsBlur = !a.settings.LyricsBlur
						a.settings.save()
					})
				}
				phoneOptionDivider(c.Key("cover-options"), white)
			}
			a.phoneDisplayChoice(c.Key("transition"), "封面过渡", a.settings.CoverTransition, func() {
				a.settings.CoverTransition = !a.settings.CoverTransition
				a.settings.save()
			})
			phoneOptionDivider(c.Key("fx-options"), white)
			a.phoneDisplayChoice(c.Key("smoke"), "进度条烟雾", a.settings.Smoke, func() {
				a.settings.Smoke = !a.settings.Smoke
				a.settings.save()
			})
			a.phoneDisplayChoice(c.Key("backdrop-motion"), "动态背景", a.settings.phoneBackdropMotion(), func() {
				enable := !a.settings.phoneBackdropMotion()
				a.settings.PhoneBackdropMotion = &enable
				a.settings.save()
			})
		})
	})
}

func (a *app) phoneDisplayChoice(c *ui.Context, label string, selected bool, run func()) ui.Element {
	var check *ui.SVG
	if selected {
		check = iconCheck
	}
	return a.phoneOptionRow(c, label, nil, check, white, func() {
		run()
		mygo.Haptics.Selection()
	}).Role(ui.RoleCheckBox).Checked(selected)
}

func (a *app) phoneOptionRow(c *ui.Context, label string, icon, trailing *ui.SVG, fg ui.Color, run func()) ui.Element {
	row := ui.ButtonBase(c).MinHeight(46).Padding(0, 11).Gap(12).Radius(14).AlignItems(ui.Center).
		Label(label).OnClick(run)
	a.decoratePhonePanelRow(c, row, fg)
	row.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(19, 19).TextColor(fg.Alpha(0.8))
		}
		ui.Text(c, label).Grow(1).MinWidth(0).FontSize(15).SingleLine()
		if trailing != nil {
			ui.Icon(c, trailing).Size(15, 15).TextColor(fg.Alpha(0.68))
		}
	})
	return row
}

func phoneOptionDivider(c *ui.Context, fg ui.Color) {
	ui.Box(c).Height(1).Margin(4, 11).Background(fg.Alpha(0.1))
}

const phonePanelMaxWidth, phonePanelSidePad = 560, 14

func (a *app) phoneBottomSheet(c *ui.Context, title string, heightLimit float32, playbackColors bool, dismiss, leading, header, body func()) {
	a.phoneBottomSheetKeyed(c, title, title, heightLimit, playbackColors, dismiss, leading, header, body)
}

// phoneBottomSheetKeyed is phoneBottomSheet with a drag identity apart from
// its visible title, so two sheets both called 评论 do not share a pull.
func (a *app) phoneBottomSheetKeyed(c *ui.Context, dragKey, title string, heightLimit float32, playbackColors bool, dismiss, leading, header, body func()) {
	width, height := c.Size()
	top, right, bottom, left := phoneSafeArea(c)
	room := max(0, width-left-right)
	panelWidth := min(room, phonePanelMaxWidth)
	// The bottom inset also includes the keyboard. Keep the sheet content
	// in the visible area and let the panel paint down behind the inset.
	contentHeight := min(height*0.78, max(0, height-top-bottom))
	if heightLimit > 0 {
		contentHeight = min(contentHeight, heightLimit)
	}
	// Cramped sheets (short landscape windows, a keyboard up) shrink
	// their header as before.
	headerHeight := float32(52)
	if contentHeight < 220 {
		headerHeight = 46
	}
	p := a.pal
	fg := p.text
	if playbackColors {
		fg = white
	}
	if a.phoneSheetDrags == nil {
		a.phoneSheetDrags = make(map[string]*phoneSheetDrag)
	}
	callerDismiss := dismiss
	dismiss = func() {
		delete(a.phoneSheetDrags, dragKey)
		callerDismiss()
	}
	drag := a.phoneSheetDrags[dragKey]
	if drag == nil {
		drag = &phoneSheetDrag{}
		a.phoneSheetDrags[dragKey] = drag
	}
	open := true
	requestClose := func() { drag.closing = true }
	ui.DialogBase(c, &open, func(backdrop, panel ui.Element) {
		total := contentHeight + bottom
		if !drag.built {
			// The rise is a pose: the sheet paints under the fold and
			// springs up, while what it holds stays tappable.
			drag.built = true
			panel.Jump("rise", 0)
		}
		rise := panel.AnimateTo("rise", 1, ui.Animation{Spring: npSpring})
		panel.AnimatePose(ui.Pose{Y: (1 - rise) * total}, ui.Animation{Duration: time.Nanosecond})
		if drag.closing {
			drag.pull.Y = total
			panel.IgnoreInput(true)
		}
		panel.Draggable(&drag.pull, ui.DraggableOptions{
			Axis:   ui.Vertical,
			Bounds: &ui.Rect{H: total},
			Rigid:  true,
			Snap: func(release ui.Point) ui.Point {
				if release.Y > 100 {
					drag.closing = true
					return ui.Point{Y: total}
				}
				return ui.Point{}
			},
			Animation: ui.Animation{Spring: npDragSpring},
		})
		shown := panel.DragOffset().Y + (1-rise)*total
		if drag.closing && shown >= total-2 {
			dismiss()
			return
		}
		backdrop.Background(ui.RGBA(0, 0, 0, 0.42*max(0, 1-shown/total)))
		panel.Absolute().Bottom(0).Left(left+(room-panelWidth)/2).Width(panelWidth).
			Height(contentHeight+bottom).Padding(0, 0, bottom, 0).
			Radius(28, 28, 0, 0).Clip().
			TextColor(fg).Label(title)
		if a.chromeActive {
			sheetBg := ui.RGBA(248, 249, 252, 0.96)
			rim := ui.RGBA(0, 0, 0, 0.08)
			if p.dark || playbackColors {
				sheetBg = ui.RGBA(26, 28, 34, 0.94)
				rim = ui.RGBA(255, 255, 255, 0.14)
			}
			panel.Background(sheetBg).Border(0.5, rim)
		} else {
			panel.Material(liquidGlass{Kind: glassSheet, OnDark: playbackColors})
		}
		ui.Box(c).Height(11).Shrink(0).Center().Children(func() {
			ui.Box(c).Size(36, 5).Radius(2.5).Background(fg.Alpha(0.25)).Margin(6, 0, 0, 0)
		})
		ui.Box(c).Height(headerHeight).Shrink(0).Children(func() {
			ui.Box(c).Absolute().Top(0).Bottom(0).Left(56).Right(56).Center().PassThrough().Children(func() {
				ui.Text(c, title).FontSize(17).FontWeight(600).SingleLine()
			})
			ui.Row(c).Fill().PaddingX(8).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Box(c).MinWidth(44).AlignItems(ui.Start).Children(func() {
					if leading != nil {
						leading()
					}
				})
				ui.Spacer(c)
				if header != nil {
					header()
				}
				ui.ButtonBase(c.Key("dismiss")).Size(44, 44).Center().Label("关闭" + title).OnClick(requestClose).Children(func() {
					ui.Box(c).Size(30, 30).Radius(15).Center().Background(fg.Alpha(0.1)).Children(func() {
						ui.Icon(c, iconX).Size(13, 13).TextColor(fg.Alpha(0.85))
					})
				})
			})
		})
		ui.Column(c).Grow(1).MinHeight(0).Padding(6, phonePanelSidePad, 4, phonePanelSidePad).Children(body)
	})
	if !open {
		// A backdrop tap slides the sheet down rather than taking it away.
		requestClose()
	}
}

// Overlays extend past the root's safe area. The older desktop MyGo
// module has no phone window or insets.
func phoneSafeArea(c *ui.Context) (top, right, bottom, left float32) {
	if safe, ok := any(c).(interface {
		SafeArea() (float32, float32, float32, float32)
	}); ok {
		return safe.SafeArea()
	}
	return 0, 0, 0, 0
}

func (a *app) phonePlaylistPicker(c *ui.Context) {
	pick := a.phoneAddTo
	if pick == nil {
		return
	}
	dismiss := func() { a.phoneAddTo = nil }
	if a.chromeActive && a.chrome != nil {
		trCopy := pick.track
		dests := a.playlistDestinations(pick.from)
		anchor := a.phoneMenuAnchor
		dismiss()
		if a.chromeMenuActions == nil {
			a.chromeMenuActions = make(map[string]func())
		}
		items := make([]phonechrome.MenuItem, 0, len(dests)+1)
		a.chromeMenuActions["pick:new"] = func() { a.newPlaylist(&trCopy) }
		items = append(items, phonechrome.MenuItem{
			ID:     "pick:new",
			Title:  "新建歌单",
			Symbol: "plus.circle",
		})
		for _, pl := range dests {
			plID := pl.ID
			id := fmt.Sprintf("pick:%d", plID)
			a.chromeMenuActions[id] = func() { a.addTo(plID, &trCopy) }
			items = append(items, phonechrome.MenuItem{
				ID:     id,
				Title:  pl.Name,
				Symbol: "music.note.list",
			})
		}
		a.chrome.PresentMenu(toChromeRect(anchor), phonechrome.MenuSpec{
			Title: "添加到歌单",
			Items: items,
		}, a.pal.dark || a.nowPlaying)
		return
	}
	fg := a.pal.text
	if a.nowPlaying {
		fg = white
	}
	a.phoneAnchoredPanel(c, "playlist-picker", "添加到歌单", 400, a.nowPlaying, dismiss, nil, func() {
		ui.Scroll(c.Key("destinations")).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).Gap(3).Children(func() {
				newBtn := ui.ButtonBase(c.Key("new")).Height(46).PaddingX(10).Gap(10).AlignItems(ui.Center).Justify(ui.Start).
					Label("新建歌单").OnClick(func() {
					dismiss()
					a.newPlaylist(&pick.track)
				})
				a.decoratePhonePanelRow(c, newBtn, fg)
				newBtn.Children(func() {
					ui.Box(c).Size(32, 32).Center().Children(func() { ui.Icon(c, iconPlus).Size(20, 20) })
					ui.Text(c, "新建歌单").FontSize(15)
				})
				for _, pl := range a.playlistDestinations(pick.from) {
					row := ui.ButtonBase(c.Key(pl.ID)).Height(46).PaddingX(10).Gap(10).AlignItems(ui.Center).
						Label("添加到 " + pl.Name).OnClick(func() {
						dismiss()
						a.addTo(pl.ID, &pick.track)
					})
					a.decoratePhonePanelRow(c, row, fg)
					row.Children(func() {
						a.cover(c, pl.Cover(), 80, 32, 5)
						ui.Text(c, pl.Name).Grow(1).MinWidth(0).FontSize(15).SingleLine()
					})
				}
			})
		})
	})
}

func (a *app) phoneCoverQueue(c *ui.Context) {
	const gap, minTile = 10, 88
	_, right, _, left := phoneSafeArea(c)
	width, _ := c.Size()
	room := min(width-left-right, phonePanelMaxWidth) - 2*phonePanelSidePad
	columns := max(1, int((room+gap)/(minTile+gap)))
	tracks := a.pl.Queue()
	order, at := a.pl.PlayOrder()
	if at >= 0 {
		a.followQueueRow(&a.phoneWall, at/columns)
	}
	ui.List(c.Key("cover-queue"), &a.phoneWall, (len(order)+columns-1)/columns, func(row int) {
		ui.Grid(c).Columns(columns).Gap(gap).Children(func() {
			for n := row * columns; n < min(len(order), (row+1)*columns); n++ {
				index := order[n]
				tr := &tracks[index]
				playing := n == at
				button := ui.ButtonBase(c.Key(index)).Column().AlignItems(ui.Stretch).Gap(5).Label("选歌：" + tr.Name).
					Role(ui.RoleRadio).Checked(playing).OnClick(func() {
					if !playing {
						a.pl.Jump(index)
					}
				})
				button.Children(func() {
					cover := ui.Box(c.Key("q-cov")).AspectRatio(1).Radius(8)
					a.phoneQueueCover(cover, index)
					if playing {
						cover.Border(2, a.pal.accent)
					}
					if tr.Album.PicURL == "" {
						cover.Center().Background(white.Alpha(0.06)).Children(func() {
							ui.Icon(c, iconNote).Size(26, 26).TextColor(white.Alpha(0.3))
						})
					} else {
						cover.Children(func() { a.coverFill(c, tr.Album.PicURL, 240, 8) })
					}
					ui.Text(c, tr.Name).FontSize(12).TextColor(white.Alpha(0.84)).SingleLine()
				})
			}
		})
	}).Grow(1).MinHeight(0).Gap(gap)
}
