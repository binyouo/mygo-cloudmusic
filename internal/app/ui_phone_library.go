package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The 我的 tab: atmospheric centered profile header (avatar, Lv badge, stats,
// and NetEase 4 quick chips: 最近 · 本地 · 网盘 · 歌手) over a rising rounded
// drawer hosting Liked Songs (with song cover + 心动模式), Listening Rank
// (听歌排行), and NetEase 3-tab collection switching (创建歌单 / 收藏歌单 /
// 收藏专辑) + New Playlist orb. On iOS, PhoneGlassLibraryOverlayView renders
// this exact design natively inside a single 120Hz UIKit UIScrollView.

const phoneLibraryRadius = 16

// phoneLibrary is the 我的 page (Go Metal fallback for macOS preview and tests;
// covered cleanly by the native UIKit PhoneGlassLibraryOverlayView on iOS).
func (a *app) phoneLibrary(c *ui.Context) {
	if a.chromeActive && a.chrome != nil {
		// On iOS, native UIKit PhoneGlassLibraryOverlayView owns the entire 我的
		// surface. Painting only the page background prevents a mismatched Go
		// fallback frame from flashing underneath during push/pop transitions.
		ui.Box(c.Key("library-native-bg")).Fill().Background(a.pal.bg)
		return
	}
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
		} else if a.phoneMineTab == 1 {
			rows = make([]*netease.Playlist, len(a.saved))
			for i := range a.saved {
				rows[i] = &a.saved[i]
			}
		}
	}
	first := 1
	body := 0
	if signedIn {
		first = 2
		if a.phoneMineTab == 2 {
			body = max(len(a.savedAlbums), 1)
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
		case a.phoneMineTab == 2:
			if len(a.savedAlbums) == 0 {
				return "none-albums"
			}
			return fmt.Sprintf("album-%d", a.savedAlbums[i-first].ID)
		case len(rows) == 0:
			return "none"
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
				a.phoneLibraryQuickChips(c)
				if signedIn {
					a.phoneLibraryCoreCard(c, liked)
				}
			})
		case i == n-1:
			ui.Column(c).Height(8).Children(func() { a.endMark(c) })
		case i < first:
			a.phoneLibraryTabs(c, created, len(a.saved), len(a.savedAlbums))
		case a.phoneMineTab == 2:
			if len(a.savedAlbums) == 0 {
				text := "还没有收藏专辑"
				if a.savedAlbumsLoading {
					text = "正在加载收藏专辑…"
				}
				ui.Column(c).Height(88).Radius(phoneLibraryRadius).Center().Background(a.pal.hover).Children(func() {
					ui.Text(c, text).FontSize(14).TextColor(a.pal.muted)
				})
			} else {
				k := i - first
				a.phoneLibraryAlbumRow(c, &a.savedAlbums[k], k == 0, k == len(a.savedAlbums)-1)
			}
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

func (a *app) phoneLibraryHeader(c *ui.Context) {
	p := a.pal
	name, sub, label := "立即登录", "登录后同步歌单、喜欢与听歌排行", "登录网易云音乐"
	level := 0
	if a.profile != nil {
		name, label = a.profile.Nickname, a.profile.Nickname
		sub = "查看个人主页"
		if d := a.users[a.profile.UserID]; d != nil && d.user != nil {
			level = d.user.Level
			sub = fmt.Sprintf("%s 关注 · %s 粉丝", count(d.user.Follows), count(d.user.Followeds))
			if d.user.ListenSongs > 0 {
				sub += fmt.Sprintf(" · 累计听歌 %s 首", count(d.user.ListenSongs))
			}
		}
	}
	ui.Column(c.Key("library-head")).AlignItems(ui.Center).Gap(6).Padding(8, 0, 4, 0).Children(func() {
		if !a.chromeActive {
			ui.Row(c).Width(100).AlignSelf(ui.Start).Children(func() {
				a.phoneGlassButton(c.Key("settings"), iconSettings, "设置", a.openSettings)
			})
		}
		prof := ui.ButtonBase(c.Key("profile")).Column().AlignItems(ui.Center).Gap(6).
			Radius(14).FocusRing(false).Label(label)
		phonePressScale(c, prof, 0.98)
		prof.Children(func() {
			if a.profile != nil {
				userTarget := route{page: pageUser, id: a.profile.UserID}
				av := ui.Box(c.Key("prof-av")).Size(64, 64).Radius(32).Shrink(0)
				a.phoneNavArt(av, userTarget)
				av.Children(func() {
					a.avatar(c, a.profile.AvatarURL, 64, p.hover)
				})
			} else {
				ui.Box(c).Size(64, 64).Radius(32).Center().Background(p.hover).Children(func() {
					ui.Icon(c, iconUser).Size(26, 26).TextColor(p.muted)
				})
			}
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				nameTxt := ui.Text(c.Key("prof-name"), name).FontSize(21).FontWeight(700).SingleLine()
				if a.profile != nil {
					a.phoneNavTitle(nameTxt, route{page: pageUser, id: a.profile.UserID})
				}
				if level > 0 {
					ui.Box(c).Height(19).PaddingX(7).Radius(9.5).Center().Background(p.hover).Border(0.5, p.hairline).Children(func() {
						ui.Textf(c, "Lv.%d", level).FontSize(11).FontWeight(600).FontFeatures("tnum").SingleLine()
					})
				}
			})
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				ui.Text(c, sub).FontSize(12.5).TextColor(p.muted).SingleLine()
				ui.Icon(c, iconForward).Size(11, 11).TextColor(p.faint)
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
	})
}

// phoneLibraryQuickChips displays NetEase's 4 quick shortcuts in order: 最近 · 本地 · 网盘 · 歌手.
func (a *app) phoneLibraryQuickChips(c *ui.Context) {
	p := a.pal
	chip := func(key string, icon *ui.SVG, title, accessLabel string, run func()) {
		b := ui.ButtonBase(c.Key(key)).Grow(1).Basis(0).MinWidth(0).Height(36).Radius(18).
			Center().Gap(5).Background(p.hover).Border(0.5, p.hairline).FocusRing(false).
			Label(accessLabel).OnClick(run)
		if b.Pressed() {
			b.Background(p.press)
		}
		phonePressScale(c, b, 0.95)
		b.Children(func() {
			ui.Icon(c, icon).Size(14, 14).TextColor(p.text)
			ui.Text(c, title).FontSize(12.5).FontWeight(500).SingleLine()
		})
	}
	ui.Row(c.Key("quick-chips")).Gap(7).Children(func() {
		chip("recent", iconClock, "最近", "最近播放", func() { a.open(route{page: pageRecent}) })
		chip("local", iconFolder, "本地", "本地音乐", func() { a.open(route{page: pageLocal}) })
		chip("cloud", iconCloud, "网盘", "音乐云盘", a.openCloudPage)
		chip("artists", iconUsers, "歌手", "关注歌手", func() {
			if a.profile == nil {
				a.openLogin()
				return
			}
			a.phoneUserTab = 2
			a.open(route{page: pageUser, id: a.profile.UserID})
		})
	})
}

// phoneLibraryCoreCard pairs 我喜欢的音乐 (with song cover + 心动模式) and 听歌排行.
func (a *app) phoneLibraryCoreCard(c *ui.Context, liked *netease.Playlist) {
	p := a.pal
	ui.Column(c.Key("core-card")).Radius(phoneLibraryRadius).Background(p.hover).Border(0.5, p.hairline).Clip().Children(func() {
		if liked != nil {
			target := route{page: pagePlaylist, id: liked.ID}
			row := ui.ButtonBase(c.Key("liked-row")).Height(68).Padding(0, 12, 0, 12).Gap(12).
				AlignItems(ui.Center).FocusRing(false).Label("我喜欢的音乐").OnClick(func() { a.open(target) })
			if row.Pressed() {
				row.Background(p.press)
			}
			row.Children(func() {
				cov := liked.Cover()
				ui.Box(c).Size(48, 48).Radius(10).Center().Background(p.accent).Clip().Children(func() {
					if cov != "" {
						a.coverFill(c, cov, 200, 10)
						ui.Box(c).Absolute().Fill().Background(ui.RGBA(0, 0, 0, 0.24)).AccessHidden(true)
					}
					ui.Icon(c, iconHeartFill).Size(20, 20).TextColor(white)
				})
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, "我喜欢的音乐").FontSize(15.5).FontWeight(600).SingleLine()
					ui.Textf(c, "%d 首", liked.TrackCount).FontSize(12.5).FontFeatures("tnum").TextColor(p.muted).SingleLine()
				})
				_, label, run := a.heartModeAction()
				hm := ui.ButtonBase(c.Key("heart-mode")).Height(32).PaddingX(11).Radius(16).
					Center().Gap(5).Background(p.accent.Alpha(0.16)).Border(0.5, p.accent.Alpha(0.28)).
					TextColor(p.accent).Label(label).OnClick(run)
				hm.Children(func() {
					ui.Icon(c, iconHeartFill).Size(12, 12)
					ui.Text(c, label).FontSize(12.5).FontWeight(600).SingleLine()
				})
			})
			ui.Box(c).Margin(0, 12, 0, 72).Height(0.5).Background(p.hairline).AccessHidden(true)
		}
		rankSub := "查看最近一周与所有时间"
		if a.profile != nil {
			if d := a.users[a.profile.UserID]; d != nil && d.user != nil && d.user.ListenSongs > 0 {
				rankSub = fmt.Sprintf("累计听歌 %s 首", count(d.user.ListenSongs))
			}
		}
		rank := ui.ButtonBase(c.Key("rank-row")).Height(68).Padding(0, 12, 0, 12).Gap(12).
			AlignItems(ui.Center).FocusRing(false).Label("听歌排行").OnClick(func() { a.open(route{page: pageRank}) })
		if rank.Pressed() {
			rank.Background(p.press)
		}
		rank.Children(func() {
			ui.Box(c).Size(48, 48).Radius(10).Center().Background(p.accent.Alpha(0.14)).Children(func() {
				ui.Icon(c, iconCharts).Size(20, 20).TextColor(p.accent)
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, "听歌排行").FontSize(15.5).FontWeight(600).SingleLine()
				ui.Text(c, rankSub).FontSize(12.5).FontFeatures("tnum").TextColor(p.muted).SingleLine()
			})
			ui.Icon(c, iconForward).Size(12, 12).TextColor(p.faint)
		})
	})
}

// phoneLibraryTabs renders NetEase's 3-tab underline bar (创建歌单 / 收藏歌单 / 收藏专辑)
// with a single New Playlist orb on the right (hidden on 收藏专辑).
func (a *app) phoneLibraryTabs(c *ui.Context, created, saved, albums int) {
	p := a.pal
	tabs := []struct {
		label string
		count int
	}{
		{"创建歌单", created},
		{"收藏歌单", saved},
		{"收藏专辑", albums},
	}
	ui.Row(c.Key("mine-tabs")).Height(44).Padding(4, 0, 4, 0).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Grow(1).MinWidth(0).Gap(16).AlignItems(ui.Center).Children(func() {
			for idx, tab := range tabs {
				i := idx
				selected := a.phoneMineTab == i
				btn := ui.ButtonBase(c.Key(fmt.Sprintf("mine-tab-%d", i))).Height(36).Column().
					AlignItems(ui.Center).Justify(ui.Center).Gap(3).FocusRing(false).Label(tab.label).
					OnClick(func() {
						a.phoneMineTab = i
						mygo.Haptics.Selection()
						if i == 2 {
							a.loadSubscribedAlbums()
						}
					})
				btn.Children(func() {
					ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
						col := p.muted
						weight := 500
						size := float32(14.5)
						if selected {
							col = p.text
							weight = 700
							size = 15.5
						}
						ui.Text(c, tab.label).FontSize(size).FontWeight(weight).TextColor(col).SingleLine()
						if tab.count > 0 {
							ui.Textf(c, "%d", tab.count).FontSize(11.5).FontFeatures("tnum").TextColor(p.faint).SingleLine()
						}
					})
					barCol := ui.Color{}
					if selected {
						barCol = p.accent
					}
					ui.Box(c).Size(20, 3).Radius(1.5).Background(barCol).AccessHidden(true)
				})
			}
		})
		if a.phoneMineTab != 2 {
			a.phoneInFlowOrbButton(c.Key("new-playlist"), iconPlus, "新建歌单", func() {
				mygo.Haptics.Light()
				a.newPlaylist(nil)
			})
		}
	})
}

func (a *app) phoneLibraryAlbumRow(c *ui.Context, al *netease.AlbumProfile, first, last bool) {
	p := a.pal
	var top, bottom float32
	if first {
		top = phoneLibraryRadius
	}
	if last {
		bottom = phoneLibraryRadius
	}
	target := route{page: pageAlbum, id: al.ID}
	b := ui.ButtonBase(c.Key(al.ID)).Height(68).Padding(0, 12, 0, 12).Gap(12).AlignItems(ui.Center).FocusRing(false).
		Radius(top, top, bottom, bottom).Background(p.hover).Label(al.Name)
	if b.Pressed() {
		b.Background(p.press)
	}
	b.Children(func() {
		cov := a.cover(c.Key("alb-cov"), al.PicURL, 120, 48, 8)
		a.phoneNavArt(cov, target)
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			title := ui.Text(c.Key("alb-title"), al.Name).FontSize(16).SingleLine()
			a.phoneNavTitle(title, target)
			sub := al.ArtistNames()
			if al.Size > 0 {
				if sub != "" {
					sub += fmt.Sprintf(" · %d 首", al.Size)
				} else {
					sub = fmt.Sprintf("%d 首", al.Size)
				}
			}
			if al.PublishTime > 0 {
				year := time.UnixMilli(al.PublishTime).Format("2006")
				if sub != "" {
					sub += " · " + year
				} else {
					sub = year
				}
			}
			ui.Text(c, sub).FontSize(13).FontFeatures("tnum").TextColor(p.muted).SingleLine()
		})
		ui.Icon(c, iconForward).Size(12, 12).TextColor(p.faint)
		if !last {
			ui.Box(c).Absolute().Left(72).Right(0).Bottom(0).Height(0.5).Background(p.hairline).AccessHidden(true)
		}
	})
	if b.Clicked() {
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
			n := a.playlistTrackCount(pl)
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
