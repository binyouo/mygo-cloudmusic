package app

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

// Package variables for testability.
var (
	subscribedAlbums = netease.SubscribedAlbums
	playRecord       = netease.PlayRecord
	cloudTracksAPI   = netease.CloudTracks
)

func (a *app) loadSubscribedAlbums() {
	if a.profile == nil || a.savedAlbumsLoading || a.savedAlbumsLoaded {
		return
	}
	a.savedAlbumsLoading, a.savedAlbumsErr = true, ""
	account, revision, fetch := a.accountRevision, a.savedAlbumsRevision, subscribedAlbums
	go func() {
		albums, err := fetch()
		a.post(func() {
			a.finishSubscribedAlbumsLoad(account, revision, albums, err)
		})
	}()
}

func (a *app) finishSubscribedAlbumsLoad(account, revision uint64, albums []netease.AlbumProfile, err error) {
	if a.accountRevision != account {
		return
	}
	a.savedAlbumsLoading = false
	if a.savedAlbumsRevision != revision {
		// A collection change succeeded while this request was in flight.
		a.loadSubscribedAlbums()
		return
	}
	if err != nil {
		a.savedAlbumsErr = "收藏专辑加载失败"
		return
	}
	a.savedAlbums = albums
	a.savedAlbumsLoaded = true
}

func (a *app) updateSubscribedAlbum(album netease.AlbumProfile, subscribed bool) {
	a.savedAlbumsRevision++
	a.savedAlbums = slices.DeleteFunc(a.savedAlbums, func(saved netease.AlbumProfile) bool { return saved.ID == album.ID })
	if subscribed {
		album.Songs = nil
		a.savedAlbums = slices.Insert(a.savedAlbums, 0, album)
	}
}

func (a *app) loadPlayRank(week bool) {
	if a.profile == nil {
		return
	}
	if week {
		if a.playRankWeekLoading || a.playRankWeekLoaded {
			return
		}
		a.playRankWeekLoading, a.playRankWeekErr = true, ""
	} else {
		if a.playRankAllLoading || a.playRankAllLoaded {
			return
		}
		a.playRankAllLoading, a.playRankAllErr = true, ""
	}
	uid, rev, fetch := a.profile.UserID, a.accountRevision, playRecord
	go func() {
		items, err := fetch(uid, week)
		a.post(func() {
			if a.accountRevision != rev {
				return
			}
			if week {
				a.playRankWeekLoading = false
				if err != nil {
					a.playRankWeekErr = "听歌排行加载失败"
					return
				}
				a.playRankWeek = items
				a.playRankWeekLoaded = true
			} else {
				a.playRankAllLoading = false
				if err != nil {
					a.playRankAllErr = "听歌排行加载失败"
					return
				}
				a.playRankAll = items
				a.playRankAllLoaded = true
			}
		})
	}()
}

func (a *app) loadRecentPage() {
	if a.profile == nil || a.recentLoading {
		return
	}
	a.recentLoading, a.recentErr = true, ""
	rev, fetch := a.accountRevision, recentPlays
	go func() {
		plays, err := fetch(100)
		a.post(func() {
			if a.accountRevision != rev {
				return
			}
			a.recentLoading = false
			if err != nil {
				a.recentErr = "最近播放加载失败"
				return
			}
			a.recentList = plays
			a.recentLoaded = true
		})
	}()
}

func (a *app) openCloudPage() {
	// A fresh visit starts at the first page. Back and Forward reuse the list.
	alreadyLoaded := a.cloudLoaded
	a.open(route{page: pageCloud})
	if alreadyLoaded {
		a.loadCloudPage(false)
	}
}

func (a *app) loadCloudPage(more bool) {
	if a.profile == nil || a.cloudLoading {
		return
	}
	if more && !a.cloudMore {
		return
	}
	offset := 0
	if more {
		offset = len(a.cloudTracks)
	}
	a.cloudLoading, a.cloudErr = true, ""
	rev, fetch := a.accountRevision, cloudTracksAPI
	go func() {
		tracks, hasMore, err := fetch(100, offset)
		a.post(func() {
			if a.accountRevision != rev {
				return
			}
			a.cloudLoading = false
			if err != nil {
				a.cloudErr = "音乐云盘加载失败"
				return
			}
			if more {
				a.cloudTracks = append(a.cloudTracks, tracks...)
			} else {
				a.cloudTracks = tracks
			}
			a.cloudMore = hasMore
			a.cloudLoaded = true
		})
	}()
}

// rankPage displays the user's Top 100 listening history, switching cleanly
// between 最近一周 and 所有时间 with minimalist play-count rows (q4-rank-clean).
func (a *app) rankPage(c *ui.Context) {
	p := a.pal
	if a.profile == nil {
		a.centered(c, "登录后查看听歌排行", a.openLogin)
		return
	}
	week := a.playRankTab == 0
	items := a.playRankAll
	loading := a.playRankAllLoading
	errText := a.playRankAllErr
	if week {
		items = a.playRankWeek
		loading = a.playRankWeekLoading
		errText = a.playRankWeekErr
	}
	top, bottom := a.insets(c)
	pad := a.pagePadding()
	scroll := a.ps()
	a.underTop = scroll.Y > 24
	a.underBottom = true

	tracks := make([]netease.Track, len(items))
	for i := range items {
		tracks[i] = items[i].Track
	}
	playFrom := func(idx int) {
		if len(tracks) == 0 {
			return
		}
		a.pl.PlayQueueFrom(tracks, idx, player.QueueSource{})
	}

	n := 1 + max(len(items), 1) + 1
	ls := a.ls()
	ls.Key = func(i int) any {
		switch {
		case i == 0:
			return "rank-head"
		case i == n-1:
			return "rank-foot"
		case len(items) == 0:
			return "rank-empty"
		default:
			return fmt.Sprintf("rank-%d-%d", a.playRankTab, items[i-1].Track.ID)
		}
	}

	ui.List(c.Key("rank-list"), ls, n, func(i int) {
		switch {
		case i == 0:
			ui.Column(c).Gap(12).Padding(0, 0, 12, 0).Children(func() {
				a.startMark(c)
				if a.phone {
					a.heading(c, "听歌排行", "")
					if a.phoneSegmented(c.Key("rank-seg"), &a.playRankTab, []string{"最近一周", "所有时间"}) {
						mygo.Haptics.Selection()
						a.loadPlayRank(a.playRankTab == 0)
					}
				} else {
					a.heading(c, "听歌排行", "")
					ui.Row(c).Gap(8).Children(func() {
						for idx, lbl := range []string{"最近一周", "所有时间"} {
							chosen := a.playRankTab == idx
							btn := a.settingButton(c, fmt.Sprintf("rank-tab-%d", idx), lbl, false)
							if chosen {
								btn.Background(p.accent.Alpha(0.16)).TextColor(p.accent)
							}
							if btn.Clicked() {
								a.playRankTab = idx
								a.loadPlayRank(idx == 0)
							}
						}
					})
				}
			})
		case i == n-1:
			ui.Column(c).Height(8).Children(func() { a.endMark(c) })
		case len(items) == 0:
			msg := "暂无听歌排行记录"
			var retry func()
			if loading {
				msg = "正在加载听歌排行…"
			} else if errText != "" {
				msg = errText
				retry = func() { a.loadPlayRank(week) }
			}
			ui.Column(c).Height(120).Radius(16).Center().Gap(10).Background(p.hover).Children(func() {
				ui.Text(c, msg).FontSize(14).TextColor(p.muted)
				if retry != nil && a.settingButton(c, "rank-retry", "重试", false).Clicked() {
					retry()
				}
			})
		default:
			idx := i - 1
			it := items[idx]
			first := idx == 0
			last := idx == len(items)-1
			var topR, botR float32
			if first {
				topR = 16
			}
			if last {
				botR = 16
			}
			row := ui.ButtonBase(c.Key(it.Track.ID)).Height(62).Padding(0, 12, 0, 8).Gap(10).
				AlignItems(ui.Center).FocusRing(false).Radius(topR, topR, botR, botR).
				Background(p.hover).Label(it.Track.Name).OnClick(func() { playFrom(idx) })
			if row.Pressed() {
				row.Background(p.press)
			}
			row.Children(func() {
				rankColor := p.faint
				if idx < 3 {
					rankColor = p.accent
				}
				ui.Box(c).Width(28).Center().Shrink(0).Children(func() {
					ui.Textf(c, "%d", idx+1).FontSize(14).FontWeight(700).FontFeatures("tnum").TextColor(rankColor).SingleLine()
				})
				a.cover(c.Key("rank-cov"), it.Track.Album.PicURL, 120, 42, 8)
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, it.Track.Name).FontSize(14.5).FontWeight(500).SingleLine()
					sub := it.Track.ArtistNames()
					if it.Track.Album.Name != "" {
						if sub != "" {
							sub += " · " + it.Track.Album.Name
						} else {
							sub = it.Track.Album.Name
						}
					}
					ui.Text(c, sub).FontSize(12).TextColor(p.muted).SingleLine()
				})
				if it.PlayCount > 0 {
					ui.Row(c).Gap(3).AlignItems(ui.Center).Shrink(0).Children(func() {
						ui.Icon(c, iconPlay).Size(10, 10).TextColor(p.faint)
						ui.Textf(c, "%d 次", it.PlayCount).FontSize(12).FontWeight(500).FontFeatures("tnum").TextColor(p.muted).SingleLine()
					})
				}
				if !last {
					ui.Box(c).Absolute().Left(46).Right(0).Bottom(0).Height(0.5).Background(p.hairline).AccessHidden(true)
				}
			})
		}
	}).Grow(1).TrackScroll(scroll).Padding(top+pageGap, pad, bottom+32, pad).ScrollbarInsets(top, 0, bottom, 0)
}

// recentPage shows the signed-in user's recently played songs (最近播放).
func (a *app) recentPage(c *ui.Context) {
	if a.profile == nil {
		a.centered(c, "登录后查看最近播放", a.openLogin)
		return
	}
	if len(a.recentList) == 0 {
		if a.recentLoading {
			a.centered(c, "正在加载最近播放…", nil)
			return
		}
		if a.recentErr != "" {
			a.centered(c, a.recentErr, a.loadRecentPage)
			return
		}
		a.centered(c, "还没有最近播放记录", nil)
		return
	}
	tracks := make([]netease.Track, len(a.recentList))
	for i := range a.recentList {
		tracks[i] = a.recentList[i].Track
	}
	a.trackRows(c, tracks, false, func(c *ui.Context) {
		a.heading(c, "最近播放", fmt.Sprintf("%d 首", len(tracks)))
	})
}

// cloudPage shows the signed-in user's NetEase Cloud Disk songs (音乐云盘).
func (a *app) cloudPage(c *ui.Context) {
	if a.profile == nil {
		a.centered(c, "登录后查看音乐云盘", a.openLogin)
		return
	}
	if len(a.cloudTracks) == 0 {
		if a.cloudLoading {
			a.centered(c, "正在加载音乐云盘…", nil)
			return
		}
		if a.cloudErr != "" {
			a.centered(c, a.cloudErr, func() { a.loadCloudPage(false) })
			return
		}
		a.centered(c, "音乐云盘中还没有歌曲", nil)
		return
	}
	a.trackRows(c, a.cloudTracks, false, func(c *ui.Context) {
		a.heading(c, "音乐云盘", fmt.Sprintf("%d 首", len(a.cloudTracks)))
		if a.cloudMore {
			label := "加载更多"
			if a.cloudLoading {
				label = "正在加载…"
			}
			a.settingButton(c, "cloud-more", label, a.cloudLoading).
				OnClick(func() { a.loadCloudPage(true) }).AlignSelf(ui.Start).Margin(0, 0, 12, 0)
		}
	})
}
