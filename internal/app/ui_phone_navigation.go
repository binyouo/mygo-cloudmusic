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

// phonePageSettle carries a let-go page out or back. phoneDrawerSettle
// springs the drawer from the finger's speed.
var (
	phonePageSettle   = ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.EaseOut}
	phoneDrawerSettle = ui.Animation{Spring: ui.SpringOptions{Duration: 380 * time.Millisecond}}
)

const phoneBackReach, phoneBackMinPull = 24, 32

// phoneSwipe is what a horizontal swipe on the current page does: on a
// pushed page it goes back, on a tab's root it opens the drawer.
type phoneSwipe int

const (
	phoneSwipeNone phoneSwipe = iota
	phoneSwipeBack
	phoneSwipeDrawer
)

// phoneDrawerWidth is how far the drawer pushes the page aside.
func phoneDrawerWidth(w float32) float32 { return min(w*0.84, 336) }

// phoneBackGesture makes the whole page follow a finger going right, as
// the full-screen pop of iOS apps: let go past a third of the width, or
// thrown, it slides out and the page under it shows. It returns how far
// the page has gone, 0 to 1, and whether it has gone all the way.
func (a *app) phoneBackGesture(page ui.Element, width float32) (float32, bool) {
	_, _, released := page.DragEnded()
	page.Draggable(&a.phoneEdge, ui.DraggableOptions{
		Axis:   ui.Horizontal,
		Bounds: &ui.Rect{W: width},
		Rigid:  true,
		Snap: func(projected ui.Point) ui.Point {
			if released && a.phoneEdge.X >= phoneBackMinPull && projected.X >= width/3 {
				return ui.Point{X: width}
			}
			return ui.Point{}
		},
		Animation: phonePageSettle,
	})
	shown := clampL(page.DragOffset().X, 0, width)
	// Draggable writes the destination to phoneEdge on release. Wait
	// for the painted page to reach it before consuming the history entry.
	done := !page.Dragging() && a.phoneEdge.X == width && shown >= width-0.5
	return shown / width, done
}

// phoneDrawerGesture makes a tab's root page follow a finger going right
// to show the drawer under it, which rests open past halfway or thrown.
// It returns how far the page has moved aside.
func (a *app) phoneDrawerGesture(page ui.Element, dw float32) float32 {
	page.Draggable(&a.phoneDrawer, ui.DraggableOptions{
		Axis:   ui.Horizontal,
		Bounds: &ui.Rect{W: dw},
		Rigid:  true,
		Snap: func(projected ui.Point) ui.Point {
			if projected.X >= dw/2 {
				if a.phoneDrawer.X < dw {
					mygo.Haptics.Selection()
				}
				return ui.Point{X: dw}
			}
			return ui.Point{}
		},
		Animation: phoneDrawerSettle,
	})
	return clampL(page.DragOffset().X, 0, dw)
}

// openPhoneDrawer slides the drawer open, as the avatar does.
func (a *app) openPhoneDrawer(w float32) {
	a.phoneDrawer = ui.Point{X: phoneDrawerWidth(w)}
	mygo.Haptics.Selection()
}

// phoneSwipeRail lies along the page's left edge, over anything that
// scrolls across, so a swipe from the edge always takes the page.
func (a *app) phoneSwipeRail(c *ui.Context, top, bottom float32) {
	rail := ui.Box(c.Key("swipe-rail")).Absolute().Top(top + 44).Left(0).Bottom(bottom).
		Width(phoneBackReach).ZIndex(5).KeepFocus().AccessHidden(true)
	// The rail lies over the page's scroller. Give a vertical pan back
	// to that scroller while the page is at rest.
	scroll := a.ps()
	rail.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputScroll || abs32(ev.DY) <= abs32(ev.DX) || a.phoneEdge.X != 0 || a.phoneDrawer.X != 0 || scroll.MaxY <= 0 {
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
	pages := ui.Column(c.Key("phone-pages")).Fill().Margin(-top, 0, -bottom, 0).MinHeight(h).IgnoreInput(covered)
	if covered {
		// Keep the tab, its artwork and both glass bars in one composited layer during the pull.
		pages.Cache().AccessHidden(true)
	}
	pages.Children(func() {
		// The deck lets the pointer through to the drawer beside a page
		// moved aside; the pages take it themselves.
		deck := ui.Column(c.Key("phone-deck")).Fill().Clip().PassThrough()
		reduced := c.Preferences().ReduceMotion
		lastTab := ui.Local(deck, "last-tab", func() pageKind { return a.phoneTab })
		travel := float32(0)
		if *lastTab != a.phoneTab {
			travel = 12
			if phoneTabIndex(a.phoneTab) < phoneTabIndex(*lastTab) {
				travel = -travel
			}
			*lastTab = a.phoneTab
		}
		var progress float32
		key, scrollKey := phonePageKeys(a.route, a.phoneTab, len(a.history))
		navMotion := 0
		if a.phoneNavFor == key {
			navMotion = a.phoneNavMotion
		}
		swipe := phoneSwipeNone
		if !covered && bottom <= 120 && w > 0 {
			swipe = phoneSwipeDrawer
			if len(a.history) > 0 {
				swipe = phoneSwipeBack
			}
		}
		if swipe != phoneSwipeBack {
			a.phoneEdge = ui.Point{}
		}
		if swipe != phoneSwipeDrawer {
			a.phoneDrawer = ui.Point{}
		}
		dw := phoneDrawerWidth(w)
		var drawer float32
		if !reduced {
			switch navMotion {
			case 1:
				deck.ChildExit(ui.Motion{XPercent: -25, Opacity: 0.82})
			case -1:
				deck.ChildExit(ui.Motion{XPercent: 100})
			default:
				if travel != 0 {
					deck.ChildExit(ui.Motion{X: -travel})
				}
			}
		}
		var popped bool
		deck.Children(func() {
			motion := func(page ui.Element) {
				switch swipe {
				case phoneSwipeBack:
					progress, popped = a.phoneBackGesture(page, w)
				case phoneSwipeDrawer:
					drawer = a.phoneDrawerGesture(page, dw)
				}
				switch {
				case covered:
					page.Transition(phonePageStill)
				case progress > 0 || drawer > 0:
					page.Transition(phonePageStill)
					page.Shadow(-8, 0, 20, 0, ui.RGBA(0, 0, 0, 0.14*max(1-progress, drawer/dw)))
				case !reduced:
					switch navMotion {
					case 1:
						page.ZIndex(1).Transition(ui.ElementTransition{Animation: &pageSwipe, Enter: &ui.Motion{XPercent: 100}, Exit: &ui.Motion{Opacity: 0}})
					case -1:
						page.ZIndex(-1).Transition(ui.ElementTransition{Animation: &pageSwipe, Enter: &ui.Motion{XPercent: -25, Opacity: 0.82}, Exit: &ui.Motion{Opacity: 0}})
					default:
						page.Transition(ui.ElementTransition{Duration: 150 * time.Millisecond, Enter: &ui.Motion{X: travel}, Exit: &ui.Motion{Opacity: 0}})
					}
				default:
					page.Transition(phonePageStill)
				}
			}
			over := func() {
				if swipe == phoneSwipeNone {
					return
				}
				a.phoneSwipeRail(c, top, bottom)
				if drawer > 0 {
					// The page aside closes the drawer when tapped, and a
					// swipe on it pushes it back.
					ui.ButtonBase(c.Key("drawer-scrim")).Absolute().Top(0).Left(0).Right(0).Bottom(0).ZIndex(20).
						Background(ui.RGBA(0, 0, 0, 0.18*drawer/dw)).FocusRing(false).Label("关闭侧栏").
						OnClick(func() { a.phoneDrawer = ui.Point{} })
				}
			}
			if progress > 0 {
				prevRoute := a.history[key.depth-1]
				prev, prevScrollKey := phonePageKeys(prevRoute, key.tab, key.depth-1)
				a.phonePage(c, prev, prevScrollKey, top, true, func(page ui.Element) {
					page.Transition(phonePageStill)
					if !reduced {
						page.Translate(-w*0.25*(1-progress), 0).DrawOver(func(p *ui.Painter, r ui.Rect) {
							p.Fill(r, ui.RGBA(0, 0, 0, 0.10*(1-progress)), 0)
						})
					}
				}, nil)
			}
			a.phonePage(c, key, scrollKey, top, false, motion, over)
		})
		if drawer > 0 {
			a.phoneDrawerPanel(c, drawer, dw)
		}
		if bottom <= 120 {
			a.phoneDock(c, tr, bottom, covered, drawer)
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
}

// phonePage draws one page of the deck. over paints on top of it, after its
// bars: the drawer's scrim and the edge's swipe rail.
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
		body.Children(func() { a.content(c) })
		if !inFlow {
			a.phoneNavBar(c, top, key.depth > 0)
		}
		if over != nil {
			over()
		}
	})
}
