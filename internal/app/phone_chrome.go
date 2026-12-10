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
	a.chrome = phonechrome.Connect(a.win.NativeHandle(), a.npWin.NativeHandle(), a.post, a.handleChromeEvent)
	a.chromeActive = a.chrome != nil
}

// clearChromePlayerGeometry resets cached Now Playing button/cover rects so a
// subsequent reopen never flies toward a stale lyrics-thumbnail or rotated rect.
func (a *app) clearChromePlayerGeometry() {
	a.phoneCoverRect = ui.Rect{}
	a.phoneCoverThumbnail = false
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
	case "inboxTapped":
		if a.profile == nil {
			a.openLogin()
		} else {
			a.open(route{page: pageMessages})
		}
	case "settingsTapped":
		a.openSettings()
	case "libraryOpenLiked":
		if a.chromeLikedID != 0 {
			a.open(route{page: pagePlaylist, id: a.chromeLikedID})
		} else {
			for i := range a.mine {
				if a.mine[i].SpecialType == 5 {
					a.open(route{page: pagePlaylist, id: a.mine[i].ID})
					break
				}
			}
		}
	case "libraryHeartMode":
		_, _, run := a.heartModeAction()
		if run != nil {
			run()
		}
	case "libraryTabSelected":
		if ev.Tab == 0 || ev.Tab == 1 {
			a.phoneMineTab = ev.Tab
		}
	case "libraryToggleGrid":
		a.phoneMineGrid = !a.phoneMineGrid
	case "libraryNewPlaylist":
		a.newPlaylist(nil)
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
		if tr := a.pl.Current(); tr != nil && tr.LocalPath == "" {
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

func (a *app) syncPhoneChrome(c *ui.Context, tr *netease.Track, bottom float32) {
	if !a.chromeActive || a.chrome == nil {
		return
	}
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
	canBack := len(a.history) > 0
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
	var topBar phonechrome.TopBarState
	if !inFlow && !hasModal {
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
		var rightKind, rightLabel string
		var rightDisabled bool
		var inboxBadge int
		var rightMenu *phonechrome.MenuSpec
		var segmentItems []string
		var segmentBadges []int
		var segmentSelected int
		if !sorting {
			if inlineRoot {
				switch a.route.page {
				case pageHome:
					rightKind = "inbox"
					inboxBadge = a.messageBadge()
				case pageLibrary:
					rightKind = "settings"
				}
			} else {
				switch a.route.page {
				case pagePlaylist, pageAlbum, pagePodcast:
					rightKind, rightMenu = a.buildTopBarMenu()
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
		swipeProgress := float32(0)
		if a.phoneEdge.X > 0 && winW > 0 {
			swipeProgress = clamp01(a.phoneEdge.X / winW)
		}
		topBar = phonechrome.TopBarState{
			Visible:            sorting || backTitle != "" || rightKind != "" || len(segmentItems) > 0,
			OnDark:             onDark,
			Sorting:            sorting,
			SortSending:        a.sorting.sending,
			BackTitle:          backTitle,
			RightKind:          rightKind,
			RightDisabled:      rightDisabled,
			RightLabel:         rightLabel,
			InboxBadge:         inboxBadge,
			SwipeProgress:      swipeProgress,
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
		canLike = tr.LocalPath == ""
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
		CoverVisible:       !a.phoneGhostLive && a.nowPlaying && a.phoneCoverRect.W > 0,
		LikeRect:           toChromeRect(a.chromeLikeRect),
		MoreRect:           toChromeRect(a.chromeMoreRect),
		ActionsRect:        toChromeRect(a.chromeActionsRect),
		ScrubberTopY:       a.chromeScrubberTopY,
		MoreMenu:           moreMenu,
	}

	var libraryState phonechrome.LibraryState
	if a.route.page == pageLibrary && !inFlow && !hasModal && a.profile != nil {
		var liked *netease.Playlist
		created := 0
		for i := range a.mine {
			if a.mine[i].SpecialType == 5 {
				liked = &a.mine[i]
			} else {
				created++
			}
		}
		likedCount := 0
		var likedID int64
		if liked != nil {
			likedID = liked.ID
			likedCount = liked.TrackCount
			if likedCount <= 0 {
				likedCount = max(len(liked.Tracks), len(liked.TrackIDs))
			}
		}
		_, heartLabel, _ := a.heartModeAction()
		libraryState = phonechrome.LibraryState{
			Visible:            true,
			LikedVisible:       liked != nil && a.chromeLikedRect.W > 0,
			LikedID:            likedID,
			LikedCount:         likedCount,
			HeartActive:        a.pl.Radio() == heartRadio,
			HeartStarting:      a.startingRadio() == heartRadio,
			HeartLabel:         heartLabel,
			LikedRect:          toChromeRect(a.chromeLikedRect),
			TabsVisible:        a.chromeLibraryTabsRect.W > 0,
			TabsSelected:       a.phoneMineTab,
			CreatedCount:       created,
			SavedCount:         len(a.saved),
			GridMode:           a.phoneMineGrid,
			TabsRect:           toChromeRect(a.chromeLibraryTabsRect),
			Dark:               p.dark,
			AccentHex:          phonechrome.FormatHex(p.accent.R, p.accent.G, p.accent.B),
			ReduceMotion:       prefs.ReduceMotion,
			ReduceTransparency: prefs.ReduceTransparency,
			HighContrast:       prefs.HighContrast,
		}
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

	a.chrome.Sync(phonechrome.Snapshot{
		Track:    track,
		Dock:     dock,
		TopBar:   topBar,
		Player:   playerState,
		Library:  libraryState,
		Surfaces: surfacesState,
	})
}

// beginChromeSurfaces resets the per-frame dynamic native UIGlassEffect list
// and computes current-frame scroll compensation for the active browsing page.
func (a *app) beginChromeSurfaces() {
	a.chromeSurfaces = a.chromeSurfaces[:0]
	if a.chromeSurfaceHandlers == nil {
		a.chromeSurfaceHandlers = make(map[string]func(ui.Rect))
	} else {
		clear(a.chromeSurfaceHandlers)
	}
	curY := float32(a.ps().Y)
	if a.chromeSurfaceScrollPage == a.route.page && a.chromeSurfaceScrollID == a.route.id {
		a.chromeSurfaceScrollDelta = a.chromeSurfaceScrollY - curY
	} else {
		a.chromeSurfaceScrollDelta = 0
	}
	a.chromeSurfaceScrollY = curY
	a.chromeSurfaceScrollPage = a.route.page
	a.chromeSurfaceScrollID = a.route.id
}

func (a *app) addChromeSurface(c *ui.Context, el ui.Element, item phonechrome.SurfaceItem, onTap func(ui.Rect)) {
	r := el.LayoutBounds()
	if r.W <= 0 || r.H <= 0 {
		c.Invalidate()
		return
	}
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
