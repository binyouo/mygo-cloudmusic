package app

import (
	"fmt"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/phonechrome"
)

// The 我的 tab: the listener's profile paired on the first row with the
// app's single Settings button (zero hollow top bar, zero duplicate avatar
// or inbox tile), over their liked songs, personal music assets (local
// music, followed artists, subscribed podcasts), and their playlists under
// a native segmented control, virtualized in one ui.List.

const phoneLibraryRadius = 16

// phoneLibrary is the 我的 page.
func (a *app) phoneLibrary(c *ui.Context) {
	top, bottom := a.insets(c)
	pad := a.pagePadding()
	winW, _ := c.Size()
	scroll := a.ps()
	curScrollY := float32(scroll.Y)
	sameSession := a.chromeSurfaceScrollPage == pageLibrary && winW > 0 && (a.chromeLibraryWinW == 0 || abs32(winW-a.chromeLibraryWinW) <= 1)
	if !sameSession {
		a.chromeLibraryTabsOffsetY = 0
		a.chromeLibraryTabsRect = ui.Rect{}
		a.chromeLibraryScrollDelta = 0
	} else {
		a.chromeLibraryScrollDelta = a.chromeLibraryScrollY - curScrollY
	}
	a.chromeLibraryScrollY = curScrollY
	a.chromeLibraryWinW = winW
	a.chromeLibrarySawTabs = false
	a.underTop = scroll.Y > 36
	a.underBottom = true

	var liked *netease.Playlist
	var rows []*netease.Playlist
	created := 0
	signedIn := a.profile != nil
	if signedIn {
		for i := range a.mine {
			if a.mine[i].SpecialType == 5 {
				liked = &a.mine[i]
			} else {
				created++
			}
		}
		if a.phoneMineTab == 0 {
			rows = make([]*netease.Playlist, 0, created)
			for i := range a.mine {
				if a.mine[i].SpecialType != 5 {
					rows = append(rows, &a.mine[i])
				}
			}
		} else {
			rows = make([]*netease.Playlist, len(a.saved))
			for i := range a.saved {
				rows[i] = &a.saved[i]
			}
		}
	}
	first := 1
	body := 0
	gridMode := a.phoneMineGrid && len(rows) > 0
	if signedIn {
		first = 2
		if gridMode {
			body = 1
		} else {
			body = max(len(rows), 1)
		}
	}
	n := first + body + 1
	ls := a.ls()
	ls.Key = func(i int) any {
		switch {
		case i == 0:
			return "head"
		case i == n-1:
			return "foot"
		case i < first:
			return "tabs"
		case len(rows) == 0:
			return "none"
		case gridMode:
			return "mine-grid-row"
		}
		return rows[i-first].ID
	}
	topPad := top + 4
	if !a.phoneInlineRoot() {
		topPad = top + pageGap
	}
	ui.List(c.Key("library"), ls, n, func(i int) {
		switch {
		case i == 0:
			ui.Column(c).Gap(12).Padding(0, 0, 8, 0).Children(func() {
				a.startMark(c)
				a.phoneLibraryHeader(c)
				if liked != nil {
					a.phoneLikedCard(c, liked)
				}
				a.phoneLibraryAssets(c)
			})
		case i == n-1:
			ui.Column(c).Height(8).Children(func() { a.endMark(c) })
		case i < first:
			a.phoneLibraryTabs(c, created, len(a.saved), topPad, pad, winW, liked != nil, curScrollY)
		case len(rows) == 0:
			text := "还没有创建歌单"
			if a.phoneMineTab == 1 {
				text = "还没有收藏歌单"
			}
			ui.Column(c).Height(88).Radius(phoneLibraryRadius).Center().Background(a.pal.hover).Children(func() {
				ui.Text(c, text).FontSize(14).TextColor(a.pal.muted)
			})
		case gridMode:
			keys := make([]any, len(rows))
			for idx := range rows {
				keys[idx] = rows[idx].ID
			}
			a.phoneReflowGrid(c, "mine-grid", 2, 14, 16, keys, func(idx int) {
				a.phoneLibraryGridCard(c, rows[idx], a.phoneMineTab == 1)
			})
		default:
			k := i - first
			a.phoneLibraryRow(c, rows[k], k == 0, k == len(rows)-1, a.phoneMineTab == 1)
		}
	}).Grow(1).TrackScroll(scroll).Padding(topPad, pad, bottom+32, pad).ScrollbarInsets(top, 0, bottom, 0)

	// When the tabs row scrolls out of the virtual List's buffer, derive its
	// exact current-frame window rect from its recorded content-space offset so
	// the native Glass tabs row stays pinned cleanly under the top nav bar.
	if !signedIn {
		a.chromeLibraryTabsRect = ui.Rect{}
		a.chromeLibraryTabsOffsetY = 0
	} else if !a.chromeLibrarySawTabs && a.chromeLibraryTabsOffsetY > 0 && a.chromeLibraryTabsRect.W > 0 {
		a.chromeLibraryTabsRect.Y = a.chromeLibraryTabsOffsetY - curScrollY
	}
}

// phoneLibraryHeader pairs the listener's profile card on the left with
// the app's single Settings button on the right, eliminating both the
// hollow top bar and the redundant "我的" + profile double header.
func (a *app) phoneLibraryHeader(c *ui.Context) {
	p := a.pal
	name, sub, label := "立即登录", "登录后同步歌单、喜欢与关注", "登录网易云音乐"
	if a.profile != nil {
		name, label = a.profile.Nickname, a.profile.Nickname
		sub = "查看个人主页"
		if d := a.users[a.profile.UserID]; d != nil && d.user != nil {
			sub = fmt.Sprintf("%s 关注 · %s 粉丝", count(d.user.Follows), count(d.user.Followeds))
		}
	}
	ui.Row(c.Key("library-head")).AlignItems(ui.Center).Gap(12).Padding(2, 0, 2, 0).Children(func() {
		prof := ui.ButtonBase(c.Key("profile")).Grow(1).MinWidth(0).Gap(12).AlignItems(ui.Center).
			Radius(14).FocusRing(false).Label(label)
		phonePressScale(c, prof, 0.98)
		prof.Children(func() {
			if a.profile != nil {
				userTarget := route{page: pageUser, id: a.profile.UserID}
				av := ui.Box(c.Key("prof-av")).Size(48, 48).Radius(24).Shrink(0)
				a.phoneNavArt(av, userTarget)
				av.Children(func() {
					a.avatar(c, a.profile.AvatarURL, 48, p.hover)
				})
			} else {
				ui.Box(c).Size(48, 48).Radius(24).Center().Background(p.hover).Children(func() {
					ui.Icon(c, iconUser).Size(22, 22).TextColor(p.muted)
				})
			}
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				nameTxt := ui.Text(c.Key("prof-name"), name).FontSize(22).FontWeight(800).LetterSpacing(-0.4).SingleLine()
				if a.profile != nil {
					a.phoneNavTitle(nameTxt, route{page: pageUser, id: a.profile.UserID})
				}
				ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
					ui.Text(c, sub).FontSize(12.5).TextColor(p.muted).SingleLine().Shrink(1).MinWidth(0)
					ui.Icon(c, iconForward).Size(11, 11).TextColor(p.faint)
				})
			})
		})
		if prof.Clicked() {
			if a.profile == nil {
				a.openLogin()
				return
			}
			a.phoneUserTab = 0
			a.open(route{page: pageUser, id: a.profile.UserID})
		}
		if a.chromeActive {
			// Native iOS 26 PhoneGlassTopBarView hosts the floating Liquid Glass settings orb.
			ui.Box(c.Key("settings-slot")).Size(38, 38).AccessHidden(true)
		} else {
			a.phoneGlassButton(c.Key("settings"), iconSettings, "设置", a.openSettings)
		}
	})
}

// phoneLibraryAssets surfaces the listener's personal music assets directly
// on 我的 — Local Music, Followed Artists and Subscribed Podcasts — without
// repeating the Message Center button.
func (a *app) phoneLibraryAssets(c *ui.Context) {
	p := a.pal
	var artistSub, podcastSub string
	if a.profile != nil {
		if d := a.users[a.profile.UserID]; d != nil {
			if d.artistsShown {
				artistSub = fmt.Sprintf("%d 位", len(d.artists))
			}
			if d.podcastsShown {
				podcastSub = fmt.Sprintf("%d 档", len(d.podcasts))
			}
		}
	}
	tile := func(key string, icon *ui.SVG, title, sub string, run func()) {
		// Fixed Height(94) keeps the assets row height identical before and
		// after async user counts arrive, preventing any vertical jump on first entry.
		b := ui.ButtonBase(c.Key(key)).Grow(1).Basis(0).MinWidth(0).Height(94).Column().AlignItems(ui.Center).Justify(ui.Center).
			Gap(5).Padding(10, 6, 10, 6).Radius(14).Background(p.hover).FocusRing(false).
			Label(title).OnClick(run)
		if b.Pressed() {
			b.Background(p.press)
		}
		phonePressScale(c, b, 0.95)
		b.Children(func() {
			ui.Box(c).Size(34, 34).Radius(17).Center().Background(p.accent.Alpha(0.12)).Children(func() {
				ui.Icon(c, icon).Size(17, 17).TextColor(p.accent)
			})
			ui.Text(c, title).FontSize(12.5).FontWeight(600).SingleLine()
			if sub != "" {
				ui.Text(c, sub).FontSize(11).FontFeatures("tnum").TextColor(p.muted).SingleLine().Margin(-2, 0, 0, 0)
			}
		})
	}
	ui.Row(c.Key("assets")).Gap(8).AlignItems(ui.Stretch).Children(func() {
		tile("local", iconFolder, "本地音乐", "", func() { a.open(route{page: pageLocal}) })
		tile("artists", iconUsers, "关注歌手", artistSub, func() {
			if a.profile == nil {
				a.openLogin()
				return
			}
			a.phoneUserTab = 2
			a.open(route{page: pageUser, id: a.profile.UserID})
		})
		tile("podcasts", iconPodcast, "订阅播客", podcastSub, func() {
			if a.profile == nil {
				a.switchPhoneTab(pagePodcasts)
				return
			}
			a.phoneUserTab = 1
			a.open(route{page: pageUser, id: a.profile.UserID})
		})
	})
}

// phoneLibraryTabs swaps the created and saved playlists with a Liquid Glass
// segmented capsule, paired with a List/Grid layout toggle and a + (新建歌单)
// glass orb. On iOS 26 (chromeActive), PhoneGlassLibraryOverlayView renders
// this row with real native UIGlassContainerEffect + UIGlassEffect.
func (a *app) phoneLibraryTabs(c *ui.Context, created, saved int, topPad, pad, winW float32, hasLiked bool, curScrollY float32) {
	createdText, savedText := "创建歌单", "收藏歌单"
	if created > 0 {
		createdText = fmt.Sprintf("创建歌单 (%d)", created)
	}
	if saved > 0 {
		savedText = fmt.Sprintf("收藏歌单 (%d)", saved)
	}
	if a.chromeActive {
		ui.Row(c.Key("mine-tabs")).Padding(6, 0, 10, 0).AlignItems(ui.Center).Children(func() {
			slot := ui.Box(c.Key("mine-tabs-slot")).Grow(1).Height(40).Opacity(0).IgnoreInput(true).AccessHidden(true)
			if r := slot.LayoutBounds(); r.W > 0 && r.H > 0 {
				r.Y += a.chromeLibraryScrollDelta
				a.chromeLibraryTabsRect = r
				a.chromeLibraryTabsOffsetY = r.Y + a.chromeLibraryScrollY
				a.chromeLibrarySawTabs = true
			} else if winW > 2*pad {
				// Deterministic frame-1 placement matching Row 0's exact fixed heights
				// (48 header + 12 gap + optional 88 liked card + 94 assets + 8 pad + 6 top pad)
				// so the native glass row appears on frame 1 with zero pop-in jitter.
				estOffsetY := topPad + 48 + 12 + 94 + 8 + 6
				if hasLiked {
					estOffsetY += 72 + 4 + 12
				}
				a.chromeLibraryTabsRect = ui.Rect{
					X: pad,
					Y: estOffsetY - curScrollY,
					W: winW - 2*pad,
					H: 40,
				}
				a.chromeLibraryTabsOffsetY = estOffsetY
				a.chromeLibrarySawTabs = true
			}
		})
		return
	}
	ui.Row(c.Key("mine-tabs")).Padding(6, 0, 10, 0).Gap(8).AlignItems(ui.Center).Children(func() {
		a.phoneSegmented(c.Key("mine-seg"), &a.phoneMineTab, []string{"创建歌单", "收藏歌单"}, createdText, savedText)
		layoutIcon, layoutLabel := iconGrid, "切换为封面网格"
		if a.phoneMineGrid {
			layoutIcon, layoutLabel = iconList, "切换为列表视图"
		}
		a.phoneGlassButton(c.Key("mine-layout"), layoutIcon, layoutLabel, func() {
			a.phoneMineGrid = !a.phoneMineGrid
			mygo.Haptics.Selection()
		})
		a.phoneGlassButton(c.Key("new-playlist"), iconPlus, "新建歌单", func() {
			mygo.Haptics.Light()
			a.newPlaylist(nil)
		})
	})
}

func (a *app) phoneLibraryGridCard(c *ui.Context, pl *netease.Playlist, saved bool) {
	p := a.pal
	target := route{page: pagePlaylist, id: pl.ID}
	winW, _ := c.Size()
	colW := max(100, (winW-2*a.pagePadding()-14)*0.5)
	card := ui.ButtonBase(c.Key(pl.ID)).Height(colW + 46).Column().Gap(6).AlignItems(ui.Stretch).FocusRing(false).Label(pl.Name)
	phonePressScale(c, card, 0.97)
	card.Children(func() {
		art := ui.Box(c.Key("grid-cov")).Size(colW, colW).Radius(12).Shrink(0)
		a.phoneNavArt(art, target)
		art.Children(func() {
			a.coverFill(c, pl.Cover(), 400, 12)
			if a.chromeActive {
				plCopy := pl
				more := ui.Box(c.Key("grid-more")).Absolute().Top(6).Right(6).Size(32, 32).Radius(16).
					Opacity(0).IgnoreInput(true).AccessHidden(true)
				a.addChromeSurface(c, more, phonechrome.SurfaceItem{
					ID:     fmt.Sprintf("grid-more:%d", pl.ID),
					Kind:   "orb",
					Radius: 16,
					OnDark: true,
					Symbol: "ellipsis",
					Label:  "歌单操作：" + pl.Name,
				}, func(anchor ui.Rect) {
					if !a.presentNativePlaylistMenu(plCopy, anchor) {
						a.setPhoneMenuAnchor(anchor)
						a.phonePlaylistTarget = plCopy.ID
					}
				})
			} else {
				more := ui.ButtonBase(c.Key("grid-more")).Absolute().Top(6).Right(6).Size(32, 32).Radius(16).Center().
					Material(liquidGlass{Kind: glassClear, Interactive: true, OnDark: true}).
					TextColor(white).Label("歌单操作：" + pl.Name)
				more.Children(func() {
					ui.Icon(c, iconMore).Size(15, 15)
				})
				if more.Clicked() {
					anchor := more.Bounds()
					if !a.presentNativePlaylistMenu(pl, anchor) {
						a.setPhoneMenuAnchor(anchor)
						a.phonePlaylistTarget = pl.ID
					}
				}
			}
		})
		ui.Column(c).Height(38).Gap(2).Children(func() {
			title := ui.Text(c.Key("grid-title"), pl.Name).FontSize(14.5).FontWeight(600).SingleLine()
			a.phoneNavTitle(title, target)
			n := pl.TrackCount
			if n <= 0 {
				n = max(len(pl.Tracks), len(pl.TrackIDs))
			}
			if saved && pl.Creator.Nickname != "" {
				ui.Textf(c, "%d 首 · %s", n, pl.Creator.Nickname).FontSize(12).TextColor(p.muted).SingleLine()
			} else {
				ui.Textf(c, "%d 首", n).FontSize(12).TextColor(p.muted).SingleLine()
			}
		})
	})
	if card.Clicked() {
		a.open(target)
	}
}

// phoneLibraryRow is a playlist of the page's grouped card: its cover, its
// name over its count (and, saved, who made it), and its actions.
func (a *app) phoneLibraryRow(c *ui.Context, pl *netease.Playlist, first, last, saved bool) {
	p := a.pal
	var top, bottom float32
	if first {
		top = phoneLibraryRadius
	}
	if last {
		bottom = phoneLibraryRadius
	}
	target := route{page: pagePlaylist, id: pl.ID}
	b := ui.ButtonBase(c.Key(pl.ID)).Height(68).Padding(0, 4, 0, 12).Gap(12).AlignItems(ui.Center).FocusRing(false).
		Radius(top, top, bottom, bottom).Background(p.hover).Label(pl.Name)
	if b.Pressed() {
		b.Background(p.press)
	}
	b.Children(func() {
		cov := a.cover(c.Key("lib-cov"), pl.Cover(), 120, 48, 8)
		a.phoneNavArt(cov, target)
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			title := ui.Text(c.Key("lib-title"), pl.Name).FontSize(16).SingleLine()
			a.phoneNavTitle(title, target)
			n := pl.TrackCount
			if n <= 0 {
				n = max(len(pl.Tracks), len(pl.TrackIDs))
			}
			if saved && pl.Creator.Nickname != "" {
				ui.Textf(c, "%d 首 · %s", n, pl.Creator.Nickname).FontSize(13).TextColor(p.muted).SingleLine()
			} else {
				ui.Textf(c, "%d 首", n).FontSize(13).TextColor(p.muted).SingleLine()
			}
		})
		a.phonePlaylistActions(c.Key("playlist-actions"), pl)
		if !last {
			ui.Box(c).Absolute().Left(72).Right(0).Bottom(0).Height(0.5).Background(p.hairline).AccessHidden(true)
		}
	})
	if b.Clicked() {
		a.open(route{page: pagePlaylist, id: pl.ID})
	}
}
