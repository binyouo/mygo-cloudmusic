package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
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
	scroll := a.ps()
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
	if signedIn {
		first, body = 2, max(len(rows), 1)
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
		}
		return rows[i-first].ID
	}
	topPad := top + 8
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
			a.phoneLibraryTabs(c, created, len(a.saved))
		case len(rows) == 0:
			text := "还没有创建歌单"
			if a.phoneMineTab == 1 {
				text = "还没有收藏歌单"
			}
			ui.Column(c).Height(88).Radius(phoneLibraryRadius).Center().Background(a.pal.hover).Children(func() {
				ui.Text(c, text).FontSize(14).TextColor(a.pal.muted)
			})
		default:
			k := i - first
			a.phoneLibraryRow(c, rows[k], k == 0, k == len(rows)-1, a.phoneMineTab == 1)
		}
	}).Grow(1).TrackScroll(scroll).Padding(topPad, pad, bottom+32, pad).ScrollbarInsets(top, 0, bottom, 0)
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
				a.avatar(c, a.profile.AvatarURL, 48, p.hover)
			} else {
				ui.Box(c).Size(48, 48).Radius(24).Center().Background(p.hover).Children(func() {
					ui.Icon(c, iconUser).Size(22, 22).TextColor(p.muted)
				})
			}
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, name).FontSize(22).FontWeight(800).LetterSpacing(-0.4).SingleLine()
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
		a.phoneGlassButton(c.Key("settings"), iconSettings, "设置", a.openSettings)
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
		b := ui.ButtonBase(c.Key(key)).Grow(1).Basis(0).MinWidth(0).Column().AlignItems(ui.Center).
			Gap(5).Padding(12, 6, 10, 6).Radius(14).Background(p.hover).FocusRing(false).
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
			uid := a.profile.UserID
			d := a.users[uid]
			// Select the 关注的歌手 tab on the listener's profile page.
			tab := 1
			if d != nil && d.podcastsShown && len(d.podcasts) > 0 {
				tab = 2
			}
			a.phoneUserTab = tab
			a.open(route{page: pageUser, id: uid})
		})
		tile("podcasts", iconPodcast, "订阅播客", podcastSub, func() {
			if a.profile == nil {
				a.switchPhoneTab(pagePodcasts)
				return
			}
			uid := a.profile.UserID
			if d := a.users[uid]; d != nil && d.podcastsShown && len(d.podcasts) > 0 {
				a.phoneUserTab = 1
				a.open(route{page: pageUser, id: uid})
				return
			}
			a.switchPhoneTab(pagePodcasts)
		})
	})
}

// phoneLibraryTabs swaps the created and saved playlists with a native
// full-width segmented control, and offers a + button on 创建歌单.
func (a *app) phoneLibraryTabs(c *ui.Context, created, saved int) {
	createdText, savedText := "创建歌单", "收藏歌单"
	if created > 0 {
		createdText = fmt.Sprintf("创建歌单 (%d)", created)
	}
	if saved > 0 {
		savedText = fmt.Sprintf("收藏歌单 (%d)", saved)
	}
	ui.Row(c.Key("mine-tabs")).Padding(6, 0, 10, 0).Gap(10).AlignItems(ui.Center).Children(func() {
		a.phoneSegmented(c.Key("mine-seg"), &a.phoneMineTab, []string{"创建歌单", "收藏歌单"}, createdText, savedText)
		if a.phoneMineTab == 0 {
			a.phoneGlassButton(c.Key("new-playlist"), iconPlus, "新建歌单", func() { a.newPlaylist(nil) })
		}
	})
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
	b := ui.ButtonBase(c.Key(pl.ID)).Height(68).Padding(0, 4, 0, 12).Gap(12).AlignItems(ui.Center).FocusRing(false).
		Radius(top, top, bottom, bottom).Background(p.hover).Label(pl.Name)
	if b.Pressed() {
		b.Background(p.press)
	}
	b.Children(func() {
		a.cover(c, pl.Cover(), 120, 48, 8)
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, pl.Name).FontSize(16).SingleLine()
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
