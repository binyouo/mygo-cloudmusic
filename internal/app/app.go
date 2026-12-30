package app

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/phonechrome"
	"netease-music-mygo/internal/player"
)

type pageKind int

const (
	pageHome pageKind = iota
	pageDaily
	pageCharts
	pagePlaylist
	pageSearch
	pageFM
	pageArtist
	pageAlbum
	pageUser
	pagePodcast
	pagePodcasts
	pageLocal
	pageLibrary
	pageSettings
	pageFeed
	pageMessages
	pageRelations
	pageRank
	pageRecent
	pageCloud
)

type route struct {
	page pageKind
	// id is the playlist, artist, album, user or podcast the page shows.
	id int64
	// section is a page's subsection: zero is each page's own default.
	section messageSection
	// relation is which list a relations page shows: zero is following.
	relation relationKind
	// query and kind are what a search page searched for.
	query string
	kind  netease.SearchType
}

// app is the state both windows show. Everything in it is read and changed
// on the main thread: by the views, and by goroutines through post.
type app struct {
	win     *mygo.Window
	npWin   *mygo.Window // iOS secondary surface hosting full-screen Now Playing above native Liquid Glass chrome
	prevWin *mygo.Window // iOS preview surface hosting the underlying page for 120Hz native swipe-back
	notch   *notch
	tray    *mygo.Tray // the icon in the menu bar or notification area, while it shows
	art     *artCache
	pl      *player.Player
	pal     palette
	menuBar *menuBar

	chrome             *phonechrome.Controller
	chromeActive       bool
	chromeScroll       phonechrome.ScrollMinimizer
	chromeMorphing     bool
	chromeScrubberTopY float32
	chromeCoverKey     string
	chromeCoverTrackID int64
	chromeMenuActions  map[string]func()

	phone               bool
	phoneTab            pageKind
	phoneRoutes         map[pageKind]phoneNavigation
	phoneDetails        bool
	phoneSheet          phonePlayerSheet
	phonePull           ui.Point
	phoneSheetHeld      string  // the key of the sheet part the pull's drag began on
	phoneSheetAxis      int     // that drag's locked direction: 1 down pulls, 2 across skips
	phoneSheetDX        float32 // its run total
	phoneSheetDY        float32
	phoneSheetStart     float32
	phoneSheetAte       bool    // the press ended as a drag: its click is no tap
	phoneCoverOff       float32 // how far a track swipe on the cover has slid it
	phoneOpenPull       float32 // the mini player's upward pull, its open's travel in points
	phoneMiniHeld       string  // the key of the mini player's part the press dragging it began on
	phoneMiniAxis       int     // that drag's locked direction: 1 up opens, 2 across skips
	phoneMiniDX         float32 // its run total
	phoneMiniDY         float32
	phoneMiniAte        bool    // the press ended as a drag: its click is no tap
	phonePlatter        ui.Rect // the mini player's frame, which the sheet morphs from and to
	phoneMiniArt        ui.Rect // the mini ring cover's frame, one end of the artwork's flight
	phoneCoverRect      ui.Rect // the big cover's frame, the other end, kept each build
	phoneTabPillRect    ui.Rect // the dock tab bar's active selection capsule in bar-local DIPs
	phoneSegPillRect    ui.Rect // the active segmented selection capsule in track-local DIPs
	phoneMiniTitleRect  ui.Rect // the mini player's single-line title rect in window DIPs
	phoneMiniPlayRect   ui.Rect // the mini player's primary play/pause button rect in window DIPs
	phoneFullTitleRect  ui.Rect // the full player's single-line title rect in window DIPs
	phoneFullTitleSz    float32 // the full player's title font size (26, 22, or 17)
	phoneFullPlayRect   ui.Rect // the full player's primary play/pause button rect in window DIPs
	phoneDragBox        ui.Rect // the last 1:1 dragged player card rect when handing off to close or snap back
	phoneDragRadius     float32 // corner radius of phoneDragBox at handoff
	phoneDragStartK     float32 // morph progress at drag release for zero-jump handoff
	phoneSurfaceAlpha   float32 // the expanding player surface's opacity (1.0 throughout morph)
	phoneUnderScale     float32 // the covered underlying page's scale (1.0 -> 0.94)
	phoneUnderDim       float32 // the covered underlying page's dim alpha (0 -> 0.30)
	phoneDragScale      float32 // the 1:1 dragged player card's scale (1.0 -> 0.82)
	phoneBackTitleText  string  // the previous page title displayed inside the [ < 上页标题 ] back capsule
	phoneNavTitleScale  float32 // the single-node scroll-collapsing large title's current scale
	phoneNavTitleRect   ui.Rect // the single-node scroll-collapsing large title's current visual rect
	phoneLargeTitleSlot ui.Rect // live bounds of phoneLargeTitleSpacer inside the scroll container (includes rubberband overscroll)
	phoneNavTitleKey    struct {
		text string
		size float32
	}
	phoneNavTitleDim struct{ w, h float32 }
	phoneGhostTitle  struct {
		text   string
		size   float32
		layout *ui.TextLayout
	}
	phoneCardOrigin           ui.Rect // origin card/trigger bounds for Pattern b card modal expansion
	phoneCardRadius           float32 // origin card corner radius for Pattern b card modal expansion
	phoneCardAlpha            float32 // expanding card modal surface opacity (1.0 throughout)
	phoneCardBodyAlpha        float32 // expanding card modal secondary body opacity (fades in after 50%)
	phoneCardDragScale        float32 // 1:1 dragged card modal scale (1.0 -> 0.82)
	phoneMenuAnchor           ui.Rect // triggering control's bounds for Pattern f corner-anchored panels
	phonePanelOriginU         float32 // corner-anchored panel horizontal transform origin (0..1)
	phonePanelOriginV         float32 // corner-anchored panel vertical transform origin (0..1)
	phonePanelAlpha           float32 // corner-anchored panel surface opacity (1.0 throughout)
	phonePanelFirstAlpha      float32 // first menu item's staggered opacity (0 before 50%, 1 at rest)
	phonePanelHighlight       ui.Rect // sliding highlight pill rect inside active anchored panel
	phoneSearchMatched        bool    // whether phoneSearchOrb / searchField bound phoneSearchBarMatch
	phoneReducedMotion        bool
	phoneActiveBodyTop        float32
	activePanel               *phoneAnchoredPanelState
	phoneAnchoredPanels       map[string]*phoneAnchoredPanelState
	phoneMatchSeen            map[any]bool
	phoneNextCoverRoute       route
	phoneMorph                phoneMorph
	phoneGhostLive            bool // the cover ghost should show this build
	phoneCoverThumbnail       bool
	phoneCoverBleed           bool // the big cover fills the window's top, a motion cover full bleed
	phoneContentIn            bool // the content's entrance pose has been let go
	phoneControlsIn           bool // the controls' later entrance has been let go
	phoneStaged               bool // the player opened by a tap: its inside shows in stages
	phonePullOpen             bool // the player opened by a pull: its inside rides the spring home
	phoneClosingRides         bool // its closing pull still rides the morph's spring
	phoneClosing              bool
	phonePaneAnim             bool           // a pane or details swap asked for an entrance
	phoneOpening              bool           // first build of the full-screen player
	phonePlayerMoving         bool           // the full-screen player is moving
	phoneShown                bool           // nowPlaying was open last build
	phoneMarqueeTitle         string         // the mini title the marquee clock belongs to
	phoneMarqueeAt            time.Time      // when that title started its scroll clock
	phoneMarqueeLayout        *ui.TextLayout // that title's shaped text, shaped once per title
	phoneNavDir               int            // the next show's direction: 1 push, -1 button pop, 0 replacement
	phoneNavMotion            int            // the direction of the page phoneNavFor entered with
	phoneNavFor               phonePageKey   // the page that direction belongs to, not later replacements
	phoneEdge                 ui.Point
	phoneSwipeX               float32 // visible back-swipe offset, including the release animation
	phonePreviewX             float32 // horizontal parallax offset of the preview page during back-swipe
	phoneNativeSwipe          bool    // true while iOS PhoneSwipeBackHost is actively dragging or settling
	phoneNativeHandoff        bool    // true while previewContainer covers mainSurface after swipeBackCommit
	phoneBackArmed            bool    // the current back-swipe crossed the commit mark
	phoneScrolls              map[phoneScrollKey]*phonePageScroll
	phonePreviewScroll        *phonePageScroll // the previous page while it builds under an edge swipe
	phonePreviewWinScroll     phonePageScroll  // isolated ListState/ScrollState owned by prevWin
	phonePreviewWinKey        phoneScrollKey
	phonePreviewWinScrollY    float32
	phonePrevWarmKey          string
	chromePreviewHas          bool
	chromePreviewFromWin      bool
	chromePreviewRoute        route
	chromePreviewDepth        int
	chromePreviewUnderTop     bool
	chromePreviewInFlow       bool
	chromePreviewLibrary      ui.Rect
	chromePreviewSurfaces     []phonechrome.SurfaceItem
	phoneIslandOpen           bool
	phoneIslandScrub          scrubState
	phoneIslandBars           barState
	phoneMineTab              int    // the 我的 page's tabs: 0 创建歌单, 1 收藏歌单, 2 收藏专辑
	phoneMineGrid             bool   // legacy grid toggle (retained for backwards compat)
	phoneUserTab              int    // a user page's tabs: 0 歌单, then podcasts and artists
	phoneDrawerOpen           bool   // whether the native left-edge settings drawer is open
	phoneDesc                 string // a detail page's description, open in a sheet while set
	phoneDescTitle            string // title of the detail page whose description card is open
	phoneSheetDrags           map[string]*phoneSheetDrag
	phoneCardModals           map[string]*phoneCardModalState
	phonePhotoGallery         *phonePhotoGalleryState
	phonePhotoReturnRect      ui.Rect
	phonePhotoDragScale       float32
	phoneGridRects            map[any]ui.Rect
	phoneQueueGrid            bool
	phoneSuspended            bool
	phoneWall                 ui.ListState
	phoneAlbumID              int64 // the album whose comments are open
	phoneProgram              *netease.Track
	phoneSetting              string        // the settings choice sheet, if any
	phoneDownload             chan struct{} // closed when saving or exporting finishes
	phoneSearchEditing        bool
	phoneSearchPopup          func(bool) // closes the search combobox's popup for 取消
	phoneSearchBlur           func()     // parks the field's focus on its anchor, ending editing
	phoneSearchFieldWas       bool       // the field's focus last frame: its rise opens the popup
	phoneSearchPopupQuery     string     // the query the popup last opened for; new text reopens it
	phonePlaylistSearch       bool
	phonePlaylistEditing      bool
	phoneScreenSafe           [4]float32 // cached resting hardware safeArea [top, right, bottom, left]
	phoneScreenW              float32
	phoneScreenH              float32
	chromeLikeRect            ui.Rect
	chromeMoreRect            ui.Rect
	chromeActionsRect         ui.Rect
	chromeLibraryTabsRect     ui.Rect
	chromeLibraryTabsOffsetY  float32
	chromeLibraryScrollY      float32
	chromeLibraryWinW         float32
	chromeLibraryScrollDelta  float32
	chromeLibraryFrameAt      time.Time
	chromeLibrarySawTabs      bool
	chromeSurfaces            []phonechrome.SurfaceItem
	chromeSurfaceHandlers     map[string]func(ui.Rect)
	chromeSurfaceScrollY      float32
	chromeSurfaceScrollDelta  float32
	chromeSurfaceFrameAt      time.Time
	chromeSurfaceScrollPage   pageKind
	chromeSurfaceScrollID     int64
	chromeDetailCollecting    bool
	chromeDetailActions       []phonechrome.SurfaceAction
	chromeDetailHandlers      map[string]func(ui.Rect)
	chromeNativeDialogShown   string
	chromeNativeDescKey       string
	chromeNativeProgramShown  int64
	chromeNativePickerPending bool

	route   route
	history []route
	forward []route // the pages gone back from, the last first to go to

	profile                *netease.Profile
	accountRevision        uint64
	sessionChanging        bool
	accountRestorePending  bool
	accountRestoreInFlight bool
	mine, saved            []netease.Playlist     // the listener's playlists: made, and saved
	savedAlbums            []netease.AlbumProfile // the listener's collected albums
	savedAlbumsLoading     bool
	savedAlbumsLoaded      bool
	savedAlbumsErr         string
	savedAlbumsRevision    uint64
	playRankTab            int // 0 最近一周, 1 所有时间
	playRankWeek           []netease.PlayRankItem
	playRankWeekLoading    bool
	playRankWeekLoaded     bool
	playRankWeekErr        string
	playRankAll            []netease.PlayRankItem
	playRankAllLoading     bool
	playRankAllLoaded      bool
	playRankAllErr         string
	recentList             []netease.Play
	recentLoading          bool
	recentLoaded           bool
	recentErr              string
	cloudTracks            []netease.Track
	cloudMore              bool
	cloudLoading           bool
	cloudLoaded            bool
	cloudErr               string
	savingPl               map[int64]bool                 // the playlists whose saving or its end is on its way
	orderingPl             map[int64]*playlistOrderWriter // the playlists whose song order is being written
	sorting                playlistSort                   // the listener's playlist sort session
	recPlaylists           []netease.Playlist             // the day's playlists picked for the listener
	login                  loginState
	accountOpen            bool         // the dropdown of the account row shows
	naming                 nameDialog   // the name of a playlist asked for
	deleting               deleteDialog // whether to delete a playlist, asked
	phoneTrackTarget       *trackSelection
	phonePlaylistTarget    int64
	phoneAddTo             *trackSelection
	liked                  map[int64]bool // the songs the listener likes
	likeSync               likeSyncState
	toast                  string   // a message to show once
	iconDark               bool     // the home screen shows the dark icon
	picked                 pickedUp // the song a login picked up, waiting to play

	// The episodes the listener likes, and doesn't, as far as NetEase has
	// answered, and those asked about: see ui_like.go.
	likedPrograms, askedPrograms map[int64]bool

	daily       []netease.Track
	dailySpin   spinState // the record on the daily card
	dailyBars   barState  // the bars on its play button
	featured    []netease.Playlist
	charts      []netease.Playlist
	homeErr     string
	homeLoading bool
	homeAt      time.Time // when what the home page shows was asked for

	playlists  map[int64]*netease.Playlist
	loadingPl  map[int64]bool
	plErr      map[int64]string
	artists    map[int64]*artistData
	artistTab  int // what an artist's page lists: artistHot, artistLatest, artistAlbums or artistEvents
	albums     map[int64]*albumData
	users      map[int64]*userData
	podcasts   map[int64]*podcastData
	podcastTab *podcastTab // the podcasts tab's lists
	trackList  ui.ListState
	// Where the page and the sidebar are scrolled, kept while Now Playing
	// covers them, unbuilt.
	pageScroll ui.ScrollState
	navScroll  ui.ScrollState
	navList    ui.ListState
	scrolled   route // the page trackList and pageScroll are of

	playlistMore      map[int64]*playlistRemainder
	playlistFilter    songFilter
	playlistSearchBox ui.Handle

	mineCollapsed, savedCollapsed bool

	query     string
	searchBox ui.Handle
	// The credentials form's fields of the login dialog.
	loginAccountBox, loginPasswordBox, loginCodeBox ui.Handle
	searches                                        map[route]*searchData // the results of each search, by its page
	searched                                        route                 // the search last shown, which the sidebar goes back to
	suggestions                                     suggestState          // what the search field's query may be after
	// searchBrowseAsked guards the one search-tab kick that loads charts.
	searchBrowseAsked bool
	// The 热搜榜 the phone's idle search shows; hotAsked guards the lazy
	// load, hotFailed hides the section until the page is shown again.
	hotSearches                     []netease.HotSearch
	hotAsked, hotLoading, hotFailed bool

	// The 动态 tab's followed feed, loaded a page at a time.
	feedEvents []netease.Event
	feedPage   paged
	feedBefore int64
	photos     photoViewer // an event's pictures, open over the desktop window

	// 私信: the inbox's conversations, each open thread's slice of it,
	// the badge's poll and the composer's field. The other message-center
	// categories live in notices by their section.
	msgConvs           []netease.Conversation
	msgThreads         map[int64]*msgThread
	msgPage            paged
	msgFresh           time.Time // when the inbox last answered
	msgTimer           *time.Timer
	msgBox             ui.Handle
	msgCounts          netease.MessageCount
	countsLoaded       bool
	countsLoading      bool
	msgCleaning        bool
	msgCleanupTimes    map[int64]int64
	inboxScroll        ui.ScrollState
	msgRefresh         ui.RefreshState
	notices            map[messageSection]*noticeState
	relations          map[relationKey]*relationData
	eventLikePending   map[int64]bool
	eventCommentStates map[int64]*commentState
	eventCommentOpen   int64

	nowPlaying            bool
	npOpen                bool    // Now Playing as it last showed: open or not
	npT, npShift, npPull  float32 // open progress and vertical pull
	npHeld, npStill       bool
	npFrom                ui.Rect // last player-bar cover bounds
	npPane                int     // paneLyrics, paneQueue, paneStage, paneComments, paneProgram or paneCaptions
	lyricBlurSwitch       ui.Handle
	coverTransitionSwitch ui.Handle
	lyricPaneState
	queueList ui.ListState
	queueAt   int // the row of the queue pane last scrolled to, -1 while it is hidden
	comments  *commentState
	tabCount  rollState // the count on the comments' tab, as it rolls

	fmMode        int // the FM mode chosen, in fmModes
	radioStarting *radioStart

	scrub      float64
	scrubbing  bool
	volume     float64
	volumeOpen bool // the volume popover of the player bar shows
	mutedFrom  float64

	rowBars   barState
	barsClock bouncyClock // the fallback bars' playing time
	// underTop and underBottom say whether the page has content under its
	// bars, which show their scroll edges then.
	underTop, underBottom bool
	barScrub              scrubState
	npScrub               scrubState
	backdropCache         backdropCache // the backdrop of Now Playing, as last painted
	npArt                 *artwork      // the cover whose colors Now Playing shows
	npVisual              nowPlayingVisual
	npCoverState          coverState   // the cover of Now Playing, as it is tilted and flicked
	wallState             wallState    // the wall of the queue's covers, as it is dragged
	stageCache            stageCache   // cached lyric language and line layouts for Stage and Wall
	quiet                 quietState   // the quiet parts of the song playing, for its hot comments
	captions              captionState // the episode playing's captions, and the model that writes them
	sig                   playerSig
	quitting              bool

	settings        settings
	settingsWin     *mygo.Window
	cacheUsed       int64 // the bytes the song cache takes, -1 until measured
	updates         bool  // the update plugin is used (useUpdater)
	globalKeys      []string
	shortcutErrors  []string
	shortcutEdit    shortcutEdit
	shortcutFns     shortcutCallbacks
	shortcutHandles [6]ui.Handle
	wallpaper       wallpaperState
	localTracks     []netease.Track
	localPlaylists  map[int64][]int64 // local song IDs added to each playlist
	localOrders     map[int64][]int64 // full song ID order of playlists with local songs
	localLikes      []int64           // local songs hearted
	localPicking    bool
	localImporting  bool
	localError      string

	commentCounts    map[string]int // menu counts by thread: -1 loading, >=0 loaded
	commentsPinned   netease.Track  // comments opened from a menu for another song
	commentsPinnedOn netease.Track  // the song playing when those comments were opened
	commentsPinnedOK bool

	restored     bool   // playback picked up where it was left
	savedSession string // the session as last kept
	sessionDue   bool   // a save of the session is due

	scrob             scrobbler // what plays, reported to NetEase's listening history
	scrobbleUser      int64
	scrobbleWork      sync.WaitGroup
	scrobbleQuitReady bool
}

// post runs fn on the main thread and redraws both windows. Without a
// window, as in tests, it drops fn.
func (a *app) post(fn func()) {
	if a.win == nil {
		return
	}
	a.win.Update(func() {
		fn()
		a.redraw()
	})
}

func (a *app) redraw() {
	a.syncMenuBar()
	if a.win != nil {
		a.win.Invalidate()
	}
	if a.npWin != nil && (a.nowPlaying || a.chromeMorphing) {
		a.npWin.Invalidate()
	}
	if a.prevWin != nil && a.phoneNativeSwipe {
		a.prevWin.Invalidate()
	}
	if a.wallpaper.win != nil {
		a.wallpaper.win.Invalidate()
	}
	if a.notch != nil && a.notch.win != nil {
		a.notch.win.Invalidate()
	}
}

// shotHook, when set, drives the app to check its design.
var shotHook func(a *app)

func (a *app) showMain() {
	// The iOS browsing window is already visible. Showing it again raises
	// its navigation stack above the native song menu and Now Playing.
	if a.chromeActive {
		return
	}
	if a.win != nil {
		if a.win.IsMinimized() {
			a.win.Restore()
		}
		a.win.Show()
		a.win.Focus()
		// From the menu bar alone the app may be inactive.
		mygo.App.Focus()
	}
}

// localBuild is set by build-local-macos.py. Official builds retain the
// upstream data migration and updater; local builds have their own identity.
var localBuild string

// phonePreviewRoot is set by the macOS preview build. Its data directory
// and window are independent of the desktop app.
var phonePreviewRoot string

var connectNativePlayback func(*player.Player, func()) func()

// Keep the local profile stable when its visible app name changes.
func setLocalPaths() error {
	const profile = "MyGo 云音乐（本地）"
	config, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	for name, base := range map[mygo.PathName]string{
		mygo.PathUserData: config,
		mygo.PathCache:    cache,
		mygo.PathLogs:     filepath.Join(home, "Library", "Logs"),
	} {
		path := filepath.Join(base, profile)
		if err := os.MkdirAll(path, 0700); err != nil {
			return err
		}
		mygo.App.SetPath(name, path)
	}
	return nil
}

// Run runs the app until it quits.
func Run() error {
	preview := runtime.GOOS == "darwin" && phonePreviewRoot != ""
	if preview {
		if err := setPhonePreviewPaths(phonePreviewRoot); err != nil {
			return err
		}
	}
	if localBuild == "1" {
		if err := setLocalPaths(); err != nil {
			return err
		}
	}
	a := &app{
		phone:          runtime.GOOS == "ios" || preview,
		playlists:      map[int64]*netease.Playlist{},
		loadingPl:      map[int64]bool{},
		plErr:          map[int64]string{},
		artists:        map[int64]*artistData{},
		albums:         map[int64]*albumData{},
		users:          map[int64]*userData{},
		podcasts:       map[int64]*podcastData{},
		podcastTab:     &podcastTab{},
		searches:       map[route]*searchData{},
		lyricPaneState: lyricPaneState{lyricAt: -1},
		queueAt:        -1,
		cacheUsed:      -1,
	}
	if !a.phone && localBuild != "1" {
		moveOldData()
		a.useUpdater()
	}
	if a.phone {
		go prewarmShaders()
	}
	var launchErr error
	mygo.App.WhenReady(func() {
		a.settings = loadSettings()
		a.settings.applyAppearance()
		a.npPane = a.lyricsPaneChosen()
		if a.settings.PlayerStyle != "" {
			prepareRetro()
		}
		// Before the window: on Windows it lays out its content as it is
		// made, and the view asks the player what plays.
		a.art = newArtCache(a.post)
		a.art.thumbnailTint = runtime.GOOS == "darwin" && !a.phone
		a.pl = player.New(a.post)
		var syncNativePlayback func()
		if connectNativePlayback != nil {
			syncNativePlayback = connectNativePlayback(a.pl, a.nativePlaybackChanged)
		}
		if phonechrome.Supported() {
			prevArtChanged := a.pl.ArtworkChanged
			a.pl.ArtworkChanged = func(data []byte) {
				if prevArtChanged != nil {
					prevArtChanged(data)
				}
				a.setChromeLocalArtwork(data)
			}
		}
		a.pl.Quality = func() string { return a.settings.Quality }
		a.pl.Normalize = func() bool { return a.settings.Normalize }
		a.pl.AutoMix = func() bool { return a.settings.AdaptiveMix }
		a.pl.PreloadMetadata = true
		a.pl.Prepared = func(t netease.Track) { a.art.get(netease.Sized(t.Album.PicURL, 600), true) }
		a.pl.Cache = newSongCache(a.settings.CacheMB)
		a.scrob.bind = a.bindPlayback
		a.pl.BeforeSeek = a.beforeSeek
		a.pl.Ended = a.endScrobble
		a.pl.Changed = func() {
			if syncNativePlayback != nil {
				syncNativePlayback()
			}
			if !a.phone {
				a.wallpaperPlaybackChanged()
			}
			a.syncCaptions()
			a.keepSession()
			a.noteScrobble()
			if a.menuBar != nil {
				a.menuBar.stopTimer()
			}
			a.syncMenuBar()
		}
		a.volume = a.settings.Volume
		a.pl.SetVolume(a.volume)
		window := mygo.WindowOptions{
			Title:         mygo.App.Name(),
			Width:         1180,
			Height:        780,
			MinWidth:      880,
			MinHeight:     580,
			StateKey:      "main",
			TitleBarStyle: mygo.TitleBarHidden,
			// As tall as the edge over a page (Linux, Windows).
			TitleBarHeight: buttonsHeight,
			// Inset from the corner, within the sidebar, as macOS 26's
			// apps with a sidebar place them.
			TrafficLightPosition: &mygo.Point{X: 20, Y: 20},
			Vibrancy:             mygo.VibrancySidebar,
			BackgroundColor:      "light-dark(#ffffff, #141416)",
			Content:              ui.View(a.view),
		}
		if a.phone {
			window = mygo.WindowOptions{
				Title: mygo.App.Name(), Width: 390, Height: 804,
				BackgroundColor: window.BackgroundColor, Content: window.Content,
			}
		}
		if preview {
			launchErr = placePhonePreview(&window)
			if launchErr != nil {
				mygo.App.Quit()
				return
			}
		}
		a.win = mygo.NewWindow(window)
		if a.phone && phonechrome.Supported() {
			a.npWin = mygo.NewWindow(mygo.WindowOptions{
				Title:           mygo.App.Name(),
				Width:           390,
				Height:          804,
				Hidden:          true,
				BackgroundColor: "#141416",
				Content:         ui.View(a.phoneNowPlayingWindowView),
			})
			a.prevWin = mygo.NewWindow(mygo.WindowOptions{
				Title:           mygo.App.Name(),
				Width:           390,
				Height:          804,
				Hidden:          true,
				BackgroundColor: "#222228",
				Content:         ui.View(a.phoneBackPreviewWindowView),
			})
			a.initPhoneChrome()
		}
		a.loadLocalLibrary()
		a.boot()
		a.watchMessages()
		if a.phone {
			// Start compiling before the first visit to the landscape player.
			go fogShader()
			mygo.Power.OnSuspend(func() {
				a.phoneSuspended = true
				a.setLoginPollingActive(false)
				a.pauseCaptions()
				if write := a.transcriptWrite(); write != nil {
					write()
				}
				a.noteScrobble()
				a.saveSession()
			})
			mygo.Power.OnResume(func() {
				a.phoneSuspended = false
				a.setLoginPollingActive(true)
				a.restoreAccount()
				a.retryCaptions()
				a.freshenHome()
				a.refreshLikedSongs()
			})
			a.loadAppIcon()
			return
		}
		a.setMenu()
		a.watchWallpaper()
		a.win.OnFileDrop(func(e *mygo.FileDropEvent) { a.importLocalFiles(e.Paths) })
		a.registerPlaybackShortcuts()
		// The notch player is macOS's, over its menu bar: elsewhere it would
		// hang at the top of the screen as a black box.
		if runtime.GOOS == "darwin" {
			a.notch = newNotch(a)
		}
		// From the menu bar alone, the Dock icon shows while the window
		// does.
		a.syncDock()
		a.win.OnShow(a.syncDock)
		a.win.OnHide(a.syncDock)
		// Shown or switched to the morning after, it shows the new day's.
		a.win.OnFocus(func() {
			a.restoreAccount()
			a.freshenHome()
			a.refreshLikedSongs()
			a.refreshMessages()
		})
		a.applyTray()
		a.syncMenuBar()
		if shotHook != nil {
			shotHook(a)
		}
		// Closing the window hides it: music plays on, and the Dock icon
		// or the tray's brings it back. A Linux desktop without a tray
		// has neither, so there closing it quits.
		a.win.OnClose(func(e *mygo.CloseEvent) {
			if a.quitting {
				return
			}
			e.PreventDefault()
			a.leaveWallpaper()
			if runtime.GOOS == "darwin" || a.tray != nil {
				a.win.Hide()
			} else {
				mygo.App.Quit()
			}
		})
	})
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		if a.win == nil {
			return
		}
		if a.quitting {
			if !a.scrobbleQuitReady {
				e.PreventDefault()
			}
			return
		}
		a.noteScrobble()
		a.quitting = true
		e.PreventDefault()
		if a.likeSync.verify != nil {
			a.likeSync.verify.Stop()
		}
		if a.msgTimer != nil {
			a.msgTimer.Stop()
		}
		a.stopWallpaper()
		a.unregisterPlaybackShortcuts()
		a.syncMenuBar()
		a.settings.Volume = a.volume
		a.settings.save()
		a.saveSession()
		a.scrob.stop()
		if write := a.transcriptWrite(); write != nil {
			write()
		}
		// Keep the UI responsive while the final playback report finishes.
		// A stalled network must not trap the application in its quit sequence.
		go func() {
			done := make(chan struct{})
			go func() { a.scrobbleWork.Wait(); a.likeSync.work.Wait(); close(done) }()
			select {
			case <-done:
			case <-time.After(2 * time.Second):
			}
			mygo.RunOnMain(func() {
				a.scrobbleQuitReady = true
				mygo.App.Quit()
			})
		}()
	})
	// Windows leaves an icon in the notification area after its app until
	// the pointer passes over it.
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		if a.tray != nil {
			a.tray.Destroy()
		}
	})
	mygo.App.OnWindowAllClosed(func() {})
	if !a.phone {
		mygo.App.OnActivate(func(bool) { a.showMain() })
	}
	if err := mygo.App.Run(); err != nil {
		return err
	}
	return launchErr
}
