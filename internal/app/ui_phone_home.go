package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

// phoneHome is the phone's 推荐 page: an inline greeting paired on the
// same row with the single message-center bell, over the Daily Mix vinyl
// card, Personal FM, and horizontal shelves of playlists and charts.
func (a *app) phoneHome(c *ui.Context) {
	pad := a.pagePadding()
	top, bottom := a.insets(c)
	topPad := top + 3
	if !a.phoneInlineRoot() {
		topPad = top + pageGap
	}
	now := c.Now()
	loading := len(a.featured) == 0 && len(a.charts) == 0 && len(a.daily) == 0
	if loading && !a.homeLoading {
		ui.Column(c.Key("home-empty")).Fill().Padding(topPad, pad, bottom+24, pad).Children(func() {
			a.phoneHomeHeaderBar(c, now)
			ui.Column(c).Grow(1).MinHeight(0).Children(func() {
				a.centered(c, a.homeErr, a.loadHome)
			})
		})
		return
	}
	ui.Scroll(c.Key("home")).TrackScroll(a.ps()).Grow(1).Padding(topPad, pad, bottom+24, pad).ScrollbarInsets(top, 0, bottom, 0).Children(func() {
		a.startMark(c)
		defer a.endMark(c)
		a.phoneHomeHeaderBar(c, now)
		if loading {
			a.phoneHomeSkeleton(c, a.pageShimmer(c))
			return
		}
		a.phoneHomeHeroes(c, now)
		if len(a.recPlaylists) > 0 {
			a.phoneHomeHeader(c, "推荐歌单", nil)
			a.phoneShelf(c, ui.SnapProximity, func() {
				for i := range a.recPlaylists {
					a.phoneShelfCard(c, &a.recPlaylists[i])
				}
			})
		}
		if len(a.charts) > 0 {
			a.phoneHomeHeader(c, "排行榜", func() { a.open(route{page: pageCharts}) })
			w, _ := c.Size()
			a.phoneShelf(c, ui.SnapMandatory, func() {
				for i := range a.charts {
					a.phoneChartCard(c, &a.charts[i], w-2*pad-24)
				}
			})
		}
		if len(a.featured) > 0 {
			a.phoneHomeHeader(c, "精选歌单", nil)
			a.phoneShelf(c, ui.SnapProximity, func() {
				for i := range a.featured {
					a.phoneShelfCard(c, &a.featured[i])
				}
			})
		}
	})
}

// phoneHomeHeaderBar places the greeting title and the single canonical
// message-center button on one horizontal baseline right below the status bar.
func (a *app) phoneHomeHeaderBar(c *ui.Context, now time.Time) {
	_ = now
	ui.Row(c.Key("home-head")).AlignItems(ui.Center).Gap(12).Margin(0, 0, 14, 0).Children(func() {
		a.phoneLargeTitleSpacer(c, 32, 0).Grow(1).MinWidth(0)
		a.phoneInboxButton(c)
	})
}

// phoneInboxButton is the app's single phone entry to the message center,
// wearing an unread badge when private messages or notifications wait.
func (a *app) phoneInboxButton(c *ui.Context) {
	if a.chromeActive {
		// Native iOS 26 PhoneGlassTopBarView hosts the floating Liquid Glass
		// inbox orb and unread badge; reserve the row slot to keep title width aligned.
		ui.Box(c.Key("inbox-wrap")).Size(38, 38).AccessHidden(true)
		return
	}
	p := a.pal
	badge := a.messageBadge()
	ui.Box(c.Key("inbox-wrap")).Size(38, 38).Center().Children(func() {
		a.phoneGlassButton(c.Key("inbox"), iconBell, "消息", func() {
			if a.profile == nil {
				a.openLogin()
				return
			}
			a.open(route{page: pageMessages})
		})
		if badge > 0 {
			text := "99+"
			if badge <= 99 {
				text = fmt.Sprint(badge)
			}
			ui.Box(c.Key("mail-dot")).Absolute().Top(-2).Right(-3).MinWidth(17).Height(17).PaddingX(4).Radius(8.5).
				Center().Background(ui.RGB(250, 80, 78)).Border(1.5, p.bg).IgnoreInput(true).Label("有未读消息").
				Children(func() {
					ui.Text(c, text).FontSize(10).FontWeight(700).FontFeatures("tnum").TextColor(white).SingleLine()
				})
		}
	})
}

// phoneHomeHeroes pairs the Daily Mix vinyl-sleeve card with Personal FM,
// replacing the redundant 4-circle row that duplicated Podcasts and Charts.
func (a *app) phoneHomeHeroes(c *ui.Context, now time.Time) {
	ui.Row(c.Key("home-heroes")).Gap(10).AlignItems(ui.Stretch).Children(func() {
		a.phoneDailyHeroCard(c, now)
		a.phoneFMHeroCard(c)
	})
}

func (a *app) phoneDailyHeroCard(c *ui.Context, now time.Time) {
	songs := a.daily
	var art *artwork
	var coverURL string
	if len(songs) > 0 {
		coverURL = songs[0].Album.PicURL
		art = a.art.get(netease.Sized(coverURL, 400), true)
	}
	deep, rich, _ := dailyColors(art)
	dailyRoute := route{page: pageDaily}
	card := ui.ButtonBase(c.Key("daily-hero")).Grow(155).Basis(0).MinWidth(0).Height(146).Radius(18).
		Padding(13, 14, 12, 14).Column().Justify(ui.SpaceBetween).AlignItems(ui.Start).
		Clip().FocusRing(false).Label("每日推荐").TextColor(white)
	a.phoneCardFrame(card, dailyRoute)
	phonePressScale(c, card, 0.97)
	card.LinearGradient(ui.LinearGradient{Angle: 128, Oklab: true, Stops: []ui.GradientStop{
		{Color: deep, At: 0},
		{Color: rich, At: 0.72},
		{Color: rich.Mix(deep, 0.35), At: 1},
	}}).Shadow(0, 10, 24, -10, a.pal.cardShade)
	card.DrawOver(func(pt *ui.Painter, r ui.Rect) {
		pt.Stroke(r, white.Alpha(0.16), 18, 0.75)
	})
	card.Children(func() {
		// Peeking vinyl disc and sleeve at the bottom-right corner.
		ui.Box(c.Key("hero-disc")).Absolute().Right(-16).Bottom(-16).Size(90, 90).Radius(45).
			Background(ui.Hex("#121216")).PassThrough().Draw(func(pt *ui.Painter, r ui.Rect) {
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			for rr := float32(18); rr < r.W*0.46; rr += 4.5 {
				pt.Stroke(ui.Rect{X: cx - rr, Y: cy - rr, W: 2 * rr, H: 2 * rr}, white.Alpha(0.08), rr, 0.7)
			}
			pt.Fill(ui.Rect{X: cx - 13, Y: cy - 13, W: 26, H: 26}, ui.Hex("#d8262d"), 13)
			pt.Fill(ui.Rect{X: cx - 2.5, Y: cy - 2.5, W: 5, H: 5}, ui.Hex("#121216"), 2.5)
		})
		if coverURL != "" {
			sleeve := ui.Box(c.Key("hero-sleeve")).Absolute().Right(12).Bottom(12).Size(58, 58).Radius(9).
				Shadow(0, 8, 18, -4, ui.RGBA(0, 0, 0, 0.45)).PassThrough()
			a.phoneNavArt(sleeve, dailyRoute)
			sleeve.Children(func() {
				a.coverFill(c, coverURL, 240, 9)
				ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(9).Border(0.75, white.Alpha(0.24)).PassThrough()
			})
		}

		ui.Column(c).ZIndex(1).MinWidth(0).AlignSelf(ui.Stretch).Gap(2).PassThrough().Children(func() {
			ui.Textf(c, "%d月%d日 · 每日更新", now.Month(), now.Day()).FontSize(11).FontWeight(650).
				FontFeatures("tnum").TextColor(white.Alpha(0.74)).SingleLine()
			heroTitle := ui.Text(c.Key("daily-hero-title"), "每日推荐").FontSize(19).FontWeight(800).LetterSpacing(-0.3).SingleLine()
			a.phoneNavTitle(heroTitle, dailyRoute)
			sub := a.dailyNote()
			if len(songs) > 0 {
				sub = dailyArtists(songs)
			}
			ui.Box(c).Padding(0, 62, 0, 0).Children(func() {
				ui.Text(c, sub).FontSize(11.5).TextColor(white.Alpha(0.8)).SingleLine()
			})
		})

		if len(songs) > 0 {
			play := ui.ButtonBase(c.Key("daily-hero-play")).ZIndex(2).Height(28).PaddingX(11).Radius(14).Gap(4).
				AlignItems(ui.Center).Background(white.Alpha(0.92)).TextColor(ui.Hex("#1a1a1f")).
				Label("播放每日推荐")
			phonePressScale(c, play, 0.94)
			play.Children(func() {
				ui.Icon(c, iconPlay).Size(10, 10)
				ui.Text(c, "播放").FontSize(12).FontWeight(700).SingleLine()
			})
			if play.Clicked() {
				if a.pl.Shuffle() {
					a.pl.ToggleShuffle()
				}
				a.pl.PlayQueueFrom(songs, 0, player.QueueSource{Kind: "recommend"})
			}
		} else {
			ui.Row(c).ZIndex(1).Height(28).PaddingX(11).Radius(14).Gap(4).AlignItems(ui.Center).
				Background(white.Alpha(0.2)).PassThrough().Children(func() {
				ui.Icon(c, iconPlay).Size(10, 10)
				ui.Text(c, "查看").FontSize(12).FontWeight(700).SingleLine()
			})
		}
	})
	if card.Clicked() {
		a.open(route{page: pageDaily})
	}
}

func (a *app) phoneFMHeroCard(c *ui.Context) {
	fmRoute := route{page: pageFM}
	card := ui.ButtonBase(c.Key("fm-hero")).Grow(100).Basis(0).MinWidth(0).Height(146).Radius(18).
		Padding(13, 12, 12, 12).Column().Justify(ui.SpaceBetween).AlignItems(ui.Stretch).
		Clip().FocusRing(false).Label("私人FM").TextColor(white)
	a.phoneCardFrame(card, fmRoute)
	phonePressScale(c, card, 0.97)
	card.LinearGradient(ui.LinearGradient{Angle: 155, Stops: []ui.GradientStop{
		{Color: ui.Hex("#28364a"), At: 0},
		{Color: ui.Hex("#1c2130"), At: 1},
	}}).Shadow(0, 10, 24, -10, a.pal.cardShade)
	card.DrawOver(func(pt *ui.Painter, r ui.Rect) {
		pt.Stroke(r, white.Alpha(0.14), 18, 0.75)
	})
	card.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).PassThrough().Children(func() {
			ui.Text(c, "无尽漫游").FontSize(11).FontWeight(650).TextColor(white.Alpha(0.72)).SingleLine()
			bars := ui.Row(c.Key("fm-hero-bars")).Gap(2.5).Height(16).AlignItems(ui.End)
			a.phoneFMBars(bars)
			bars.Children(func() {
				for _, h := range []float32{7, 14, 10, 16} {
					ui.Box(c).Size(2.5, h).Radius(1.25).Background(white.Alpha(0.76))
				}
			})
		})
		ui.Column(c).Gap(2).PassThrough().Children(func() {
			fmTitle := ui.Text(c.Key("fm-hero-title"), "私人 FM").FontSize(17).FontWeight(800).LetterSpacing(-0.2).SingleLine()
			a.phoneNavTitle(fmTitle, fmRoute)
			ui.Text(c, "推荐 · 熟悉 · 探索").FontSize(11.5).TextColor(white.Alpha(0.72)).SingleLine()
		})
	})
	if card.Clicked() {
		a.open(fmRoute)
	}
}

// phoneHomeHeader is a shelf's 18/700 title, with a muted "更多 >" where
// it opens a page.
func (a *app) phoneHomeHeader(c *ui.Context, title string, open func()) {
	p := a.pal
	if open == nil {
		ui.Text(c, title).FontSize(18).FontWeight(700).Margin(22, 0, 10, 0)
		return
	}
	ui.ButtonBase(c).AlignSelf(ui.Stretch).Margin(22, 0, 10, 0).AlignItems(ui.Center).Label(title).OnClick(open).Children(func() {
		ui.Text(c, title).FontSize(18).FontWeight(700).Grow(1)
		ui.Text(c, "更多").FontSize(13).TextColor(p.muted)
		ui.Icon(c, iconForward).Size(12, 12).TextColor(p.muted)
	})
}

// phoneShelf is a home shelf: a horizontal strip that bleeds to the
// screen's edges and snaps per its mode.
func (a *app) phoneShelf(c *ui.Context, snap ui.Snap, children func()) {
	pad := a.pagePadding()
	ui.ScrollHorizontal(c).Scrollbars(false).Gap(12).Margin(0, -pad, 0, -pad).Padding(0, pad).
		ScrollSnap(snap).Shrink(0).Children(children)
}

// phoneShelfCard is a 120 square playlist card of the shelves: its cover
// with a play-count badge, its name under it.
func (a *app) phoneShelfCard(c *ui.Context, pl *netease.Playlist) {
	target := route{page: pagePlaylist, id: pl.ID}
	card := ui.ButtonBase(c.Key(pl.ID)).Width(120).Column().Gap(6).AlignItems(ui.Stretch).FocusRing(false).Label(pl.Name)
	phonePressScale(c, card, 0.97)
	card.Children(func() {
		art := ui.Box(c.Key("shelf-art")).AspectRatio(1).Radius(10)
		if !art.InViewMargin(100, 132) {
			art.Background(a.pal.hover)
		} else {
			a.phoneNavArt(art, target)
			art.Children(func() {
				a.coverFill(c, pl.Cover(), 400, 10)
				if pl.PlayCount > 0 {
					cnt := ui.Row(c.Key("shelf-cnt")).Absolute().Top(6).Right(6).Padding(1, 6).Radius(999).Gap(3).AlignItems(ui.Center).
						Background(ui.RGBA(0, 0, 0, 0.35)).TextColor(white)
					a.phonePlayCount(cnt, target)
					cnt.Children(func() {
						ui.Icon(c, iconPlay).Size(7, 7)
						ui.Text(c, plays(pl.PlayCount)).FontSize(10).FontWeight(600).SingleLine()
					})
				}
			})
		}
		title := ui.Text(c.Key("shelf-title"), pl.Name).FontSize(13).MaxLines(2).LineHeight(1.3)
		a.phoneNavTitle(title, target)
	})
	if card.Clicked() {
		a.open(target)
	}
}

// phoneChartCard is a chart's card of the paged shelf: the chart cover
// beside its name and its top three songs.
func (a *app) phoneChartCard(c *ui.Context, pl *netease.Playlist, w float32) {
	p := a.pal
	target := route{page: pagePlaylist, id: pl.ID}
	card := ui.ButtonBase(c.Key(pl.ID)).Width(w).MinHeight(120).Padding(14).Radius(14).Gap(12).AlignItems(ui.Center).
		Background(p.hover).FocusRing(false).Label(pl.Name).OnClick(func() { a.open(target) })
	phonePressScale(c, card, 0.97)
	// The shells keep every snap point; only nearby cards lay out their
	// three-song preview and ask for a cover.
	if !card.InViewMargin(100, w) {
		return
	}
	a.phoneCardFrame(card, target)
	card.Children(func() {
		cov := ui.Box(c.Key("chart-art")).Size(64, 64).Radius(9).Shrink(0)
		a.phoneNavArt(cov, target)
		cov.Children(func() {
			a.coverFill(c, pl.Cover(), 200, 9)
		})
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Baseline).Children(func() {
				title := ui.Text(c.Key("chart-title"), pl.Name).FontSize(16).FontWeight(700).SingleLine().Shrink(1).MinWidth(0)
				a.phoneNavTitle(title, target)
				ui.Text(c, pl.UpdateFreq).FontSize(12).TextColor(p.muted).SingleLine()
			})
			for i, line := range pl.Preview {
				if i >= 3 {
					break
				}
				ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
					ui.Textf(c, "%d", i+1).FontSize(15).FontWeight(700).Width(13).FontFeatures("tnum").TextColor(p.accent)
					ui.RichText(c,
						ui.Span{Text: line.First, Weight: 500, Size: 14},
						ui.Span{Text: "  " + line.Second, Color: p.muted, Size: 12},
					).SingleLine().Shrink(1).MinWidth(0)
				})
			}
		})
	})
}

// phoneHomeSkeleton mirrors the page while home loads: the two hero cards,
// a shelf header and a row of squares under the inline greeting bar.
func (a *app) phoneHomeSkeleton(c *ui.Context, s shimmer) {
	ui.Row(c).Gap(10).Children(func() {
		s.bone(c, 18).Grow(155).Basis(0).Height(146)
		s.bone(c, 18).Grow(100).Basis(0).Height(146)
	})
	s.text(c, 18, 1.2).Width(120).Margin(22, 0, 10, 0)
	ui.Row(c).Gap(12).Children(func() {
		for range 3 {
			ui.Column(c).Grow(1).Basis(0).Gap(6).Children(func() {
				s.bone(c, 10).AspectRatio(1)
				s.text(c, 13, 1.3).WidthPercent(70)
			})
		}
	})
}
