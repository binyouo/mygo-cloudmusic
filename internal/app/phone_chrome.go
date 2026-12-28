package app

import (
	"encoding/base64"
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/phonechrome"
)

func (a *app) initPhoneChrome() {
	if !phonechrome.Supported() || a.win == nil || a.npWin == nil {
		return
	}
	var prevHandle uintptr
	if a.prevWin != nil {
		prevHandle = a.prevWin.NativeHandle()
	}
	a.chrome = phonechrome.Connect(a.win.NativeHandle(), a.npWin.NativeHandle(), prevHandle, a.post, a.handleChromeEvent)
	a.chromeActive = a.chrome != nil
}

// clearChromePlayerGeometry resets cached Now Playing button/cover rects so a
// subsequent reopen never flies toward a stale lyrics-thumbnail or rotated rect.
func (a *app) clearChromePlayerGeometry() {
	a.phoneCoverRect = ui.Rect{}
	a.phoneCoverThumbnail = false
	a.phoneCoverBleed = false
	a.chromeLikeRect = ui.Rect{}
	a.chromeMoreRect = ui.Rect{}
	a.chromeActionsRect = ui.Rect{}
	a.chromeScrubberTopY = 0
}

// closePhonePlayerForNav dismisses Now Playing cleanly (including the native
// Swift transition host) when navigating from Now Playing to another page.
func (a *app) closePhonePlayerForNav() {
	if !a.nowPlaying && !a.chromeMorphing {
		return
	}
	a.nowPlaying = false
	a.phoneSheet = phoneSheetClosed
	a.phoneTrackTarget = nil
	a.phoneAddTo = nil
	a.phoneProgram = nil
	a.phoneDesc, a.phoneDescTitle = "", ""
	if a.chromeActive && a.chrome != nil {
		a.chromeMorphing = true
		a.chrome.RequestClosePlayer(true)
	}
}

func (a *app) handleChromeEvent(ev phonechrome.Event) {
	switch ev.Type {
	case "tabSelected":
		if ev.Tab >= 0 && ev.Tab < len(phoneTabs) {
			a.chromeScroll.SetInline(false)
			a.switchPhoneTab(phoneTabs[ev.Tab].page)
		}
	case "searchTapped":
		a.chromeScroll.SetInline(false)
		a.phoneSearchEditing = true
		if a.route.page == pageSearch {
			if a.win != nil {
				a.win.Invalidate()
			}
			return
		}
		a.open(route{page: pageSearch})
	case "sortToTop":
		a.moveSortTrackToTop()
	case "sortToEnd":
		a.moveSortTrackToEnd()
	case "sortCancel":
		a.cancelSorting()
	case "sortDone":
		a.confirmSorting()
	case "backTapped":
		a.back()
	case "playlistSearch":
		a.phonePlaylistSearch, a.phonePlaylistEditing = true, true
		a.ls().ScrollTo(0, ui.Start)
	case "playlistMore":
		if ev.Anchor.W > 0 && ev.Anchor.H > 0 {
			a.setPhoneMenuAnchor(ui.Rect{X: ev.Anchor.X, Y: ev.Anchor.Y, W: ev.Anchor.W, H: ev.Anchor.H})
		}
		a.phonePlaylistTarget = a.route.id
	case "menuAction":
		a.handleChromeMenuAction(ev.ActionID)
	case "readAll":
		a.readAllMessages()
	case "topSegmentSelected":
		if a.route.page == pageMessages && a.route.id == 0 && ev.Tab >= 0 && ev.Tab < len(messageCategoryLabels()) {
			a.show(route{page: pageMessages, section: messageSection(ev.Tab)})
		}
	case "peerProfile":
		if a.route.page == pageMessages && a.route.id != 0 {
			a.open(route{page: pageUser, id: a.route.id})
		}
	case "settingsTapped":
		a.openSettings()
	case "settingsDrawerOpened":
		a.measureCache()
	case "libraryProfileTapped":
		if a.profile == nil {
			a.openLogin()
		} else {
			a.phoneUserTab = 0
			a.open(route{page: pageUser, id: a.profile.UserID})
		}
	case "libraryLoginTapped":
		a.openLogin()
	case "libraryQuickAction":
		switch ev.ActionID {
		case "recent":
			a.open(route{page: pageRecent})
		case "local":
			a.open(route{page: pageLocal})
		case "cloud":
			a.openCloudPage()
		case "artists":
			if a.profile == nil {
				a.openLogin()
			} else {
				a.phoneUserTab = 2
				a.open(route{page: pageUser, id: a.profile.UserID})
			}
		}
	case "libraryLikedTapped":
		for i := range a.mine {
			if a.mine[i].SpecialType == 5 {
				a.open(route{page: pagePlaylist, id: a.mine[i].ID})
				break
			}
		}
	case "libraryHeartModeTapped":
		_, _, run := a.heartModeAction()
		if run != nil {
			run()
		}
	case "libraryRankTapped":
		a.open(route{page: pageRank})
	case "libraryTabSelected":
		if ev.Tab >= 0 && ev.Tab <= 2 {
			a.phoneMineTab = ev.Tab
			if ev.Tab == 2 {
				a.loadSubscribedAlbums()
			}
		}
	case "libraryToggleGrid":
		a.phoneMineGrid = !a.phoneMineGrid
	case "libraryNewPlaylist":
		a.newPlaylist(nil)
	case "libraryPlaylistTapped":
		if ev.ID != 0 {
			a.open(route{page: pagePlaylist, id: ev.ID})
		}
	case "libraryPlaylistMore":
		if ev.ID != 0 {
			var found *netease.Playlist
			for i := range a.mine {
				if a.mine[i].ID == ev.ID {
					found = &a.mine[i]
					break
				}
			}
			if found == nil {
				for i := range a.saved {
					if a.saved[i].ID == ev.ID {
						found = &a.saved[i]
						break
					}
				}
			}
			anchor := ui.Rect{X: ev.Anchor.X, Y: ev.Anchor.Y, W: ev.Anchor.W, H: ev.Anchor.H}
			if found == nil || !a.presentNativePlaylistMenu(found, anchor) {
				a.setPhoneMenuAnchor(anchor)
				a.phonePlaylistTarget = ev.ID
			}
		}
	case "libraryAlbumTapped":
		if ev.ID != 0 {
			a.open(route{page: pageAlbum, id: ev.ID})
		}
	case "drawerProfileTapped":
		if a.profile == nil {
			a.openLogin()
		} else {
			a.phoneUserTab = 0
			a.open(route{page: pageUser, id: a.profile.UserID})
		}
	case "drawerInboxTapped":
		if a.profile == nil {
			a.openLogin()
		} else {
			a.open(route{page: pageMessages})
		}
	case "drawerSettingChanged":
		a.applyDrawerSetting(ev)
	case "drawerSignOut":
		a.signOut()
	case "drawerLogin":
		a.openLogin()
	case "surfaceAction":
		if fn := a.chromeSurfaceHandlers[ev.ActionID]; fn != nil {
			fn(ui.Rect{X: ev.Anchor.X, Y: ev.Anchor.Y, W: ev.Anchor.W, H: ev.Anchor.H})
		}
	case "promptSubmitted":
		a.chromeNativeDialogShown = ""
		if ev.ActionID == "playlist-name" {
			a.naming.name = ev.Text
			a.submitName()
		}
	case "confirmAccepted":
		a.chromeNativeDialogShown = ""
		if ev.ActionID == "playlist-delete" {
			a.deleteChosen()
		}
	case "dialogCancelled":
		a.chromeNativeDialogShown = ""
		switch ev.ActionID {
		case "playlist-name":
			a.naming.open = false
		case "playlist-delete":
			a.deleting.open = false
		}
	case "textSheetClosed":
		a.chromeNativeDescKey = ""
		a.chromeNativeProgramShown = 0
		a.phoneDesc, a.phoneDescTitle = "", ""
		a.phoneProgram = nil
	case "playerLike":
		if tr := a.pl.Current(); tr != nil {
			a.toggleLike(tr)
		}
	case "playerMore":
		if ev.Anchor.W > 0 {
			a.setPhoneMenuAnchor(ui.Rect{X: ev.Anchor.X, Y: ev.Anchor.Y, W: ev.Anchor.W, H: ev.Anchor.H})
		}
		a.phoneSheet = phoneSheetOptions
	case "playerToggleLyrics":
		if tr := a.pl.Current(); tr != nil {
			a.phoneDetails = !a.phoneDetails
			a.phonePaneAnim = true
			if tr.ProgramID != 0 {
				a.npPane = paneCaptions
			} else {
				a.npPane = a.lyricsPaneChosen()
			}
		}
	case "playerOpenComments":
		if tr := a.pl.Current(); tr != nil {
			a.openPhoneComments(tr)
		}
	case "playerOpenQueue":
		a.phoneSheet = phoneSheetQueue
	case "miniPlay":
		a.pl.TogglePlay()
	case "miniNext":
		a.pl.Next()
	case "miniPrev":
		a.pl.Prev()
	case "dockInline":
		a.chromeScroll.SetInline(ev.Inline)
	case "playerOpenRequested":
		a.dismissSuggestions()
		a.phoneSearchEditing, a.phonePlaylistEditing = false, false
		a.phoneDetails = false
		a.phoneSheet = phoneSheetClosed
		a.clearChromePlayerGeometry()
		a.nowPlaying = true
		a.chromeMorphing = true
	case "playerTransition":
		switch ev.Phase {
		case "opening", "closing":
			a.chromeMorphing = true
		case "dragging":
			a.chromeMorphing = false
		case "open":
			a.chromeMorphing = false
			a.nowPlaying = true
		case "closed":
			a.chromeMorphing = false
			a.clearChromePlayerGeometry()
			a.closeNowPlaying()
		}
	case "playerClosed":
		a.chromeMorphing = false
		a.clearChromePlayerGeometry()
		a.closeNowPlaying()
	case "swipeBackBegan":
		a.phoneNativeSwipe = true
		if a.prevWin != nil && len(a.history) > 0 {
			a.prevWin.Invalidate()
		}
	case "swipeBackCommit":
		a.phoneNativeSwipe = false
		a.phoneNativeHandoff = true
		if len(a.history) > 0 {
			a.popPage(0)
		}
	case "swipeBackSettled":
		a.phoneNativeSwipe = false
		a.phoneNativeHandoff = false
	case "swipeBackCancel":
		a.phoneNativeSwipe = false
		a.phoneNativeHandoff = false
	}
	a.redraw()
}

// phoneHasPageModal reports whether a browsing-page sheet, menu, photo viewer,
// expanded Dynamic Island, or dialog is covering the main SurfaceWindow so the
// native Liquid Glass chrome can fade out cleanly without overlapping Go modals.
func (a *app) phoneHasPageModal() bool {
	nativeHandled := a.chromeActive && a.chrome != nil
	return a.phoneTrackTarget != nil ||
		a.phonePlaylistTarget != 0 ||
		a.phoneAddTo != nil ||
		(!nativeHandled && a.phoneDesc != "") ||
		a.phonePhotoGallery != nil ||
		a.phoneAlbumID != 0 ||
		a.eventCommentOpen != 0 ||
		(!nativeHandled && a.phoneProgram != nil) ||
		a.phoneSetting != "" ||
		a.phoneIslandOpen ||
		a.login.open ||
		(!nativeHandled && (a.naming.open || a.deleting.open))
}

func (a *app) phoneChromeScrollSample() (y, maxY float32) {
	ps := a.ps()
	if ps.MaxY > 0 {
		return ps.Y, ps.MaxY
	}
	// Virtualized lists (playlist, library) only report first/last visible row.
	// Require scrolling past at least 2 rows before crossing minimizeMinOffset
	// so a small 1-row nudge never collapses the dock prematurely.
	first, last := a.ls().Visible()
	if first > 0 || (last > first && !a.ls().AtEnd()) {
		return float32(first) * 24, 600
	}
	return 0, 0
}

func (a *app) flushPhoneToast(c *ui.Context) {
	if a.toast == "" {
		return
	}
	msg := a.toast
	a.toast = ""
	if a.chromeActive && a.chrome != nil {
		a.chrome.ShowToast(msg, a.pal.dark || a.nowPlaying)
		return
	}
	c.Toast(msg)
}

// phoneWindowSafeArea returns the hardware safe-area insets for c, falling back
// to the cached resting hardware safe area whenever an iOS container transform
// transiently pushes a SurfaceWindow off-screen and reports all-zero insets.
func (a *app) phoneWindowSafeArea(c *ui.Context) (top, right, bottom, left float32) {
	top, right, bottom, left = phoneSafeArea(c)
	if !a.chromeActive {
		return top, right, bottom, left
	}
	winW, winH := c.Size()
	if top > 0 || right > 0 || bottom > 0 || left > 0 {
		if !a.nowPlaying && !a.chromeMorphing && winW > 0 && winH > 0 {
			a.phoneScreenSafe = [4]float32{top, right, bottom, left}
			a.phoneScreenW, a.phoneScreenH = winW, winH
		}
		return top, right, bottom, left
	}
	if a.phoneScreenW == winW && a.phoneScreenH == winH &&
		(a.phoneScreenSafe[0] > 0 || a.phoneScreenSafe[1] > 0 || a.phoneScreenSafe[2] > 0 || a.phoneScreenSafe[3] > 0) {
		return a.phoneScreenSafe[0], a.phoneScreenSafe[1], a.phoneScreenSafe[2], a.phoneScreenSafe[3]
	}
	return top, right, bottom, left
}

func (a *app) syncPhoneChrome(c *ui.Context, tr *netease.Track, bottom float32) {
	if !a.chromeActive || a.chrome == nil {
		return
	}
	a.chrome.Sync(a.buildChromeSnapshot(c, tr, bottom))
}

func (a *app) buildChromeTopBar(p palette, prefs ui.Preferences, hasModal, preview bool, swipeProgress, offsetX, clipRight float32) phonechrome.TopBarState {
	if a.phoneHeaderInFlow() || hasModal {
		return phonechrome.TopBarState{}
	}
	sorting := a.route.page == pagePlaylist && a.sortingFor(a.route.id)
	canBack := len(a.history) > 0
	inlineRoot := !canBack && a.phoneInlineRoot()
	var shown float32
	switch {
	case a.phoneDetailBackdrop():
		shown = clamp01(a.ps().Y / 56)
	case a.route.page == pageMessages && a.route.id == 0:
		shown = 1
	default:
		if a.underTop {
			shown = 1
		}
	}
	if sorting {
		shown = 1
	}
	onDark := a.phoneDetailBackdrop() && shown < 0.55 && !sorting
	var backTitle string
	if !sorting && canBack {
		backTitle = a.phoneBackTitle()
		if backTitle == "" {
			backTitle = "__icon__"
		}
	}
	var leftKind, title string
	var rightKind, rightLabel string
	var rightDisabled bool
	var rightMenu *phonechrome.MenuSpec
	var segmentItems []string
	var segmentBadges []int
	var segmentSelected int
	if !sorting {
		if inlineRoot {
			if a.route.page == pageLibrary {
				leftKind = "drawer"
				title = "我的"
			}
		} else {
			switch a.route.page {
			case pagePlaylist, pageAlbum, pagePodcast:
				if preview {
					rightKind, _ = a.buildTopBarMenu()
				} else {
					rightKind, rightMenu = a.buildTopBarMenu()
				}
			case pageMessages:
				if a.route.id == 0 && a.profile != nil {
					rightKind = "read_all"
					rightDisabled = a.msgCleaning
					if a.msgCleaning {
						rightLabel = "正在清理…"
					} else {
						rightLabel = "全部已读"
					}
					segmentItems = messageCategoryLabels()
					segmentBadges = a.messageSectionBadges()
					segmentSelected = int(a.route.section)
				} else if a.route.id != 0 {
					rightKind = "peer_profile"
				}
			}
		}
	}
	return phonechrome.TopBarState{
		Visible:            sorting || backTitle != "" || leftKind != "" || rightKind != "" || len(segmentItems) > 0,
		OnDark:             onDark,
		Sorting:            sorting,
		SortSending:        a.sorting.sending,
		BackTitle:          backTitle,
		LeftKind:           leftKind,
		Title:              title,
		RightKind:          rightKind,
		RightDisabled:      rightDisabled,
		RightLabel:         rightLabel,
		SwipeProgress:      swipeProgress,
		OffsetX:            offsetX,
		ClipRight:          clipRight,
		RightMenu:          rightMenu,
		SegmentItems:       segmentItems,
		SegmentBadges:      segmentBadges,
		SegmentSelected:    segmentSelected,
		Dark:               p.dark,
		AccentHex:          phonechrome.FormatHex(p.accent.R, p.accent.G, p.accent.B),
		ReduceMotion:       prefs.ReduceMotion,
		ReduceTransparency: prefs.ReduceTransparency,
		HighContrast:       prefs.HighContrast,
	}
}

func (a *app) applyDrawerSetting(ev phonechrome.Event) {
	s := &a.settings
	switch ev.ActionID {
	case "playerStyle":
		s.PlayerStyle = ev.Text
		s.save()
		if s.PlayerStyle != "" {
			prepareRetro()
		}
	case "transition":
		s.AdaptiveMix = ev.Text == "automix"
		a.pl.ApplyTransitions()
		s.save()
	case "quality":
		for _, q := range qualityLevels {
			if q.level == ev.Text {
				s.Quality = q.level
				s.save()
				break
			}
		}
	case "interludeComments":
		s.HotComments = ev.Inline
		a.changed()
	case "cacheLimit":
		s.CacheMB = ev.Tab
		s.save()
		a.applyCacheLimit()
	case "clearCache":
		a.clearCache()
	case "appearance":
		switch ev.Text {
		case "system", "light", "dark":
			s.Appearance = ev.Text
			a.changed()
		}
	}
}

func (a *app) buildChromeLibrary(p palette, prefs ui.Preferences, bottomInset, clipRight float32) phonechrome.LibraryState {
	st := phonechrome.LibraryState{
		Visible:            true,
		SignedIn:           a.profile != nil,
		TabsSelected:       a.phoneMineTab,
		BottomInset:        bottomInset,
		ClipRight:          clipRight,
		Dark:               p.dark,
		AccentHex:          phonechrome.FormatHex(p.accent.R, p.accent.G, p.accent.B),
		ReduceMotion:       prefs.ReduceMotion,
		ReduceTransparency: prefs.ReduceTransparency,
		HighContrast:       prefs.HighContrast,
	}
	if a.profile == nil {
		return st
	}
	st.UserID = a.profile.UserID
	st.Nickname = a.profile.Nickname
	if a.profile.AvatarURL != "" {
		st.AvatarURL = netease.Sized(a.profile.AvatarURL, 240)
	}
	if d := a.users[a.profile.UserID]; d != nil && d.user != nil {
		st.Level = d.user.Level
		st.Follows = d.user.Follows
		st.Followers = d.user.Followeds
		st.ListenSongs = d.user.ListenSongs
	}
	st.HeartModeActive = a.pl.Radio() == heartRadio
	for i := range a.mine {
		pl := &a.mine[i]
		n := a.playlistTrackCount(pl)
		if pl.SpecialType == 5 {
			st.LikedID = pl.ID
			st.LikedCount = n
			cov := pl.Cover()
			if cov == "" {
				if full := a.playlists[pl.ID]; full != nil && len(full.Tracks) > 0 {
					cov = full.Tracks[0].Album.PicURL
				}
			}
			if cov != "" {
				st.LikedCoverURL = netease.Sized(cov, 240)
			}
			continue
		}
		var cov string
		if c := pl.Cover(); c != "" {
			cov = netease.Sized(c, 200)
		}
		st.Created = append(st.Created, phonechrome.LibraryPlaylistItem{
			ID:         pl.ID,
			Name:       pl.Name,
			CoverURL:   cov,
			TrackCount: n,
		})
	}
	st.CreatedCount = len(st.Created)
	for i := range a.saved {
		pl := &a.saved[i]
		n := a.playlistTrackCount(pl)
		var cov string
		if c := pl.Cover(); c != "" {
			cov = netease.Sized(c, 200)
		}
		st.Saved = append(st.Saved, phonechrome.LibraryPlaylistItem{
			ID:         pl.ID,
			Name:       pl.Name,
			CoverURL:   cov,
			TrackCount: n,
			Creator:    pl.Creator.Nickname,
			Saved:      true,
		})
	}
	st.SavedCount = len(st.Saved)
	st.AlbumsLoading = a.savedAlbumsLoading
	for i := range a.savedAlbums {
		al := &a.savedAlbums[i]
		var cov string
		if al.PicURL != "" {
			cov = netease.Sized(al.PicURL, 200)
		}
		var year string
		if al.PublishTime > 0 {
			year = time.UnixMilli(al.PublishTime).Format("2006")
		}
		st.Albums = append(st.Albums, phonechrome.LibraryAlbumItem{
			ID:         al.ID,
			Name:       al.Name,
			Artist:     al.ArtistNames(),
			CoverURL:   cov,
			TrackCount: al.Size,
			Year:       year,
		})
	}
	st.AlbumsCount = len(st.Albums)
	return st
}

func (a *app) buildChromeSettingsDrawer(p palette, prefs ui.Preferences, enabled bool) phonechrome.SettingsDrawerState {
	s := a.settings
	styleLabel := playerStyles[0].label
	for _, st := range playerStyles {
		if st.id == s.PlayerStyle {
			styleLabel = st.label
			break
		}
	}
	transMode, transLabel := "gapless", "无缝衔接"
	if s.AdaptiveMix {
		transMode, transLabel = "automix", "自动混音（AutoMix）"
	}
	qualLabel := "极高（320k）"
	for _, q := range qualityLevels {
		if q.level == s.Quality {
			qualLabel = q.label
			break
		}
	}
	cacheLabel := "1 GB"
	for _, l := range cacheLimits {
		if l.mb == s.CacheMB {
			cacheLabel = l.label
			break
		}
	}
	appMode := s.Appearance
	if appMode == "" {
		appMode = "system"
	}
	appLabel := "跟随系统"
	switch appMode {
	case "light":
		appLabel = "浅色"
	case "dark":
		appLabel = "深色"
	}
	out := phonechrome.SettingsDrawerState{
		Enabled:            enabled,
		SignedIn:           a.profile != nil,
		InboxUnread:        a.messageBadge(),
		PlayerStyle:        s.PlayerStyle,
		PlayerStyleLabel:   styleLabel,
		TransitionMode:     transMode,
		TransitionLabel:    transLabel,
		Quality:            s.Quality,
		QualityLabel:       qualLabel,
		InterludeComments:  s.HotComments,
		CacheLimitMB:       s.CacheMB,
		CacheLimitLabel:    cacheLabel,
		CacheUsage:         a.cacheUsage(),
		Appearance:         appMode,
		AppearanceLabel:    appLabel,
		Dark:               p.dark,
		AccentHex:          phonechrome.FormatHex(p.accent.R, p.accent.G, p.accent.B),
		ReduceMotion:       prefs.ReduceMotion,
		ReduceTransparency: prefs.ReduceTransparency,
		HighContrast:       prefs.HighContrast,
	}
	if a.profile != nil {
		out.Nickname = a.profile.Nickname
		if a.profile.AvatarURL != "" {
			out.AvatarURL = netease.Sized(a.profile.AvatarURL, 160)
		}
		if d := a.users[a.profile.UserID]; d != nil && d.user != nil {
			out.Level = d.user.Level
			out.ListenSongs = d.user.ListenSongs
		}
	}
	return out
}

func (a *app) buildChromeSnapshot(c *ui.Context, tr *netease.Track, bottom float32) phonechrome.Snapshot {
	p := a.pal
	prefs := c.Preferences()
	winW, winH := c.Size()
	if !a.nowPlaying && !a.chromeMorphing && winW > 0 && winH > 0 {
		st, sr, sb, sl := phoneSafeArea(c)
		if st > 0 || sr > 0 || sb > 0 || sl > 0 {
			a.phoneScreenSafe = [4]float32{st, sr, sb, sl}
			a.phoneScreenW, a.phoneScreenH = winW, winH
		}
	}
	wide := phonePlayerIsWide(winW, winH)
	sorting := a.route.page == pagePlaylist && a.sortingFor(a.route.id)
	hasModal := a.phoneHasPageModal()
	inFlow := a.phoneHeaderInFlow()
	inChatThread := a.route.page == pageMessages && a.route.id != 0

	// Advance Regular ↔ Inline scroll minimization state machine.
	scrollY, scrollMaxY := a.phoneChromeScrollSample()
	routeKey := fmt.Sprintf("%d:%d:%d:%d", a.phoneTab, a.route.page, a.route.id, len(a.history))
	eligible := tr != nil && !sorting && !inFlow && !hasModal && !inChatThread && bottom <= 120 && !a.nowPlaying && !a.chromeMorphing
	inline := a.chromeScroll.Update(routeKey, scrollY, scrollMaxY, eligible)

	// Build track snapshot (local artwork bytes are uploaded once via SetLocalArtwork).
	var track phonechrome.TrackState
	if tr != nil {
		track = phonechrome.TrackState{
			TrackID:  tr.ID,
			Title:    tr.Name,
			Playing:  a.pl.Playing(),
			Loading:  a.pl.Loading(),
			HasTrack: true,
		}
		if tr.Album.PicURL != "" {
			track.CoverURL = netease.Sized(tr.Album.PicURL, 800)
		} else if a.chromeCoverTrackID == tr.ID && a.chromeCoverKey != "" {
			track.CoverKey = a.chromeCoverKey
		}
		if a.npArt != nil && a.npArt.tint.A > 0 {
			topCol := a.npArt.tint.Mix(ui.RGB(18, 18, 22), 0.35)
			botCol := a.npArt.tint.Mix(ui.RGB(10, 10, 14), 0.68)
			if a.npArt.palette[0].A > 0 {
				topCol = a.npArt.palette[0].Mix(ui.RGB(18, 18, 22), 0.28)
			}
			if a.npArt.palette[2].A > 0 {
				botCol = a.npArt.palette[2].Mix(ui.RGB(10, 10, 14), 0.58)
			}
			track.BackdropTopHex = phonechrome.FormatHex(topCol.R, topCol.G, topCol.B)
			track.BackdropBotHex = phonechrome.FormatHex(botCol.R, botCol.G, botCol.B)
		} else {
			track.BackdropTopHex = "#24242c"
			track.BackdropBotHex = "#141418"
		}
	}

	// Hide dock inside chat threads so the message composer rests cleanly at the bottom.
	dock := phonechrome.DockState{
		Visible:            bottom <= 120 && !hasModal && !inChatThread,
		ActiveTab:          phoneTabIndex(a.phoneTab),
		SearchActive:       a.route.page == pageSearch,
		Inline:             inline,
		Sorting:            sorting,
		SortSelected:       a.sorting.track != 0,
		SortSending:        a.sorting.sending,
		Dark:               p.dark,
		AccentHex:          phonechrome.FormatHex(p.accent.R, p.accent.G, p.accent.B),
		Wide:               wide,
		ReduceMotion:       prefs.ReduceMotion,
		ReduceTransparency: prefs.ReduceTransparency,
		HighContrast:       prefs.HighContrast,
	}

	// Build top navigation glass bar state (kept on underlay while Now Playing is open).
	swipeProgress := float32(0)
	if a.phoneSwipeX > 0 && winW > 0 {
		swipeProgress = clamp01(a.phoneSwipeX / winW)
	}
	topBar := a.buildChromeTopBar(p, prefs, hasModal, false, swipeProgress, 0, 0)

	previewReady := a.chromePreviewHas && (a.chromePreviewFromWin || a.phoneSwipeX > 0) && !hasModal && a.chromePreviewDepth < len(a.history)
	previewClip := a.phoneSwipeX
	previewOffsetX := a.phonePreviewX
	if a.chromePreviewFromWin {
		previewClip = 0
		previewOffsetX = 0
	}

	var previewTopBar phonechrome.TopBarState
	if previewReady {
		r, history, underTop := a.route, a.history, a.underTop
		_, prevScrollKey := phonePageKeys(a.chromePreviewRoute, a.phoneTab, a.chromePreviewDepth)
		a.route, a.history, a.underTop = a.chromePreviewRoute, history[:a.chromePreviewDepth], a.chromePreviewUnderTop
		a.phonePreviewScroll = a.phoneScroll(prevScrollKey)
		previewTopBar = a.buildChromeTopBar(p, prefs, hasModal, true, 0, previewOffsetX, previewClip)
		a.route, a.history, a.underTop = r, history, underTop
		a.phonePreviewScroll = nil
	}

	// Build player transition anchor, native menu, & gesture-gating state.
	playerModalOpen := a.phoneSheet != phoneSheetClosed ||
		a.phoneTrackTarget != nil ||
		a.phoneAddTo != nil ||
		a.phoneDesc != "" ||
		a.phoneProgram != nil ||
		a.phonePhotoGallery != nil ||
		a.login.open ||
		a.naming.open ||
		a.deleting.open
	var canLike, liked, isPodcast, hasLyrics, hasComments bool
	var commentStr string
	var moreMenu *phonechrome.MenuSpec
	if tr != nil {
		if tr.ProgramID != 0 {
			a.askProgramLikes([]int64{tr.ProgramID})
		}
		canLike = true
		liked = canLike && a.isLiked(tr)
		isPodcast = tr.ProgramID != 0
		hasLyrics = !isPodcast || a.captionsShown()
		hasComments = tr.LocalPath == ""
		if hasComments {
			if n := a.commentCount(); n > 0 {
				commentStr = count(n)
			}
		}
		if a.nowPlaying || a.chromeMorphing {
			moreMenu = a.buildNowPlayingMenu(tr)
		}
	}
	coverBleed := a.phoneCoverBleed && !a.phoneCoverThumbnail
	if !a.nowPlaying && tr != nil {
		art := a.art.art[netease.Sized(tr.Album.PicURL, 600)+"#backdrop"]
		coverBleed = !wide && !(a.phoneDetails && hasLyrics) && a.phoneBleeds(art, prefs.ReduceMotion)
	}
	playerState := phonechrome.PlayerState{
		Expanded:           a.nowPlaying,
		LyricsOpen:         a.phoneDetails,
		ModalOpen:          playerModalOpen,
		Wide:               wide,
		RetroStyle:         a.settings.PlayerStyle != "",
		CanLike:            canLike,
		Liked:              liked,
		HasLyrics:          hasLyrics,
		IsPodcast:          isPodcast,
		HasComments:        hasComments,
		CommentCount:       commentStr,
		QueueOpen:          a.phoneSheet == phoneSheetQueue,
		AccentHex:          phonechrome.FormatHex(p.accent.R, p.accent.G, p.accent.B),
		ReduceMotion:       prefs.ReduceMotion,
		ReduceTransparency: prefs.ReduceTransparency,
		HighContrast:       prefs.HighContrast,
		CoverRect:          toChromeRect(a.phoneCoverRect),
		CoverThumb:         a.phoneCoverThumbnail,
		CoverBleed:         coverBleed,
		CoverVisible:       !a.phoneGhostLive && a.nowPlaying && a.phoneCoverRect.W > 0,
		LikeRect:           toChromeRect(a.chromeLikeRect),
		MoreRect:           toChromeRect(a.chromeMoreRect),
		ActionsRect:        toChromeRect(a.chromeActionsRect),
		ScrubberTopY:       a.chromeScrubberTopY,
		MoreMenu:           moreMenu,
	}

	dockBottom := bottom + a.phoneDockHeight(bottom, winW, winH)
	var libraryState phonechrome.LibraryState
	if a.route.page == pageLibrary && !inFlow && !hasModal {
		libraryState = a.buildChromeLibrary(p, prefs, dockBottom, 0)
	}

	var previewLibrary phonechrome.LibraryState
	if previewReady && a.chromePreviewRoute.page == pageLibrary && !a.chromePreviewInFlow {
		previewLibrary = a.buildChromeLibrary(p, prefs, dockBottom, previewClip)
	}

	surfacesState := phonechrome.SurfacesState{
		Visible:            !inFlow && !hasModal && len(a.chromeSurfaces) > 0,
		Dark:               p.dark,
		AccentHex:          phonechrome.FormatHex(p.accent.R, p.accent.G, p.accent.B),
		ReduceMotion:       prefs.ReduceMotion,
		ReduceTransparency: prefs.ReduceTransparency,
		HighContrast:       prefs.HighContrast,
		Items:              a.chromeSurfaces,
	}

	var previewSurfaces phonechrome.SurfacesState
	if previewReady && !a.chromePreviewInFlow && len(a.chromePreviewSurfaces) > 0 {
		previewSurfaces = phonechrome.SurfacesState{
			Visible:            true,
			ClipRight:          previewClip,
			Dark:               p.dark,
			AccentHex:          phonechrome.FormatHex(p.accent.R, p.accent.G, p.accent.B),
			ReduceMotion:       prefs.ReduceMotion,
			ReduceTransparency: prefs.ReduceTransparency,
			HighContrast:       prefs.HighContrast,
			Items:              a.chromePreviewSurfaces,
		}
	}

	var previewKey string
	if len(a.history) > 0 {
		d := len(a.history) - 1
		pr := a.history[d]
		previewKey = fmt.Sprintf("%d:%d:%d:%d", a.phoneTab, pr.page, pr.id, d)
	}
	swipeBack := phonechrome.SwipeBackState{
		Enabled:      a.phoneCanSwipeBack(a.nowPlaying || a.chromeMorphing, bottom, winW) && !hasModal,
		RouteKey:     routeKey,
		PreviewKey:   previewKey,
		Depth:        len(a.history),
		Dark:         p.dark,
		ReduceMotion: prefs.ReduceMotion,
	}

	drawerEnabled := len(a.history) == 0 && !a.nowPlaying && !a.chromeMorphing && !hasModal && !inFlow && !sorting
	settingsDrawer := a.buildChromeSettingsDrawer(p, prefs, drawerEnabled)

	return phonechrome.Snapshot{
		Track:           track,
		Dock:            dock,
		TopBar:          topBar,
		PreviewTopBar:   previewTopBar,
		Player:          playerState,
		Library:         libraryState,
		PreviewLibrary:  previewLibrary,
		Surfaces:        surfacesState,
		PreviewSurfaces: previewSurfaces,
		SwipeBack:       swipeBack,
		SettingsDrawer:  settingsDrawer,
	}
}

// beginChromeSurfaces resets the per-frame dynamic native UIGlassEffect list
// and computes current-frame scroll compensation for the active browsing page.
func (a *app) beginChromeSurfaces(c *ui.Context) {
	a.chromeSurfaces = a.chromeSurfaces[:0]
	if a.prevWin == nil && !a.chromePreviewFromWin {
		a.chromePreviewSurfaces = a.chromePreviewSurfaces[:0]
		a.chromePreviewLibrary = ui.Rect{}
		a.chromePreviewHas = false
	}
	a.phonePreviewX = 0
	a.phoneSwipeX = 0
	if a.chromeSurfaceHandlers == nil {
		a.chromeSurfaceHandlers = make(map[string]func(ui.Rect))
	} else {
		clear(a.chromeSurfaceHandlers)
	}
	curY := float32(a.ps().Y)
	now := c.Now()
	if a.chromeSurfaceScrollPage != a.route.page || a.chromeSurfaceScrollID != a.route.id {
		a.chromeSurfaceScrollDelta = 0
		a.chromeSurfaceScrollY = curY
		a.chromeSurfaceFrameAt = now
		a.chromeSurfaceScrollPage = a.route.page
		a.chromeSurfaceScrollID = a.route.id
	} else if a.chromeSurfaceFrameAt != now {
		// Advance scroll delta once per frame so multi-pass rebuilds in the
		// same frame never zero out the compensation before layout commits.
		a.chromeSurfaceScrollDelta = a.chromeSurfaceScrollY - curY
		a.chromeSurfaceScrollY = curY
		a.chromeSurfaceFrameAt = now
	}
}

func (a *app) addChromeSurface(c *ui.Context, el ui.Element, item phonechrome.SurfaceItem, onTap func(ui.Rect)) {
	r := el.LayoutBounds()
	if r.W <= 0 || r.H <= 0 {
		c.Invalidate()
		return
	}
	if a.phonePreviewScroll != nil {
		r.X += a.phonePreviewX
		item.Rect = toChromeRect(r)
		a.chromePreviewSurfaces = append(a.chromePreviewSurfaces, item)
		return
	}
	r.X += a.phoneSwipeX
	r.Y += a.chromeSurfaceScrollDelta
	item.Rect = toChromeRect(r)
	a.chromeSurfaces = append(a.chromeSurfaces, item)
	if onTap != nil {
		a.chromeSurfaceHandlers[item.ID] = onTap
	}
}

func (a *app) addChromeSurfaceBar(c *ui.Context, el ui.Element, id string, radius float32, onDark bool, actions []phonechrome.SurfaceAction, handlers map[string]func(ui.Rect)) {
	if len(actions) == 0 {
		return
	}
	r := el.LayoutBounds()
	if r.W <= 0 || r.H <= 0 {
		c.Invalidate()
		return
	}
	if a.phonePreviewScroll != nil {
		r.X += a.phonePreviewX
		a.chromePreviewSurfaces = append(a.chromePreviewSurfaces, phonechrome.SurfaceItem{
			ID:      id,
			Kind:    "bar",
			Rect:    toChromeRect(r),
			Radius:  radius,
			OnDark:  onDark,
			Actions: append([]phonechrome.SurfaceAction(nil), actions...),
		})
		return
	}
	r.X += a.phoneSwipeX
	r.Y += a.chromeSurfaceScrollDelta
	a.chromeSurfaces = append(a.chromeSurfaces, phonechrome.SurfaceItem{
		ID:      id,
		Kind:    "bar",
		Rect:    toChromeRect(r),
		Radius:  radius,
		OnDark:  onDark,
		Actions: append([]phonechrome.SurfaceAction(nil), actions...),
	})
	for k, fn := range handlers {
		a.chromeSurfaceHandlers[k] = fn
	}
}

func svgToSFSymbol(icon *ui.SVG) string {
	switch icon {
	case iconPlus:
		return "plus"
	case iconCheck:
		return "checkmark"
	case iconShare:
		return "square.and.arrow.up"
	case iconComment:
		return "bubble.left"
	case iconHeartFill:
		return "heart.fill"
	case iconHeart:
		return "heart"
	case iconX:
		return "xmark"
	case iconMore:
		return "ellipsis"
	case iconPlay:
		return "play.fill"
	case iconShuffle:
		return "shuffle"
	}
	return ""
}

func toChromeRect(r ui.Rect) phonechrome.Rect {
	return phonechrome.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H}
}

// setChromeLocalArtwork uploads decoded local cover bytes once per track key
// instead of re-encoding them on every Snapshot sync.
func (a *app) setChromeLocalArtwork(data []byte) {
	if !a.chromeActive {
		return
	}
	tr := a.pl.Current()
	if tr == nil || tr.Album.PicURL != "" || len(data) == 0 {
		a.chromeCoverTrackID = 0
		a.chromeCoverKey = ""
		return
	}
	key := fmt.Sprintf("local:%d:%d", tr.ID, len(data))
	a.chromeCoverTrackID = tr.ID
	a.chromeCoverKey = key
	if a.chrome != nil {
		a.chrome.SetLocalArtwork(key, base64.StdEncoding.EncodeToString(data))
	}
}

// phoneNowPlayingWindowView is the dedicated secondary SurfaceWindow view on
// iOS hosting the full-screen Now Playing player above the native Liquid Glass
// dock. When closed, it draws an idle empty frame so backdrop shaders stay
// paused with zero GPU/battery cost.
func (a *app) phoneNowPlayingWindowView(c *ui.Context) {
	t := *c.Theme()
	a.pal = paletteFor(&t)
	if a.pal.dark {
		a.pal.bg = ui.Hex("#222228")
		a.pal.sidebar = ui.Hex("#2b2b31")
	}
	t.Accent, t.AccentText = a.pal.accent, a.pal.onAccent
	t.Selection = a.pal.accent.Alpha(0.3)
	c.SetTheme(&t)
	tr := a.pl.Current()
	if (!a.nowPlaying && !a.chromeMorphing) || tr == nil {
		c.Root().Background(ui.Hex("#141416"))
		return
	}
	c.Root().Background(ui.Hex("#141416"))
	a.npT = 1
	art, tint := a.prepareNowPlayingArt(c, tr)
	a.phoneGhostLive = a.chromeMorphing && !c.Preferences().ReduceMotion && a.settings.PlayerStyle == ""

	staticShape := func(r ui.Rect, _ time.Time) (ui.Rect, float32, float32, bool) {
		return r, 0, 1, false
	}
	ui.Overlay(c, func() {
		surface := ui.Column(c.Key("player-surface")).Absolute().Top(0).Left(0).Right(0).Bottom(0).TextColor(white)
		a.phonePlayingContent(c, surface, tr, art, tint, staticShape, false)
	})
	a.phonePlaybackSheet(c, tr)
	a.phoneTrackSheet(c.Key("np-track-actions-sheet"))
	a.phoneProgramSheet(c.Key("np-program-sheet"))
	a.phonePlaylistPicker(c.Key("np-playlist-picker"))
	if a.phoneDesc != "" {
		if a.chrome != nil {
			key := a.phoneDescTitle + "\x00" + a.phoneDesc
			if a.chromeNativeDescKey != key {
				a.chromeNativeDescKey = key
				a.chrome.PresentTextSheet("简介", a.phoneDescTitle, a.phoneDesc, true)
			}
		} else {
			desc := a.phoneDesc
			a.phoneCardModal(c.Key("np-desc-sheet"), "desc-card", "简介", a.phoneDescTitle, true, func() {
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
	// Mount login & playlist dialogs inside npWin when Now Playing is active so
	// liking while signed out or creating a new playlist is never hidden behind npWin.
	a.loginDialog(c)
	a.playlistNameDialog(c)
	a.deletePlaylistDialog(c)
	a.flushPhoneToast(c)
	_, _, bottom, _ := phoneSafeArea(c)
	a.syncPhoneChrome(c, tr, bottom)
}

// phoneBackPreviewWindowView is the dedicated preview SurfaceWindow on iOS that
// renders the underlying history page into previewPageContainer so
// PhoneSwipeBackHost can translate both Metal surfaces and their native
// UIGlassEffect overlays together at 120Hz inside one CATransaction.
func (a *app) phoneBackPreviewWindowView(c *ui.Context) {
	t := *c.Theme()
	a.pal = paletteFor(&t)
	if a.pal.dark {
		a.pal.bg = ui.Hex("#222228")
		a.pal.sidebar = ui.Hex("#2b2b31")
	}
	t.Accent, t.AccentText = a.pal.accent, a.pal.onAccent
	t.Selection = a.pal.accent.Alpha(0.3)
	c.SetTheme(&t)
	c.Root().Background(a.pal.bg)
	if !a.chromeActive || len(a.history) == 0 {
		a.chromePreviewHas = false
		a.chromePreviewFromWin = false
		a.chromePreviewLibrary = ui.Rect{}
		a.chromePreviewSurfaces = a.chromePreviewSurfaces[:0]
		return
	}
	rawTop, _, rawBottom, _ := phoneSafeArea(c)
	top, _, bottom, _ := a.phoneWindowSafeArea(c)
	_, h := c.Size()
	depth := len(a.history) - 1
	prev, scrollKey := phonePageKeys(a.history[depth], a.phoneTab, depth)
	saved := a.phoneScroll(scrollKey)
	if a.phonePreviewWinKey != scrollKey || abs32(a.phonePreviewWinScrollY-saved.scroll.Y) > 0.5 {
		a.phonePreviewWinScroll = phonePageScroll{
			scroll: ui.ScrollState{X: saved.scroll.X, Y: saved.scroll.Y},
		}
		a.phonePreviewWinKey = scrollKey
		a.phonePreviewWinScrollY = saved.scroll.Y
	}

	a.chromePreviewSurfaces = a.chromePreviewSurfaces[:0]
	a.chromePreviewLibrary = ui.Rect{}
	a.phonePreviewX = 0

	r, history := a.route, a.history
	underTop, underBottom := a.underTop, a.underBottom
	a.route, a.history = scrollKey.route, history[:depth]
	a.phonePreviewScroll = &a.phonePreviewWinScroll
	a.chromePreviewHas = true
	a.chromePreviewFromWin = true
	a.chromePreviewRoute = scrollKey.route
	a.chromePreviewDepth = depth
	a.chromePreviewInFlow = a.phoneHeaderInFlow()

	page := ui.Column(c.Key(prev)).Fill().Margin(-rawTop, 0, -rawBottom, 0).MinHeight(h).
		Background(a.pal.bg).IgnoreInput(true).AccessHidden(true).Transition(phonePageStill)
	a.phonePage(c, page, top, 0, false)

	a.chromePreviewUnderTop = a.underTop
	a.route, a.history = r, history
	a.phonePreviewScroll = nil
	a.underTop, a.underBottom = underTop, underBottom

	a.syncPhoneChrome(c, a.pl.Current(), bottom)
}
