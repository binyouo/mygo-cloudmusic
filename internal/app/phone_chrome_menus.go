package app

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/phonechrome"
	"netease-music-mygo/internal/player"
)

// sharePhoneText presents the native iOS share sheet when running with
// phonechrome, falling back to mygo.Share / clipboard elsewhere.
func (a *app) sharePhoneText(text string, anchor ui.Rect) {
	if text == "" {
		return
	}
	if a.chromeActive && a.chrome != nil {
		a.chrome.ShareText(text, toChromeRect(anchor))
		return
	}
	go func() {
		if err := startShareSheet(mygo.ShareOptions{Text: text}); err != nil {
			_ = copyText(text)
		}
	}()
}

// buildNowPlayingMenu constructs the native iOS 26 UIMenu attached directly to
// Now Playing's circular ••• glass orb.
func (a *app) buildNowPlayingMenu(tr *netease.Track) *phonechrome.MenuSpec {
	if tr == nil {
		return nil
	}
	var groups []phonechrome.MenuItem

	// Group 1: Primary track actions (Like, Add to Playlist, Play Next, Download)
	var primary []phonechrome.MenuItem
	{
		likeTitle, likeSym := "喜欢", "heart"
		if tr.ProgramID != 0 {
			likeTitle = "喜欢节目"
		}
		if a.isLiked(tr) {
			likeTitle, likeSym = "取消喜欢", "heart.fill"
			if tr.ProgramID != 0 {
				likeTitle = "取消喜欢节目"
			}
		}
		primary = append(primary, phonechrome.MenuItem{
			ID: "np:like", Title: likeTitle, Symbol: likeSym,
		})
	}
	if tr.ProgramID == 0 && a.profile != nil {
		var plItems []phonechrome.MenuItem
		plItems = append(plItems, phonechrome.MenuItem{
			ID: "np:add:new", Title: "新建歌单…", Symbol: "plus.circle",
		})
		for i := range a.mine {
			pl := &a.mine[i]
			if pl.SpecialType == 5 {
				continue
			}
			plItems = append(plItems, phonechrome.MenuItem{
				ID:     fmt.Sprintf("np:add:%d", pl.ID),
				Title:  pl.Name,
				Symbol: "music.note.list",
			})
		}
		primary = append(primary, phonechrome.MenuItem{
			Title: "添加到歌单", Symbol: "text.badge.plus", Children: plItems,
		})
	}
	if tr.ProgramID == 0 || tr.ID != 0 {
		primary = append(primary, phonechrome.MenuItem{
			ID: "np:play_next", Title: "下一首播放", Symbol: "text.line.first.and.arrowtriangle.forward",
		})
	}
	if a.canDownload(tr) {
		dlTitle := "下载"
		busy := a.phoneDownloading()
		if busy {
			dlTitle = "正在下载…"
		}
		primary = append(primary, phonechrome.MenuItem{
			ID: "np:download", Title: dlTitle, Symbol: "arrow.down.circle", Disabled: busy,
		})
	}
	if len(primary) > 0 {
		groups = append(groups, phonechrome.MenuItem{Inline: true, Children: primary})
	}

	// Group 2: Navigation (Program notes, Artists, Album / Podcast)
	var nav []phonechrome.MenuItem
	if tr.ProgramID != 0 {
		nav = append(nav, phonechrome.MenuItem{
			ID: "np:program", Title: "节目简介", Symbol: "doc.text",
		})
		if tr.PodcastID != 0 {
			nav = append(nav, phonechrome.MenuItem{
				ID: "np:podcast", Title: "查看播客", Symbol: "dot.radiowaves.left.and.right",
			})
		}
	} else {
		var artists []netease.Artist
		for _, ar := range tr.Artists {
			if ar.ID != 0 {
				artists = append(artists, ar)
			}
		}
		if len(artists) == 1 {
			nav = append(nav, phonechrome.MenuItem{
				ID:     fmt.Sprintf("np:artist:%d", artists[0].ID),
				Title:  "查看歌手：" + artists[0].Name,
				Symbol: "person.crop.circle",
			})
		} else if len(artists) > 1 {
			var kids []phonechrome.MenuItem
			for _, ar := range artists {
				kids = append(kids, phonechrome.MenuItem{
					ID:     fmt.Sprintf("np:artist:%d", ar.ID),
					Title:  ar.Name,
					Symbol: "person.crop.circle",
				})
			}
			nav = append(nav, phonechrome.MenuItem{
				Title: "查看歌手", Symbol: "person.2", Children: kids,
			})
		}
		if tr.Album.ID != 0 {
			title := "查看专辑"
			if tr.Album.Name != "" {
				title = "查看专辑：" + tr.Album.Name
			}
			nav = append(nav, phonechrome.MenuItem{
				ID: "np:album", Title: title, Symbol: "square.stack",
			})
		}
		if tr.LocalPath != "" {
			nav = append(nav, phonechrome.MenuItem{
				ID:       "np:import_lyrics",
				Title:    "导入歌词…",
				Symbol:   "doc.text.magnifyingglass",
				Disabled: a.localPicking || a.localImporting,
			})
		}
	}
	if len(nav) > 0 {
		groups = append(groups, phonechrome.MenuItem{Inline: true, Children: nav})
	}

	// Group 3: Playback Display settings submenu (with live native checkmarks!)
	groups = append(groups, phonechrome.MenuItem{
		Inline: true,
		Children: []phonechrome.MenuItem{
			a.buildDisplaySubmenu(tr.ProgramID == 0),
		},
	})

	// Group 4: Share & Copy
	var shareItems []phonechrome.MenuItem
	if tr.LocalPath == "" {
		shareItems = append(shareItems, phonechrome.MenuItem{
			ID: "np:share", Title: "分享…", Symbol: "square.and.arrow.up",
		})
	}
	var copyKids []phonechrome.MenuItem
	if tr.ProgramID != 0 {
		copyKids = append(copyKids,
			phonechrome.MenuItem{ID: "np:copy_name", Title: "复制节目名", Symbol: "doc.on.doc"},
			phonechrome.MenuItem{ID: "np:copy_link", Title: "复制链接", Symbol: "link"},
		)
	} else {
		copyKids = append(copyKids,
			phonechrome.MenuItem{ID: "np:copy_name", Title: "复制歌名", Symbol: "doc.on.doc"},
			phonechrome.MenuItem{ID: "np:copy_full", Title: "复制歌名和歌手", Symbol: "doc.on.doc"},
		)
		if tr.LocalPath != "" {
			copyKids = append(copyKids, phonechrome.MenuItem{ID: "np:copy_path", Title: "复制文件路径", Symbol: "folder"})
		} else {
			copyKids = append(copyKids, phonechrome.MenuItem{ID: "np:copy_link", Title: "复制链接", Symbol: "link"})
		}
	}
	shareItems = append(shareItems, phonechrome.MenuItem{
		Title: "复制", Symbol: "doc.on.doc", Children: copyKids,
	})
	groups = append(groups, phonechrome.MenuItem{Inline: true, Children: shareItems})

	return &phonechrome.MenuSpec{
		Items: groups,
	}
}

func (a *app) buildDisplaySubmenu(song bool) phonechrome.MenuItem {
	var groups []phonechrome.MenuItem
	if song {
		mode := a.lyricsPaneChosen()
		groups = append(groups, phonechrome.MenuItem{
			Inline: true,
			Children: []phonechrome.MenuItem{
				{ID: "np:disp:lyrics", Title: "滚动歌词", Symbol: "quote.bubble", Checked: mode == paneLyrics},
				{ID: "np:disp:stage", Title: "律动", Symbol: "waveform", Checked: mode == paneStage},
			},
		})
		if mode == paneStage {
			var styleItems []phonechrome.MenuItem
			for _, s := range stageStyles {
				styleItems = append(styleItems, phonechrome.MenuItem{
					ID:      "np:disp:stage_style:" + s.id,
					Title:   s.label,
					Checked: a.settings.StageStyle == s.id,
				})
			}
			styleItems = append(styleItems, phonechrome.MenuItem{
				ID:      "np:disp:sparks",
				Title:   "火花",
				Checked: a.settings.StageSparks,
			})
			groups = append(groups, phonechrome.MenuItem{Inline: true, Children: styleItems})
		} else {
			groups = append(groups, phonechrome.MenuItem{
				Inline: true,
				Children: []phonechrome.MenuItem{
					{ID: "np:disp:blur", Title: "歌词模糊", Checked: a.settings.LyricsBlur},
				},
			})
		}
	}
	groups = append(groups, phonechrome.MenuItem{
		Inline: true,
		Children: []phonechrome.MenuItem{
			{ID: "np:disp:transition", Title: "封面过渡", Checked: a.settings.CoverTransition},
			{ID: "np:disp:smoke", Title: "进度条烟雾", Checked: a.settings.Smoke},
			{ID: "np:disp:backdrop", Title: "动态背景", Checked: a.settings.phoneBackdropMotion()},
		},
	})
	return phonechrome.MenuItem{
		Title:    "播放显示",
		Symbol:   "slider.horizontal.3",
		Children: groups,
	}
}

// buildTopBarMenu constructs the native iOS 26 UIMenu attached directly to
// the top navigation bar's ••• button on Playlist, Album, and Podcast pages.
func (a *app) buildTopBarMenu() (rightKind string, menu *phonechrome.MenuSpec) {
	switch a.route.page {
	case pagePlaylist:
		pl := a.playlists[a.route.id]
		if pl == nil {
			return "", nil
		}
		return "playlist_manage", a.buildPlaylistPageMenu(pl)
	case pageAlbum:
		d := a.albums[a.route.id]
		if d == nil || d.album == nil {
			return "", nil
		}
		return "page_more", a.buildAlbumPageMenu(d)
	case pagePodcast:
		d := a.podcasts[a.route.id]
		if d == nil || d.podcast == nil {
			return "", nil
		}
		return "page_more", a.buildPodcastPageMenu(d)
	}
	return "", nil
}

func (a *app) buildPlaylistPageMenu(pl *netease.Playlist) *phonechrome.MenuSpec {
	mine := a.editable(pl.ID) != nil
	savable := a.savable(pl)
	saved := savable && a.isSaved(pl)
	canSort := a.canSortPlaylist(pl)

	var groups []phonechrome.MenuItem

	// Play actions
	if len(pl.Tracks) > 0 {
		groups = append(groups, phonechrome.MenuItem{
			Inline: true,
			Children: []phonechrome.MenuItem{
				{ID: "pl:play_all", Title: "播放全部", Symbol: "play.fill"},
				{ID: "pl:shuffle", Title: "随机播放", Symbol: "shuffle"},
			},
		})
	}

	// Manage / Info actions
	var mid []phonechrome.MenuItem
	if savable {
		if saved {
			mid = append(mid, phonechrome.MenuItem{ID: "pl:toggle_save", Title: "已收藏歌单", Symbol: "checkmark.circle.fill", Checked: true})
		} else {
			mid = append(mid, phonechrome.MenuItem{ID: "pl:toggle_save", Title: "收藏歌单", Symbol: "plus.circle"})
		}
	}
	if canSort {
		mid = append(mid, phonechrome.MenuItem{ID: "pl:sort", Title: "排序歌单", Symbol: "arrow.up.arrow.down"})
	}
	if mine {
		mid = append(mid, phonechrome.MenuItem{ID: "pl:rename", Title: "重命名…", Symbol: "pencil"})
	}
	if strings.TrimSpace(pl.Description) != "" {
		mid = append(mid, phonechrome.MenuItem{ID: "pl:desc", Title: "歌单简介", Symbol: "info.circle"})
	}
	if pl.Creator.UserID != 0 && pl.Creator.Nickname != "" {
		mid = append(mid, phonechrome.MenuItem{ID: "pl:creator", Title: "查看创建者：" + pl.Creator.Nickname, Symbol: "person.crop.circle"})
	}
	if len(mid) > 0 {
		groups = append(groups, phonechrome.MenuItem{Inline: true, Children: mid})
	}

	// Share / Copy
	groups = append(groups, phonechrome.MenuItem{
		Inline: true,
		Children: []phonechrome.MenuItem{
			{ID: "pl:share", Title: "分享歌单…", Symbol: "square.and.arrow.up"},
			{ID: "pl:copy_link", Title: "复制链接", Symbol: "link"},
		},
	})

	// Destructive actions
	if mine {
		groups = append(groups, phonechrome.MenuItem{
			Inline: true,
			Children: []phonechrome.MenuItem{
				{ID: "pl:delete", Title: "删除歌单…", Symbol: "trash", Destructive: true},
			},
		})
	} else if saved {
		groups = append(groups, phonechrome.MenuItem{
			Inline: true,
			Children: []phonechrome.MenuItem{
				{ID: "pl:toggle_save", Title: "取消收藏", Symbol: "trash", Destructive: true},
			},
		})
	}

	return &phonechrome.MenuSpec{Items: groups}
}

func (a *app) buildAlbumPageMenu(d *albumData) *phonechrome.MenuSpec {
	al := d.album
	var groups []phonechrome.MenuItem

	if len(al.Songs) > 0 {
		groups = append(groups, phonechrome.MenuItem{
			Inline: true,
			Children: []phonechrome.MenuItem{
				{ID: "al:play_all", Title: "播放全部", Symbol: "play.fill"},
				{ID: "al:shuffle", Title: "随机播放", Symbol: "shuffle"},
			},
		})
	}

	var mid []phonechrome.MenuItem
	subTitle, subSym := "收藏专辑", "plus.circle"
	if d.activity != nil && d.activity.IsSub {
		subTitle, subSym = "取消收藏专辑", "checkmark.circle.fill"
	}
	mid = append(mid, phonechrome.MenuItem{
		ID:       "al:toggle_save",
		Title:    subTitle,
		Symbol:   subSym,
		Disabled: d.subscribing || (a.profile != nil && (d.activity == nil || d.activityLoading)),
	})
	mid = append(mid, phonechrome.MenuItem{ID: "al:comments", Title: "查看专辑评论", Symbol: "bubble.left"})
	if len(al.Artists) > 0 && al.Artists[0].ID != 0 {
		mid = append(mid, phonechrome.MenuItem{ID: "al:artist", Title: "查看歌手：" + al.Artists[0].Name, Symbol: "person.crop.circle"})
	}
	if strings.TrimSpace(al.Description) != "" {
		mid = append(mid, phonechrome.MenuItem{ID: "al:desc", Title: "专辑简介", Symbol: "info.circle"})
	}
	groups = append(groups, phonechrome.MenuItem{Inline: true, Children: mid})

	groups = append(groups, phonechrome.MenuItem{
		Inline: true,
		Children: []phonechrome.MenuItem{
			{ID: "al:share", Title: "分享专辑…", Symbol: "square.and.arrow.up"},
			{ID: "al:copy_link", Title: "复制链接", Symbol: "link"},
		},
	})
	return &phonechrome.MenuSpec{Items: groups}
}

func (a *app) buildPodcastPageMenu(d *podcastData) *phonechrome.MenuSpec {
	pod := d.podcast
	var groups []phonechrome.MenuItem

	var mid []phonechrome.MenuItem
	subTitle, subSym := "订阅播客", "plus.circle"
	if pod.Subed {
		subTitle, subSym = "取消订阅", "checkmark.circle.fill"
	}
	mid = append(mid, phonechrome.MenuItem{
		ID:       "pod:toggle_sub",
		Title:    subTitle,
		Symbol:   subSym,
		Disabled: d.subscribing,
	})
	if strings.TrimSpace(pod.Description) != "" {
		mid = append(mid, phonechrome.MenuItem{ID: "pod:desc", Title: "播客简介", Symbol: "info.circle"})
	}
	if pod.DJ.UserID != 0 && pod.DJ.Nickname != "" {
		mid = append(mid, phonechrome.MenuItem{ID: "pod:creator", Title: "查看主播：" + pod.DJ.Nickname, Symbol: "person.crop.circle"})
	}
	groups = append(groups, phonechrome.MenuItem{Inline: true, Children: mid})

	groups = append(groups, phonechrome.MenuItem{
		Inline: true,
		Children: []phonechrome.MenuItem{
			{ID: "pod:share", Title: "分享播客…", Symbol: "square.and.arrow.up"},
			{ID: "pod:copy_link", Title: "复制链接", Symbol: "link"},
		},
	})
	return &phonechrome.MenuSpec{Items: groups}
}

// presentNativeTrackMenu opens a native iOS 26 Liquid Glass anchored menu for a
// song or episode row's ••• button, keeping top/bottom chrome visible.
func (a *app) presentNativeTrackMenu(tr *netease.Track, pid int64, anchor ui.Rect) bool {
	if !a.chromeActive || a.chrome == nil || tr == nil {
		return false
	}
	trackCopy := *tr
	handlers := map[string]func(){}
	nextID := 0
	reg := func(fn func()) string {
		nextID++
		id := fmt.Sprintf("dyn:tr:%d", nextID)
		handlers[id] = fn
		return id
	}

	var groups []phonechrome.MenuItem

	// Group 1: Play Next, Like/Unlike, Add to Playlist, Download
	var primary []phonechrome.MenuItem
	if trackCopy.ProgramID == 0 || trackCopy.ID != 0 {
		primary = append(primary, phonechrome.MenuItem{
			ID:     reg(func() { a.pl.PlayNext(trackCopy); a.toast = "已添加到下一首播放" }),
			Title:  "下一首播放",
			Symbol: "text.line.first.and.arrowtriangle.forward",
		})
	}
	{
		liked := a.isLiked(&trackCopy)
		likeTitle, likeSym := "喜欢", "heart"
		if trackCopy.ProgramID != 0 {
			likeTitle = "喜欢节目"
		}
		if liked {
			likeTitle, likeSym = "取消喜欢", "heart.fill"
			if trackCopy.ProgramID != 0 {
				likeTitle = "取消喜欢节目"
			}
		}
		primary = append(primary, phonechrome.MenuItem{
			ID:     reg(func() { a.toggleLike(&trackCopy) }),
			Title:  likeTitle,
			Symbol: likeSym,
		})
	}
	if trackCopy.ProgramID == 0 && a.profile != nil {
		var plKids []phonechrome.MenuItem
		plKids = append(plKids, phonechrome.MenuItem{
			ID:     reg(func() { a.newPlaylist(&trackCopy) }),
			Title:  "新建歌单…",
			Symbol: "plus.circle",
		})
		for i := range a.mine {
			pl := a.mine[i]
			if pl.SpecialType == 5 {
				continue
			}
			plKids = append(plKids, phonechrome.MenuItem{
				ID:     reg(func() { a.addTo(pl.ID, &trackCopy) }),
				Title:  pl.Name,
				Symbol: "music.note.list",
			})
		}
		primary = append(primary, phonechrome.MenuItem{
			Title: "添加到歌单", Symbol: "text.badge.plus", Children: plKids,
		})
	}
	if a.canDownload(&trackCopy) {
		dlTitle := "下载"
		busy := a.phoneDownloading()
		if busy {
			dlTitle = "正在下载…"
		}
		primary = append(primary, phonechrome.MenuItem{
			ID:       reg(func() { a.download(trackCopy) }),
			Title:    dlTitle,
			Symbol:   "arrow.down.circle",
			Disabled: busy,
		})
	}
	groups = append(groups, phonechrome.MenuItem{Inline: true, Children: primary})

	// Group 2: Comments, Program notes, Artists, Album / Podcast
	var nav []phonechrome.MenuItem
	if trackCopy.LocalPath == "" {
		nav = append(nav, phonechrome.MenuItem{
			ID:     reg(func() { a.openTrackComments(&trackCopy) }),
			Title:  "查看评论",
			Symbol: "bubble.left",
		})
	}
	if trackCopy.ProgramID != 0 {
		nav = append(nav, phonechrome.MenuItem{
			ID:     reg(func() { a.openPhoneProgramFrom(&trackCopy, anchor, 14) }),
			Title:  "节目简介",
			Symbol: "doc.text",
		})
		if trackCopy.PodcastID != 0 {
			nav = append(nav, phonechrome.MenuItem{
				ID:     reg(func() { a.openPage(route{page: pagePodcast, id: trackCopy.PodcastID}) }),
				Title:  "查看播客",
				Symbol: "dot.radiowaves.left.and.right",
			})
		}
	} else {
		var artists []netease.Artist
		for _, ar := range trackCopy.Artists {
			if ar.ID != 0 {
				artists = append(artists, ar)
			}
		}
		if len(artists) == 1 {
			aid := artists[0].ID
			nav = append(nav, phonechrome.MenuItem{
				ID:     reg(func() { a.openArtist(aid) }),
				Title:  "查看歌手：" + artists[0].Name,
				Symbol: "person.crop.circle",
			})
		} else if len(artists) > 1 {
			var kids []phonechrome.MenuItem
			for _, ar := range artists {
				aid := ar.ID
				kids = append(kids, phonechrome.MenuItem{
					ID:     reg(func() { a.openArtist(aid) }),
					Title:  ar.Name,
					Symbol: "person.crop.circle",
				})
			}
			nav = append(nav, phonechrome.MenuItem{Title: "查看歌手", Symbol: "person.2", Children: kids})
		}
		if trackCopy.Album.ID != 0 {
			alID := trackCopy.Album.ID
			nav = append(nav, phonechrome.MenuItem{
				ID:     reg(func() { a.openPage(route{page: pageAlbum, id: alID}) }),
				Title:  "查看专辑",
				Symbol: "square.stack",
			})
		}
		if trackCopy.LocalPath != "" {
			nav = append(nav, phonechrome.MenuItem{
				ID:       reg(func() { a.chooseLocalFiles(trackCopy.ID) }),
				Title:    "导入歌词…",
				Symbol:   "doc.text.magnifyingglass",
				Disabled: a.localPicking || a.localImporting,
			})
		}
	}
	if len(nav) > 0 {
		groups = append(groups, phonechrome.MenuItem{Inline: true, Children: nav})
	}

	// Group 3: Share & Copy
	var shareItems []phonechrome.MenuItem
	if trackCopy.LocalPath == "" {
		shareItems = append(shareItems, phonechrome.MenuItem{
			ID:     reg(func() { a.sharePhoneText(trackCopy.URL(), anchor) }),
			Title:  "分享…",
			Symbol: "square.and.arrow.up",
		})
	}
	var copyKids []phonechrome.MenuItem
	if trackCopy.ProgramID != 0 {
		copyKids = append(copyKids,
			phonechrome.MenuItem{ID: reg(func() { _ = copyText(trackCopy.Name); a.toast = "已复制节目名" }), Title: "复制节目名", Symbol: "doc.on.doc"},
			phonechrome.MenuItem{ID: reg(func() { _ = copyText(trackCopy.URL()); a.toast = "已复制链接" }), Title: "复制链接", Symbol: "link"},
		)
	} else {
		copyKids = append(copyKids,
			phonechrome.MenuItem{ID: reg(func() { _ = copyText(trackCopy.Name); a.toast = "已复制歌名" }), Title: "复制歌名", Symbol: "doc.on.doc"},
			phonechrome.MenuItem{ID: reg(func() {
				_ = copyText(trackCopy.Name + " - " + trackCopy.ArtistNames())
				a.toast = "已复制歌名和歌手"
			}), Title: "复制歌名和歌手", Symbol: "doc.on.doc"},
		)
		if trackCopy.LocalPath != "" {
			copyKids = append(copyKids, phonechrome.MenuItem{ID: reg(func() { _ = copyText(trackCopy.LocalPath); a.toast = "已复制文件路径" }), Title: "复制文件路径", Symbol: "folder"})
		} else {
			copyKids = append(copyKids, phonechrome.MenuItem{ID: reg(func() { _ = copyText(trackCopy.URL()); a.toast = "已复制链接" }), Title: "复制链接", Symbol: "link"})
		}
	}
	shareItems = append(shareItems, phonechrome.MenuItem{Title: "复制", Symbol: "doc.on.doc", Children: copyKids})
	groups = append(groups, phonechrome.MenuItem{Inline: true, Children: shareItems})

	// Group 4: Destructive removal from the library or an editable playlist
	if trackCopy.LocalPath != "" {
		groups = append(groups, phonechrome.MenuItem{
			Inline: true,
			Children: []phonechrome.MenuItem{
				{
					ID:          reg(func() { a.removeLocalTrack(trackCopy) }),
					Title:       "从本地音乐移除",
					Symbol:      "trash",
					Destructive: true,
					Disabled:    a.localImporting,
				},
			},
		})
	}
	if trackCopy.ProgramID == 0 && a.profile != nil && a.editable(pid) != nil {
		groups = append(groups, phonechrome.MenuItem{
			Inline: true,
			Children: []phonechrome.MenuItem{
				{
					ID:          reg(func() { a.removeFrom(pid, &trackCopy) }),
					Title:       "从歌单中移除",
					Symbol:      "trash",
					Destructive: true,
				},
			},
		})
	}

	a.chromeMenuActions = handlers
	cover := ""
	if trackCopy.Album.PicURL != "" {
		cover = netease.Sized(trackCopy.Album.PicURL, 160)
	}
	a.chrome.PresentMenu(toChromeRect(anchor), phonechrome.MenuSpec{
		Title:    trackCopy.Name,
		Subtitle: trackCopy.ArtistNames(),
		CoverURL: cover,
		Items:    groups,
	}, a.pal.dark || a.nowPlaying)
	return true
}

// presentNativePlaylistMenu opens a native iOS 26 Liquid Glass anchored menu
// for a playlist row or grid card's ••• button on 我的.
func (a *app) presentNativePlaylistMenu(pl *netease.Playlist, anchor ui.Rect) bool {
	if !a.chromeActive || a.chrome == nil || pl == nil {
		return false
	}
	plCopy := *pl
	mine := a.editable(plCopy.ID) != nil
	handlers := map[string]func(){}
	nextID := 0
	reg := func(fn func()) string {
		nextID++
		id := fmt.Sprintf("dyn:pl:%d", nextID)
		handlers[id] = fn
		return id
	}

	var groups []phonechrome.MenuItem

	var actions []phonechrome.MenuItem
	actions = append(actions, phonechrome.MenuItem{
		ID:     reg(func() { a.open(route{page: pagePlaylist, id: plCopy.ID}) }),
		Title:  "打开歌单",
		Symbol: "music.note.list",
	})
	if mine {
		actions = append(actions, phonechrome.MenuItem{
			ID: reg(func() {
				if p := a.editable(plCopy.ID); p != nil {
					a.startRename(p)
				}
			}),
			Title:  "重命名…",
			Symbol: "pencil",
		})
	}
	groups = append(groups, phonechrome.MenuItem{Inline: true, Children: actions})

	shareURL := fmt.Sprintf("https://music.163.com/playlist?id=%d", plCopy.ID)
	groups = append(groups, phonechrome.MenuItem{
		Inline: true,
		Children: []phonechrome.MenuItem{
			{ID: reg(func() { a.sharePhoneText(shareURL, anchor) }), Title: "分享歌单…", Symbol: "square.and.arrow.up"},
			{ID: reg(func() { _ = copyText(shareURL); a.toast = "已复制链接" }), Title: "复制链接", Symbol: "link"},
		},
	})

	if mine {
		groups = append(groups, phonechrome.MenuItem{
			Inline: true,
			Children: []phonechrome.MenuItem{
				{
					ID: reg(func() {
						if p := a.editable(plCopy.ID); p != nil {
							a.confirmDelete(p)
						}
					}),
					Title:       "删除歌单…",
					Symbol:      "trash",
					Destructive: true,
				},
			},
		})
	} else {
		groups = append(groups, phonechrome.MenuItem{
			Inline: true,
			Children: []phonechrome.MenuItem{
				{
					ID:          reg(func() { a.toggleSaved(plCopy) }),
					Title:       "取消收藏",
					Symbol:      "trash",
					Destructive: true,
				},
			},
		})
	}

	a.chromeMenuActions = handlers
	countN := a.playlistTrackCount(&plCopy)
	sub := fmt.Sprintf("%d 首", countN)
	if !mine && plCopy.Creator.Nickname != "" {
		sub += " · " + plCopy.Creator.Nickname
	}
	cover := ""
	if cURL := plCopy.Cover(); cURL != "" {
		cover = netease.Sized(cURL, 160)
	}
	a.chrome.PresentMenu(toChromeRect(anchor), phonechrome.MenuSpec{
		Title:    plCopy.Name,
		Subtitle: sub,
		CoverURL: cover,
		Items:    groups,
	}, a.pal.dark)
	return true
}

// handleChromeMenuAction executes an action ID emitted from either a UIButton
// UIMenu (top bar / Now Playing) or a dynamic row-anchored glass menu.
func (a *app) handleChromeMenuAction(id string) {
	if id == "" {
		return
	}
	if fn := a.chromeMenuActions[id]; fn != nil {
		fn()
		return
	}
	switch {
	case strings.HasPrefix(id, "np:"):
		a.handleNowPlayingMenuAction(id)
	case strings.HasPrefix(id, "pl:"):
		a.handlePlaylistPageMenuAction(id)
	case strings.HasPrefix(id, "al:"):
		a.handleAlbumPageMenuAction(id)
	case strings.HasPrefix(id, "pod:"):
		a.handlePodcastPageMenuAction(id)
	}
}

func (a *app) handleNowPlayingMenuAction(id string) {
	tr := a.pl.Current()
	if tr == nil {
		return
	}
	switch {
	case id == "np:like":
		a.toggleLike(tr)
	case id == "np:add:new":
		a.newPlaylist(tr)
	case strings.HasPrefix(id, "np:add:"):
		if pid, err := strconv.ParseInt(strings.TrimPrefix(id, "np:add:"), 10, 64); err == nil && pid != 0 {
			a.addTo(pid, tr)
		}
	case id == "np:play_next":
		a.pl.PlayNext(*tr)
		a.toast = "已添加到下一首播放"
	case id == "np:download":
		a.download(*tr)
	case id == "np:program":
		a.openPhoneProgramFrom(tr, a.chromeMoreRect, 14)
	case id == "np:podcast":
		a.openPage(route{page: pagePodcast, id: tr.PodcastID})
	case strings.HasPrefix(id, "np:artist:"):
		if aid, err := strconv.ParseInt(strings.TrimPrefix(id, "np:artist:"), 10, 64); err == nil && aid != 0 {
			a.openArtist(aid)
		}
	case id == "np:album":
		if tr.Album.ID != 0 {
			a.openPage(route{page: pageAlbum, id: tr.Album.ID})
		}
	case id == "np:import_lyrics":
		a.chooseLocalFiles(tr.ID)
	case id == "np:share":
		a.sharePhoneText(tr.URL(), a.chromeMoreRect)
	case id == "np:copy_name":
		_ = copyText(tr.Name)
		if tr.ProgramID != 0 {
			a.toast = "已复制节目名"
		} else {
			a.toast = "已复制歌名"
		}
	case id == "np:copy_full":
		_ = copyText(tr.Name + " - " + tr.ArtistNames())
		a.toast = "已复制歌名和歌手"
	case id == "np:copy_path":
		_ = copyText(tr.LocalPath)
		a.toast = "已复制文件路径"
	case id == "np:copy_link":
		_ = copyText(tr.URL())
		a.toast = "已复制链接"
	case id == "np:disp:lyrics":
		a.phoneDetails = true
		a.choosePane(paneLyrics)
		mygo.Haptics.Selection()
	case id == "np:disp:stage":
		a.phoneDetails = true
		a.choosePane(paneStage)
		mygo.Haptics.Selection()
	case strings.HasPrefix(id, "np:disp:stage_style:"):
		style := strings.TrimPrefix(id, "np:disp:stage_style:")
		if a.settings.StageStyle != style {
			a.settings.StageStyle = style
			a.settings.save()
		}
		mygo.Haptics.Selection()
	case id == "np:disp:sparks":
		a.settings.StageSparks = !a.settings.StageSparks
		a.settings.save()
		mygo.Haptics.Selection()
	case id == "np:disp:blur":
		a.settings.LyricsBlur = !a.settings.LyricsBlur
		a.settings.save()
		mygo.Haptics.Selection()
	case id == "np:disp:transition":
		a.settings.CoverTransition = !a.settings.CoverTransition
		a.settings.save()
		mygo.Haptics.Selection()
	case id == "np:disp:smoke":
		a.settings.Smoke = !a.settings.Smoke
		a.settings.save()
		mygo.Haptics.Selection()
	case id == "np:disp:backdrop":
		enable := !a.settings.phoneBackdropMotion()
		a.settings.PhoneBackdropMotion = &enable
		a.settings.save()
		mygo.Haptics.Selection()
	}
}

func (a *app) handlePlaylistPageMenuAction(id string) {
	if a.route.page != pagePlaylist {
		return
	}
	pl := a.playlists[a.route.id]
	if pl == nil {
		return
	}
	url := fmt.Sprintf("https://music.163.com/playlist?id=%d", pl.ID)
	switch id {
	case "pl:play_all":
		a.playPlaylist(pl, 0, false)
	case "pl:shuffle":
		a.playPlaylist(pl, 0, true)
	case "pl:toggle_save":
		a.toggleSaved(*pl)
	case "pl:sort":
		a.startSorting(pl.ID)
	case "pl:rename":
		if p := a.editable(pl.ID); p != nil {
			a.startRename(p)
		}
	case "pl:delete":
		if p := a.editable(pl.ID); p != nil {
			a.confirmDelete(p)
		}
	case "pl:desc":
		a.openPhoneDesc(pl.Name, strings.TrimSpace(pl.Description), ui.Rect{}, 14)
	case "pl:creator":
		if pl.Creator.UserID != 0 {
			a.open(route{page: pageUser, id: pl.Creator.UserID})
		}
	case "pl:share":
		a.sharePhoneText(url, ui.Rect{})
	case "pl:copy_link":
		_ = copyText(url)
		a.toast = "已复制链接"
	}
}

func (a *app) handleAlbumPageMenuAction(id string) {
	if a.route.page != pageAlbum {
		return
	}
	d := a.albums[a.route.id]
	if d == nil || d.album == nil {
		return
	}
	al := d.album
	url := fmt.Sprintf("https://music.163.com/album?id=%d", al.ID)
	switch id {
	case "al:play_all":
		if a.pl.Shuffle() {
			a.pl.ToggleShuffle()
		}
		a.pl.PlayQueueFrom(al.Songs, 0, player.QueueSource{Kind: "album", ID: al.ID})
	case "al:shuffle":
		if !a.pl.Shuffle() {
			a.pl.ToggleShuffle()
		}
		a.pl.PlayQueueFrom(al.Songs, 0, player.QueueSource{Kind: "album", ID: al.ID})
	case "al:toggle_save":
		a.toggleAlbumSubscription(d)
	case "al:comments":
		a.phoneAlbumID = al.ID
		a.loadAlbumComments(d)
	case "al:artist":
		if len(al.Artists) > 0 && al.Artists[0].ID != 0 {
			a.open(route{page: pageArtist, id: al.Artists[0].ID})
		}
	case "al:desc":
		a.openPhoneDesc(al.Name, strings.TrimSpace(al.Description), ui.Rect{}, 14)
	case "al:share":
		a.sharePhoneText(url, ui.Rect{})
	case "al:copy_link":
		_ = copyText(url)
		a.toast = "已复制链接"
	}
}

func (a *app) handlePodcastPageMenuAction(id string) {
	if a.route.page != pagePodcast {
		return
	}
	d := a.podcasts[a.route.id]
	if d == nil || d.podcast == nil {
		return
	}
	pod := d.podcast
	url := fmt.Sprintf("https://music.163.com/djradio?id=%d", pod.ID)
	switch id {
	case "pod:toggle_sub":
		a.toggleSubscribe(d)
	case "pod:desc":
		a.openPhoneDesc(pod.Name, strings.TrimSpace(pod.Description), ui.Rect{}, 14)
	case "pod:creator":
		if pod.DJ.UserID != 0 {
			a.open(route{page: pageUser, id: pod.DJ.UserID})
		}
	case "pod:share":
		a.sharePhoneText(url, ui.Rect{})
	case "pod:copy_link":
		_ = copyText(url)
		a.toast = "已复制链接"
	}
}

// isPlaylistInMineOrSaved is a helper for phone playlist sheets.
func (a *app) isPlaylistInMineOrSaved(id int64) bool {
	if a.editable(id) != nil {
		return true
	}
	return slices.ContainsFunc(a.saved, func(pl netease.Playlist) bool { return pl.ID == id })
}
