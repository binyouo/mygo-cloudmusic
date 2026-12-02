package app

import (
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// followFeed is NetEase's followed-accounts timeline, swapped out in tests.
var followFeed = netease.FollowFeed

// feedPageSize is how many events a feed page asks for.
const feedPageSize = 30

// loadFeed loads the feed's first page, or its next one for more: the
// listener's follow timeline, off the UI thread, published through post.
func (a *app) loadFeed(more bool) {
	if a.profile == nil || a.feedPage.loading {
		return
	}
	if a.feedPage.loaded && (!more || !a.feedPage.more) {
		return
	}
	a.feedPage.loading, a.feedPage.err = true, ""
	before := a.feedBefore
	if !a.feedPage.loaded {
		before = -1
	}
	revision := a.accountRevision
	go func() {
		events, last, m, err := followFeed(feedPageSize, before)
		a.post(func() {
			if revision != a.accountRevision {
				return
			}
			a.feedPage.loading = false
			if err != nil {
				a.feedPage.err = "动态加载失败"
				return
			}
			a.feedEvents = append(a.feedEvents, events...)
			a.feedPage.loaded = true
			a.feedPage.more = m && len(events) > 0 && (before == -1 || last < before)
			a.feedBefore = last
		})
	}()
}

// refreshFeed starts the feed over, as tapping the tab again does.
func (a *app) refreshFeed() {
	a.feedEvents, a.feedPage, a.feedBefore = nil, paged{}, 0
	a.loadFeed(false)
}

// phoneFeed is the 动态 tab: the events of those the listener follows.
func (a *app) phoneFeed(c *ui.Context) {
	top, bottom := a.insets(c)
	topPad := top + pageGap
	if a.phoneInlineRoot() {
		topPad = top + 8
	}
	if a.profile != nil && a.feedPage.loaded && len(a.feedEvents) > 0 {
		pad := a.pagePadding()
		scroll := a.ps()
		a.underTop = scroll.Y > 36
		// Rows out of view are not built, their marks with them: the end
		// mark corrects this while the last row shows, and content is
		// under the player whenever it doesn't.
		a.underBottom = true
		events := a.feedEvents
		ui.List(c.Key("feed"), a.ls(), len(events)+2, func(i int) {
			switch i {
			case 0:
				ui.Column(c).Children(func() {
					a.startMark(c)
					ui.Text(c, "动态").FontSize(32).FontWeight(800).LetterSpacing(-0.6).Margin(0, 0, 14, 0)
				})
			case len(events) + 1:
				ui.Column(c).Children(func() {
					defer a.endMark(c)
					a.pageFoot(c, &a.feedPage, func() { a.loadFeed(true) })
				})
			default:
				e := &events[i-1]
				a.event(c.Key(e.ID), e)
			}
		}).Grow(1).TrackScroll(scroll).Padding(topPad, pad, bottom+32, pad).ScrollbarInsets(top, 0, bottom, 0)
		return
	}
	p := a.pal
	ui.Scroll(c.Key("feed-empty")).TrackScroll(a.ps()).Grow(1).Padding(topPad, a.pagePadding(), bottom+32, a.pagePadding()).ScrollbarInsets(top, 0, bottom, 0).Children(func() {
		a.startMark(c)
		defer a.endMark(c)
		ui.Text(c, "动态").FontSize(32).FontWeight(800).LetterSpacing(-0.6).Margin(0, 0, 14, 0)
		switch {
		case a.profile == nil:
			ui.Column(c).Grow(1).Center().Padding(60, 0).Gap(18).Children(func() {
				ui.Text(c, "登录后查看关注的人的动态").FontSize(14).TextColor(p.muted)
				ui.PrimaryButton(c.Key("login"), "登录").OnClick(a.openLogin)
			})
		case a.feedPage.err != "" && !a.feedPage.loaded:
			a.centered(c, a.feedPage.err, func() { a.loadFeed(false) })
		case !a.feedPage.loaded:
			a.loadFeed(false)
			commentSkeleton(c.Key("loading"), a.pageShimmer(c), 3)
		default:
			ui.Text(c, "还没有动态，去关注喜欢的歌手和朋友吧").FontSize(14).TextColor(p.muted).Padding(40, 0).AlignSelf(ui.Center)
		}
	})
}
