package app

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// Element identity belongs to one entry in a tab's history. Subsections
// that replace their route in place — message categories and search kinds —
// share it, so changing one does not send the whole page out and back in.
type phonePageKey struct {
	route
	tab   pageKind
	depth int
}

// Scroll identity is the entry's full route: subsections keep their own
// places even while they share the page's element identity.
type phoneScrollKey struct {
	route
	tab   pageKind
	depth int
}

type phonePageScroll struct {
	list   ui.ListState
	scroll ui.ScrollState
}

func phoneVisualRoute(r route) route {
	if r.page == pageMessages && r.id == 0 {
		r.section = messagePrivate
	}
	if r.page == pageSearch {
		r.kind = 0
	}
	return r
}

func phonePageKeys(r route, tab pageKind, depth int) (phonePageKey, phoneScrollKey) {
	return phonePageKey{route: phoneVisualRoute(r), tab: tab, depth: depth},
		phoneScrollKey{route: r, tab: tab, depth: depth}
}

func (a *app) phonePageKey() phonePageKey {
	key, _ := phonePageKeys(a.route, a.phoneTab, len(a.history))
	return key
}

func (a *app) phoneScrollKey() phoneScrollKey {
	_, key := phonePageKeys(a.route, a.phoneTab, len(a.history))
	return key
}

func (a *app) phoneScroll(key phoneScrollKey) *phonePageScroll {
	if a.phoneScrolls == nil {
		a.phoneScrolls = make(map[phoneScrollKey]*phonePageScroll)
	}
	st := a.phoneScrolls[key]
	if st == nil {
		st = &phonePageScroll{}
		a.phoneScrolls[key] = st
	}
	return st
}

// A new push replaces the tab's forward history, including its scroll positions.
func (a *app) dropPhoneScrolls(depth int) {
	for key := range a.phoneScrolls {
		if key.tab == a.phoneTab && key.depth >= depth {
			delete(a.phoneScrolls, key)
		}
	}
}

func (a *app) ps() *ui.ScrollState {
	if a.phonePreviewScroll != nil {
		return &a.phonePreviewScroll.scroll
	}
	if a.phone {
		return &a.phoneScroll(a.phoneScrollKey()).scroll
	}
	return &a.pageScroll
}

func (a *app) ls() *ui.ListState {
	if a.phonePreviewScroll != nil {
		return &a.phonePreviewScroll.list
	}
	if a.phone {
		return &a.phoneScroll(a.phoneScrollKey()).list
	}
	return &a.trackList
}

var pageSwipe = ui.Animation{Spring: ui.SpringOptions{Duration: 400 * time.Millisecond}}

// Keep the transition registered when a page is still or follows the
// finger. Omitting it would let MyGo create a leaving copy of a live page.
var phonePageStill = ui.ElementTransition{Duration: time.Nanosecond}

// phonePageSettle carries a let-go page out or back.
var phonePageSettle = ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.EaseOut}

const (
	phoneBackReach   = 24
	phoneBackMinPull = 28
	phoneBackCommit  = 0.30
)

// phoneCanSwipeBack reports whether the current page accepts a mid-page
// horizontal back-swipe: pushed pages do, except while a playlist sort
// session owns row drags. Horizontal shelves and sliders inside the page
// still keep their own touches through MyGo's hit-chain arbitration, while
// phoneSwipeRail guarantees the left 24pt bezel lane.
func (a *app) phoneCanSwipeBack(covered bool, bottom, w float32) bool {
	if covered || bottom > 120 || w <= 0 || len(a.history) == 0 {
		return false
	}
	if a.route.page == pagePlaylist && a.sortingFor(a.route.id) {
		return false
	}
	if a.route.page == pageSettings {
		return false
	}
	return true
}

// phoneBackGesture makes the whole page follow a finger going right, as
// an interactive pop optimized for one-handed use: let go past 30% of the
// width, or flicked past 32% projected, it slides out and reveals the page
// under it, firing a subtle selection haptic at the commit threshold.
func (a *app) phoneBackGesture(page ui.Element, width float32) (float32, bool) {
	_, _, released := page.DragEnded()
	page.Draggable(&a.phoneEdge, ui.DraggableOptions{
		Axis:   ui.Horizontal,
		Bounds: &ui.Rect{W: width},
		Rigid:  true,
		Snap: func(projected ui.Point) ui.Point {
			if released && a.phoneEdge.X >= phoneBackMinPull && (a.phoneEdge.X >= width*phoneBackCommit || projected.X >= width*0.32) {
				return ui.Point{X: width}
			}
			return ui.Point{}
		},
		Animation: phonePageSettle,
	})
	shown := clampL(page.DragOffset().X, 0, width)
	if page.Dragging() {
		if !a.phoneBackArmed && shown >= width*phoneBackCommit {
			a.phoneBackArmed = true
			mygo.Haptics.Selection()
		} else if a.phoneBackArmed && shown < width*(phoneBackCommit-0.04) {
			a.phoneBackArmed = false
		}
	} else {
		a.phoneBackArmed = false
	}
	// Draggable writes the destination to phoneEdge on release. Wait
	// for the painted page to reach it before consuming the history entry.
	done := !page.Dragging() && a.phoneEdge.X == width && shown >= width-0.5
	return shown / width, done
}

// phoneSwipeRail lies along the page's left edge, over anything that
// scrolls across, so a swipe from the left 24pt bezel always takes the page.
func (a *app) phoneSwipeRail(c *ui.Context, top, bottom float32) {
	rail := ui.Box(c.Key("swipe-rail")).Absolute().Top(top + 44).Left(0).Bottom(bottom).
		Width(phoneBackReach).ZIndex(5).KeepFocus().AccessHidden(true)
	// The rail lies over the page's scroller. Give a vertical pan back
	// to that scroller while the page is at rest.
	scroll := a.ps()
	rail.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputScroll || abs32(ev.DY) <= abs32(ev.DX) || a.phoneEdge.X != 0 || scroll.MaxY <= 0 {
			return false
		}
		scroll.Y = clampL(scroll.Y+ev.DY, 0, scroll.MaxY)
		return true
	})
}

func (a *app) phonePages(c *ui.Context, tr *netease.Track, covered bool) {
	top, _, bottom, _ := phoneSafeArea(c)
	w, h := c.Size()
	// Expand into the safe-area bands, which the page and dock pad separately.
	pages := ui.Column(c.Key("phone-pages")).Fill().Margin(-top, 0, -bottom, 0).MinHeight(h).
		TransformOrigin(0.5, 0.5).IgnoreInput(covered)
	underPose := ui.Pose{Scale: 1}
	underAnim := ui.Animation{Spring: phoneMorphSpring}
	if covered {
		pages.AccessHidden(true)
		if !c.Preferences().ReduceMotion {
			switch {
			case a.phoneMiniAxis == phoneAxisY || a.phoneSheetAxis == phoneAxisY:
				k := clamp01(float32(a.phoneMorph.k(c.Now())))
				if a.phoneSheetAxis == phoneAxisY {
					k = 1 - clamp01(a.phonePull.Y/240)
				}
				underPose.Scale = lerp(1, 0.94, k)
				underAnim = ui.Animation{Duration: time.Nanosecond}
			case !a.phoneClosing:
				underPose.Scale = 0.94
			}
		}
		// Paint the dimming scrim on the uncached outer wrapper so the cached
		// inner page layer stays intact across every animation frame instead of
		// re-rasterizing a full-screen canvas on each dim tick.
		pages.DrawOver(func(p *ui.Painter, r ui.Rect) {
			now := p.Now()
			k := clamp01(float32(a.phoneMorph.k(now)))
			if a.phoneSheetAxis == phoneAxisY {
				k = 1 - clamp01(a.phonePull.Y/240)
			}
			if !a.phoneMorph.settled(now) {
				p.AnimationFrame()
			}
			sc := float32(1)
			if !p.Preferences().ReduceMotion {
				sc = lerp(1, 0.94, k)
			}
			dim := 0.30 * k
			a.phoneUnderScale = sc
			a.phoneUnderDim = dim
			if dim > 0.002 {
				p.Fill(r, ui.RGBA(0, 0, 0, dim), lerp(0, 16, k))
			}
		})
	} else {
		a.phoneUnderScale, a.phoneUnderDim = 1, 0
	}
	pages.AnimatePose(underPose, underAnim)
	pages.Children(func() {
		layer := ui.Column(c.Key("phone-pages-layer")).Fill()
		if covered {
			// Keep the tab, its artwork and both glass bars in one composited layer during the pull.
			layer.Cache().AccessHidden(true)
		}
		layer.Children(func() {
			deck := ui.Column(c.Key("phone-deck")).Fill().Clip().PassThrough()
			reduced := c.Preferences().ReduceMotion
			var progress float32
			key, scrollKey := phonePageKeys(a.route, a.phoneTab, len(a.history))
			navMotion := 0
			if a.phoneNavFor == key {
				navMotion = a.phoneNavMotion
			}
			canSwipeBack := a.phoneCanSwipeBack(covered, bottom, w)
			if !canSwipeBack {
				a.phoneEdge = ui.Point{}
				a.phoneBackArmed = false
			}
			if !reduced {
				switch navMotion {
				case 1:
					deck.ChildExit(ui.Motion{XPercent: -25, Opacity: 0.82})
				case -1:
					deck.ChildExit(ui.Motion{XPercent: 100})
				}
			}
			var popped bool
			deck.Children(func() {
				motion := func(page ui.Element) {
					if canSwipeBack {
						progress, popped = a.phoneBackGesture(page, w)
					}
					switch {
					case covered:
						page.Transition(phonePageStill)
					case progress > 0:
						page.Transition(phonePageStill)
						page.Shadow(-10, 0, 26, 0, ui.RGBA(0, 0, 0, 0.22*(1-progress)))
					case !reduced:
						switch navMotion {
						case 1:
							page.ZIndex(1).Transition(ui.ElementTransition{Animation: &phoneNavPushAnim, Enter: &ui.Motion{XPercent: 100}, Exit: &ui.Motion{Opacity: 0}})
						case -1:
							page.ZIndex(-1).Transition(ui.ElementTransition{Animation: &phoneNavPushAnim, Enter: &ui.Motion{XPercent: -25, Opacity: 0.82}, Exit: &ui.Motion{Opacity: 0}})
						default:
							page.Transition(phonePageStill)
						}
					default:
						page.Transition(phonePageStill)
					}
				}
				over := func() {
					if canSwipeBack {
						a.phoneSwipeRail(c, top, bottom)
					}
				}
				if progress > 0 {
					prevRoute := a.history[key.depth-1]
					prev, prevScrollKey := phonePageKeys(prevRoute, key.tab, key.depth-1)
					a.phonePage(c, prev, prevScrollKey, top, true, func(page ui.Element) {
						page.Transition(phonePageStill)
						if !reduced {
							page.Translate(-w*0.24*(1-progress), 0).DrawOver(func(p *ui.Painter, r ui.Rect) {
								p.Fill(r, ui.RGBA(0, 0, 0, 0.14*(1-progress)), 0)
							})
						}
					}, nil)
				}
				a.phonePage(c, key, scrollKey, top, false, motion, over)
			})
			if bottom <= 120 {
				a.phoneDock(c, tr, bottom, covered)
			}
			// On iOS the system draws Now Playing around the Dynamic Island.
			if connectNativePlayback == nil {
				a.phoneIsland(c, tr)
			}
			if popped {
				// The page has slid out: what was under it is the page now.
				a.popPage(0)
				c.Invalidate()
			}
		})
	})
}

// phonePage draws one page of the deck. over paints on top of it, after its
// bars: the left edge's swipe rail.
func (a *app) phonePage(c *ui.Context, key phonePageKey, scrollKey phoneScrollKey, top float32, preview bool, motion func(ui.Element), over func()) {
	page := ui.Column(c.Key(key)).Grow(1).MinHeight(0).MinWidth(0).Background(a.pal.bg)
	if preview {
		page.Absolute().Top(0).Bottom(0).Left(0).Right(0).ZIndex(-2).IgnoreInput(true).AccessHidden(true)
		r, underTop, underBottom := a.route, a.underTop, a.underBottom
		a.route, a.phonePreviewScroll = scrollKey.route, a.phoneScroll(scrollKey)
		defer func() {
			a.route, a.phonePreviewScroll = r, nil
			a.underTop, a.underBottom = underTop, underBottom
		}()
	}
	motion(page)
	page.Children(func() {
		inFlow := a.phoneHeaderInFlow()
		if inFlow {
			a.phoneHeader(c, key.depth > 0)
		}
		if key.page == pagePlaylist {
			a.phonePlaylistPending(c.Key("playlist-pending"))
		}
		body := ui.Column(c.Key("phone-content")).Grow(1).MinHeight(0).Clip()
		if key.page == pageSearch && !preview {
			// An empty-space tap gives the keyboard a place to leave the search field.
			body.Focusable().FocusRing(false)
		}
		if !preview {
			a.phoneLargeTitleSlot = ui.Rect{}
		}
		body.Children(func() { a.content(c) })
		if !inFlow {
			a.phoneNavBar(c, top, key.depth > 0)
		}
		if over != nil {
			over()
		}
	})
}
