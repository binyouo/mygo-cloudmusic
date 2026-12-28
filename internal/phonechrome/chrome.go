// Package phonechrome bridges iOS 26 native Liquid Glass chrome (floating Dock,
// Regular↔Inline scroll minimization, top navigation glass capsules, native
// Liquid Glass menus, floating toasts, and the 120Hz interactive Now Playing
// expand/collapse transition host) into the Go app.
package phonechrome

import (
	"fmt"
	"math"
)

// Rect is a rectangle in logical points (DIPs), window coordinate space.
type Rect struct {
	X float32 `json:"x"`
	Y float32 `json:"y"`
	W float32 `json:"w"`
	H float32 `json:"h"`
}

// MenuItem describes one item, inline group, or submenu inside a native iOS 26
// Liquid Glass menu (UIMenu / anchored UIGlassEffect menu).
type MenuItem struct {
	ID          string     `json:"id,omitempty"`
	Title       string     `json:"title"`
	Subtitle    string     `json:"subtitle,omitempty"`
	Symbol      string     `json:"symbol,omitempty"`
	Checked     bool       `json:"checked,omitempty"`
	Disabled    bool       `json:"disabled,omitempty"`
	Destructive bool       `json:"destructive,omitempty"`
	Inline      bool       `json:"inline,omitempty"`
	Children    []MenuItem `json:"children,omitempty"`
}

// MenuSpec describes a complete native menu tree.
type MenuSpec struct {
	Title    string     `json:"title,omitempty"`
	Subtitle string     `json:"subtitle,omitempty"`
	CoverURL string     `json:"coverUrl,omitempty"`
	Items    []MenuItem `json:"items,omitempty"`
}

// TrackState describes the currently playing item displayed in the native mini
// player and shared-element transition overlay.
type TrackState struct {
	TrackID        int64  `json:"trackId"`
	Title          string `json:"title"`
	CoverURL       string `json:"coverUrl"`
	CoverKey       string `json:"coverKey,omitempty"`
	Playing        bool   `json:"playing"`
	Loading        bool   `json:"loading"`
	HasTrack       bool   `json:"hasTrack"`
	BackdropTopHex string `json:"backdropTopHex"`
	BackdropBotHex string `json:"backdropBotHex"`
}

// DockState controls the native UIGlassContainerEffect bottom dock.
type DockState struct {
	Visible            bool   `json:"visible"`
	ActiveTab          int    `json:"activeTab"`
	SearchActive       bool   `json:"searchActive"`
	Inline             bool   `json:"inline"`
	Sorting            bool   `json:"sorting"`
	SortSelected       bool   `json:"sortSelected"`
	SortSending        bool   `json:"sortSending"`
	Dark               bool   `json:"dark"`
	AccentHex          string `json:"accentHex"`
	Wide               bool   `json:"wide"`
	ReduceMotion       bool   `json:"reduceMotion"`
	ReduceTransparency bool   `json:"reduceTransparency"`
	HighContrast       bool   `json:"highContrast"`
}

// TopBarState controls the fixed top navigation Liquid Glass capsules and
// optional pinned native segmented bar (e.g. Messages categories).
type TopBarState struct {
	Visible            bool      `json:"visible"`
	OnDark             bool      `json:"onDark"`
	Sorting            bool      `json:"sorting"`
	SortSending        bool      `json:"sortSending"`
	BackTitle          string    `json:"backTitle"`
	LeftKind           string    `json:"leftKind,omitempty"` // "", "drawer"
	Title              string    `json:"title,omitempty"`
	RightKind          string    `json:"rightKind"` // "", "playlist_search", "playlist_manage", "page_more", "read_all", "settings", "peer_profile"
	RightDisabled      bool      `json:"rightDisabled"`
	RightLabel         string    `json:"rightLabel"`
	SwipeProgress      float32   `json:"swipeProgress"`
	OffsetX            float32   `json:"offsetX,omitempty"`
	ClipRight          float32   `json:"clipRight,omitempty"`
	RightMenu          *MenuSpec `json:"rightMenu,omitempty"`
	SegmentItems       []string  `json:"segmentItems,omitempty"`
	SegmentBadges      []int     `json:"segmentBadges,omitempty"`
	SegmentSelected    int       `json:"segmentSelected,omitempty"`
	Dark               bool      `json:"dark"`
	AccentHex          string    `json:"accentHex"`
	ReduceMotion       bool      `json:"reduceMotion"`
	ReduceTransparency bool      `json:"reduceTransparency"`
	HighContrast       bool      `json:"highContrast"`
}

// PlayerState synchronizes Now Playing sheet geometry, native menu, and
// gesture gating with the native 120Hz transition host.
type PlayerState struct {
	Expanded           bool      `json:"expanded"`
	LyricsOpen         bool      `json:"lyricsOpen"`
	ModalOpen          bool      `json:"modalOpen"`
	Wide               bool      `json:"wide"`
	RetroStyle         bool      `json:"retroStyle"`
	CanLike            bool      `json:"canLike"`
	Liked              bool      `json:"liked"`
	HasLyrics          bool      `json:"hasLyrics"`
	IsPodcast          bool      `json:"isPodcast"`
	HasComments        bool      `json:"hasComments"`
	CommentCount       string    `json:"commentCount"`
	QueueOpen          bool      `json:"queueOpen"`
	AccentHex          string    `json:"accentHex"`
	ReduceMotion       bool      `json:"reduceMotion"`
	ReduceTransparency bool      `json:"reduceTransparency"`
	HighContrast       bool      `json:"highContrast"`
	CoverRect          Rect      `json:"coverRect"`
	CoverThumb         bool      `json:"coverThumb"`
	CoverBleed         bool      `json:"coverBleed"` // the cover fills the window's top, square-cornered
	CoverVisible       bool      `json:"coverVisible"`
	LikeRect           Rect      `json:"likeRect"`
	MoreRect           Rect      `json:"moreRect"`
	ActionsRect        Rect      `json:"actionsRect"`
	ScrubberTopY       float32   `json:"scrubberTopY"`
	MoreMenu           *MenuSpec `json:"moreMenu,omitempty"`
}

// Event is an interaction sent from the native iOS chrome back to Go.
type Event struct {
	Type     string  `json:"type"`
	ID       int64   `json:"id,omitempty"`
	Tab      int     `json:"tab,omitempty"`
	Anchor   Rect    `json:"anchor,omitempty"`
	Phase    string  `json:"phase,omitempty"` // "opening", "open", "closing", "closed", "dragging"
	Progress float32 `json:"progress,omitempty"`
	Inline   bool    `json:"inline,omitempty"`
	ActionID string  `json:"actionId,omitempty"`
	Text     string  `json:"text,omitempty"`
}

// SurfaceAction is one tappable segment inside a native iOS 26 UIGlassEffect
// action bar (e.g. playlist/album/podcast hero bar).
type SurfaceAction struct {
	ID       string `json:"id"`
	Symbol   string `json:"symbol,omitempty"`
	Label    string `json:"label"`
	Disabled bool   `json:"disabled,omitempty"`
}

// SurfaceItem describes a dynamic in-flow native iOS 26 UIGlassEffect bar,
// pill, or circular orb tracked in window coordinates (detail hero action bar,
// user profile "歌手主页" pill, library cover grid "•••" orbs).
type SurfaceItem struct {
	ID       string          `json:"id"`
	Kind     string          `json:"kind"` // "bar", "pill", "orb"
	Rect     Rect            `json:"rect"`
	Radius   float32         `json:"radius"`
	OnDark   bool            `json:"onDark,omitempty"`
	Symbol   string          `json:"symbol,omitempty"`
	Label    string          `json:"label,omitempty"`
	Disabled bool            `json:"disabled,omitempty"`
	Actions  []SurfaceAction `json:"actions,omitempty"`
}

// SurfacesState synchronizes dynamic in-flow native UIGlassEffect surfaces.
type SurfacesState struct {
	Visible            bool          `json:"visible"`
	ClipRight          float32       `json:"clipRight,omitempty"`
	Dark               bool          `json:"dark"`
	AccentHex          string        `json:"accentHex"`
	ReduceMotion       bool          `json:"reduceMotion"`
	ReduceTransparency bool          `json:"reduceTransparency"`
	HighContrast       bool          `json:"highContrast"`
	Items              []SurfaceItem `json:"items,omitempty"`
}

// LibraryPlaylistItem is one playlist row rendered natively in the iOS 我的 page.
type LibraryPlaylistItem struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	CoverURL   string `json:"coverUrl,omitempty"`
	TrackCount int    `json:"trackCount"`
	Creator    string `json:"creator,omitempty"`
	Saved      bool   `json:"saved,omitempty"`
}

// LibraryAlbumItem is one collected album row rendered natively in the iOS 我的 page.
type LibraryAlbumItem struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Artist     string `json:"artist,omitempty"`
	CoverURL   string `json:"coverUrl,omitempty"`
	TrackCount int    `json:"trackCount"`
	Year       string `json:"year,omitempty"`
}

// LibraryState drives the full-screen native UIKit 我的 page (atmospheric hero,
// rising rounded drawer, core music card, NetEase 3-tab underline bar, and
// playlist/album list) inside a single 120Hz UIScrollView with zero jitter.
type LibraryState struct {
	Visible            bool                  `json:"visible"`
	SignedIn           bool                  `json:"signedIn"`
	UserID             int64                 `json:"userId,omitempty"`
	Nickname           string                `json:"nickname,omitempty"`
	AvatarURL          string                `json:"avatarUrl,omitempty"`
	Level              int                   `json:"level,omitempty"`
	Follows            int                   `json:"follows,omitempty"`
	Followers          int                   `json:"followers,omitempty"`
	ListenSongs        int                   `json:"listenSongs,omitempty"`
	LikedID            int64                 `json:"likedId,omitempty"`
	LikedCoverURL      string                `json:"likedCoverUrl,omitempty"`
	LikedCount         int                   `json:"likedCount,omitempty"`
	HeartModeActive    bool                  `json:"heartModeActive,omitempty"`
	TabsSelected       int                   `json:"tabsSelected"` // 0 创建歌单, 1 收藏歌单, 2 收藏专辑
	CreatedCount       int                   `json:"createdCount"`
	SavedCount         int                   `json:"savedCount"`
	AlbumsCount        int                   `json:"albumsCount"`
	AlbumsLoading      bool                  `json:"albumsLoading,omitempty"`
	Created            []LibraryPlaylistItem `json:"created,omitempty"`
	Saved              []LibraryPlaylistItem `json:"saved,omitempty"`
	Albums             []LibraryAlbumItem    `json:"albums,omitempty"`
	BottomInset        float32               `json:"bottomInset,omitempty"`
	ClipRight          float32               `json:"clipRight,omitempty"`
	Dark               bool                  `json:"dark"`
	AccentHex          string                `json:"accentHex"`
	ReduceMotion       bool                  `json:"reduceMotion"`
	ReduceTransparency bool                  `json:"reduceTransparency"`
	HighContrast       bool                  `json:"highContrast"`
}

// SettingsDrawerState drives the native 120Hz left-edge interactive Settings
// Drawer on main root tabs (PhoneSettingsDrawerView).
type SettingsDrawerState struct {
	Enabled            bool   `json:"enabled"`
	SignedIn           bool   `json:"signedIn"`
	Nickname           string `json:"nickname,omitempty"`
	AvatarURL          string `json:"avatarUrl,omitempty"`
	Level              int    `json:"level,omitempty"`
	ListenSongs        int    `json:"listenSongs,omitempty"`
	InboxUnread        int    `json:"inboxUnread,omitempty"`
	PlayerStyle        string `json:"playerStyle"`
	PlayerStyleLabel   string `json:"playerStyleLabel"`
	TransitionMode     string `json:"transitionMode"`
	TransitionLabel    string `json:"transitionLabel"`
	Quality            string `json:"quality"`
	QualityLabel       string `json:"qualityLabel"`
	InterludeComments  bool   `json:"interludeComments"`
	CacheLimitMB       int    `json:"cacheLimitMb"`
	CacheLimitLabel    string `json:"cacheLimitLabel"`
	CacheUsage         string `json:"cacheUsage"`
	Appearance         string `json:"appearance"`
	AppearanceLabel    string `json:"appearanceLabel"`
	Dark               bool   `json:"dark"`
	AccentHex          string `json:"accentHex"`
	ReduceMotion       bool   `json:"reduceMotion"`
	ReduceTransparency bool   `json:"reduceTransparency"`
	HighContrast       bool   `json:"highContrast"`
}

// SwipeBackState coordinates the native 120Hz interactive swipe-back host on
// iOS (PhoneSwipeBackHost), which translates front and preview SurfaceWindows
// together with their native UIGlassEffect overlays inside one CATransaction.
type SwipeBackState struct {
	Enabled      bool   `json:"enabled"`
	RouteKey     string `json:"routeKey"`
	PreviewKey   string `json:"previewKey"`
	Depth        int    `json:"depth"`
	Dark         bool   `json:"dark"`
	ReduceMotion bool   `json:"reduceMotion"`
}

// Snapshot is the complete state frame pushed to the native plugin.
type Snapshot struct {
	Track           TrackState          `json:"track"`
	Dock            DockState           `json:"dock"`
	TopBar          TopBarState         `json:"topBar"`
	PreviewTopBar   TopBarState         `json:"previewTopBar"`
	Player          PlayerState         `json:"player"`
	Library         LibraryState        `json:"library"`
	PreviewLibrary  LibraryState        `json:"previewLibrary"`
	Surfaces        SurfacesState       `json:"surfaces"`
	PreviewSurfaces SurfacesState       `json:"previewSurfaces"`
	SwipeBack       SwipeBackState      `json:"swipeBack"`
	SettingsDrawer  SettingsDrawerState `json:"settingsDrawer"`
}

// Controller manages the lifecycle of the native iOS chrome bridge.
type Controller struct {
	push              func(Snapshot)
	setArtwork        func(key, b64 string)
	openPlayer        func(animated bool)
	closePlayer       func(animated bool)
	setInline         func(inline bool)
	presentMenu       func(anchor Rect, menu MenuSpec, dark bool)
	showToast         func(text string, dark bool)
	shareText         func(text string, anchor Rect)
	presentTextPrompt func(id, title, message, placeholder, initial, confirmTitle string, dark bool)
	presentConfirm    func(id, title, message, confirmTitle string, destructive, dark bool)
	presentTextSheet  func(title, subtitle, body string, dark bool)
	hasLast           bool
	last              Snapshot
	lastArtKey        string
	lastArtLen        int
}

// Sync sends the snapshot to native iOS only when any visible field changed.
func (c *Controller) Sync(s Snapshot) {
	if c == nil || c.push == nil {
		return
	}
	if c.hasLast && snapshotsEqual(c.last, s) {
		return
	}
	c.last = cloneSnapshot(s)
	c.hasLast = true
	c.push(s)
}

// SetLocalArtwork uploads decoded local cover bytes once per key instead of
// re-serializing large base64 strings on every Snapshot sync.
func (c *Controller) SetLocalArtwork(key, b64 string) {
	if c == nil || c.setArtwork == nil || key == "" || b64 == "" {
		return
	}
	if c.lastArtKey == key && c.lastArtLen == len(b64) {
		return
	}
	c.lastArtKey = key
	c.lastArtLen = len(b64)
	c.setArtwork(key, b64)
}

// RequestOpenPlayer triggers the native 120Hz expand animation from Go.
func (c *Controller) RequestOpenPlayer(animated bool) {
	if c != nil && c.openPlayer != nil {
		c.openPlayer(animated)
	}
}

// RequestClosePlayer triggers the native 120Hz collapse + Glass Catch animation from Go.
func (c *Controller) RequestClosePlayer(animated bool) {
	if c != nil && c.closePlayer != nil {
		c.closePlayer(animated)
	}
}

// SetInline updates the Regular↔Inline dock state programmatically.
func (c *Controller) SetInline(inline bool) {
	if c != nil && c.setInline != nil {
		c.setInline(inline)
	}
}

// PresentMenu shows a native iOS 26 Liquid Glass menu anchored to anchor.
func (c *Controller) PresentMenu(anchor Rect, menu MenuSpec, dark bool) {
	if c != nil && c.presentMenu != nil {
		c.presentMenu(anchor, menu, dark)
	}
}

// ShowToast displays a native floating Liquid Glass toast above all chrome overlays.
func (c *Controller) ShowToast(text string, dark bool) {
	if c != nil && c.showToast != nil && text != "" {
		c.showToast(text, dark)
	}
}

// ShareText opens the native iOS share sheet (UIActivityViewController).
func (c *Controller) ShareText(text string, anchor Rect) {
	if c != nil && c.shareText != nil && text != "" {
		c.shareText(text, anchor)
	}
}

// PresentTextPrompt opens a native iOS 26 Liquid Glass UIAlertController with a text field.
func (c *Controller) PresentTextPrompt(id, title, message, placeholder, initial, confirmTitle string, dark bool) {
	if c != nil && c.presentTextPrompt != nil {
		c.presentTextPrompt(id, title, message, placeholder, initial, confirmTitle, dark)
	}
}

// PresentConfirm opens a native iOS 26 Liquid Glass confirmation UIAlertController.
func (c *Controller) PresentConfirm(id, title, message, confirmTitle string, destructive, dark bool) {
	if c != nil && c.presentConfirm != nil {
		c.presentConfirm(id, title, message, confirmTitle, destructive, dark)
	}
}

// PresentTextSheet opens a native iOS 26 UISheetPresentationController displaying scrollable text.
func (c *Controller) PresentTextSheet(title, subtitle, body string, dark bool) {
	if c != nil && c.presentTextSheet != nil {
		c.presentTextSheet(title, subtitle, body, dark)
	}
}

func cloneTopBar(t TopBarState) TopBarState {
	t.RightMenu = cloneMenuSpec(t.RightMenu)
	if len(t.SegmentItems) > 0 {
		t.SegmentItems = append([]string(nil), t.SegmentItems...)
	}
	if len(t.SegmentBadges) > 0 {
		t.SegmentBadges = append([]int(nil), t.SegmentBadges...)
	}
	return t
}

func cloneSurfaces(sf SurfacesState) SurfacesState {
	if len(sf.Items) > 0 {
		items := make([]SurfaceItem, len(sf.Items))
		for i, it := range sf.Items {
			if len(it.Actions) > 0 {
				it.Actions = append([]SurfaceAction(nil), it.Actions...)
			}
			items[i] = it
		}
		sf.Items = items
	}
	return sf
}

func cloneLibrary(l LibraryState) LibraryState {
	if len(l.Created) > 0 {
		l.Created = append([]LibraryPlaylistItem(nil), l.Created...)
	}
	if len(l.Saved) > 0 {
		l.Saved = append([]LibraryPlaylistItem(nil), l.Saved...)
	}
	if len(l.Albums) > 0 {
		l.Albums = append([]LibraryAlbumItem(nil), l.Albums...)
	}
	return l
}

func cloneSnapshot(s Snapshot) Snapshot {
	s.TopBar = cloneTopBar(s.TopBar)
	s.PreviewTopBar = cloneTopBar(s.PreviewTopBar)
	s.Player.MoreMenu = cloneMenuSpec(s.Player.MoreMenu)
	s.Library = cloneLibrary(s.Library)
	s.PreviewLibrary = cloneLibrary(s.PreviewLibrary)
	s.Surfaces = cloneSurfaces(s.Surfaces)
	s.PreviewSurfaces = cloneSurfaces(s.PreviewSurfaces)
	return s
}

func cloneMenuSpec(m *MenuSpec) *MenuSpec {
	if m == nil {
		return nil
	}
	cp := *m
	cp.Items = cloneMenuItems(m.Items)
	return &cp
}

func cloneMenuItems(items []MenuItem) []MenuItem {
	if len(items) == 0 {
		return nil
	}
	out := make([]MenuItem, len(items))
	for i, it := range items {
		it.Children = cloneMenuItems(it.Children)
		out[i] = it
	}
	return out
}

func snapshotsEqual(a, b Snapshot) bool {
	if a.Track != b.Track || a.Dock != b.Dock || a.SwipeBack != b.SwipeBack || a.SettingsDrawer != b.SettingsDrawer {
		return false
	}
	if !librariesEqual(a.Library, b.Library) || !librariesEqual(a.PreviewLibrary, b.PreviewLibrary) {
		return false
	}
	if !topBarsEqual(a.TopBar, b.TopBar) || !topBarsEqual(a.PreviewTopBar, b.PreviewTopBar) ||
		!playersEqual(a.Player, b.Player) ||
		!surfacesEqual(a.Surfaces, b.Surfaces) || !surfacesEqual(a.PreviewSurfaces, b.PreviewSurfaces) {
		return false
	}
	return true
}

func librariesEqual(a, b LibraryState) bool {
	if a.Visible != b.Visible ||
		a.SignedIn != b.SignedIn ||
		a.UserID != b.UserID ||
		a.Nickname != b.Nickname ||
		a.AvatarURL != b.AvatarURL ||
		a.Level != b.Level ||
		a.Follows != b.Follows ||
		a.Followers != b.Followers ||
		a.ListenSongs != b.ListenSongs ||
		a.LikedID != b.LikedID ||
		a.LikedCoverURL != b.LikedCoverURL ||
		a.LikedCount != b.LikedCount ||
		a.HeartModeActive != b.HeartModeActive ||
		a.TabsSelected != b.TabsSelected ||
		a.CreatedCount != b.CreatedCount ||
		a.SavedCount != b.SavedCount ||
		a.AlbumsCount != b.AlbumsCount ||
		a.AlbumsLoading != b.AlbumsLoading ||
		a.BottomInset != b.BottomInset ||
		a.ClipRight != b.ClipRight ||
		a.Dark != b.Dark ||
		a.AccentHex != b.AccentHex ||
		a.ReduceMotion != b.ReduceMotion ||
		a.ReduceTransparency != b.ReduceTransparency ||
		a.HighContrast != b.HighContrast ||
		len(a.Created) != len(b.Created) ||
		len(a.Saved) != len(b.Saved) ||
		len(a.Albums) != len(b.Albums) {
		return false
	}
	for i := range a.Created {
		if a.Created[i] != b.Created[i] {
			return false
		}
	}
	for i := range a.Saved {
		if a.Saved[i] != b.Saved[i] {
			return false
		}
	}
	for i := range a.Albums {
		if a.Albums[i] != b.Albums[i] {
			return false
		}
	}
	return true
}

func surfacesEqual(a, b SurfacesState) bool {
	if a.Visible != b.Visible ||
		a.ClipRight != b.ClipRight ||
		a.Dark != b.Dark ||
		a.AccentHex != b.AccentHex ||
		a.ReduceMotion != b.ReduceMotion ||
		a.ReduceTransparency != b.ReduceTransparency ||
		a.HighContrast != b.HighContrast ||
		len(a.Items) != len(b.Items) {
		return false
	}
	for i := range a.Items {
		ai, bi := &a.Items[i], &b.Items[i]
		if ai.ID != bi.ID || ai.Kind != bi.Kind || ai.Rect != bi.Rect || ai.Radius != bi.Radius ||
			ai.OnDark != bi.OnDark || ai.Symbol != bi.Symbol || ai.Label != bi.Label ||
			ai.Disabled != bi.Disabled || len(ai.Actions) != len(bi.Actions) {
			return false
		}
		for j := range ai.Actions {
			if ai.Actions[j] != bi.Actions[j] {
				return false
			}
		}
	}
	return true
}

func topBarsEqual(a, b TopBarState) bool {
	if a.Visible != b.Visible ||
		a.OnDark != b.OnDark ||
		a.Sorting != b.Sorting ||
		a.SortSending != b.SortSending ||
		a.BackTitle != b.BackTitle ||
		a.LeftKind != b.LeftKind ||
		a.Title != b.Title ||
		a.RightKind != b.RightKind ||
		a.RightDisabled != b.RightDisabled ||
		a.RightLabel != b.RightLabel ||
		a.SwipeProgress != b.SwipeProgress ||
		a.OffsetX != b.OffsetX ||
		a.ClipRight != b.ClipRight ||
		a.SegmentSelected != b.SegmentSelected ||
		a.Dark != b.Dark ||
		a.AccentHex != b.AccentHex ||
		a.ReduceMotion != b.ReduceMotion ||
		a.ReduceTransparency != b.ReduceTransparency ||
		a.HighContrast != b.HighContrast {
		return false
	}
	if len(a.SegmentItems) != len(b.SegmentItems) || len(a.SegmentBadges) != len(b.SegmentBadges) {
		return false
	}
	for i := range a.SegmentItems {
		if a.SegmentItems[i] != b.SegmentItems[i] {
			return false
		}
	}
	for i := range a.SegmentBadges {
		if a.SegmentBadges[i] != b.SegmentBadges[i] {
			return false
		}
	}
	return menuSpecsEqual(a.RightMenu, b.RightMenu)
}

func playersEqual(a, b PlayerState) bool {
	am, bm := a.MoreMenu, b.MoreMenu
	a.MoreMenu, b.MoreMenu = nil, nil
	if a != b {
		return false
	}
	return menuSpecsEqual(am, bm)
}

func menuSpecsEqual(a, b *MenuSpec) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Title != b.Title || a.Subtitle != b.Subtitle || a.CoverURL != b.CoverURL {
		return false
	}
	return menuItemsEqual(a.Items, b.Items)
}

func menuItemsEqual(a, b []MenuItem) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID ||
			a[i].Title != b[i].Title ||
			a[i].Subtitle != b[i].Subtitle ||
			a[i].Symbol != b[i].Symbol ||
			a[i].Checked != b[i].Checked ||
			a[i].Disabled != b[i].Disabled ||
			a[i].Destructive != b[i].Destructive ||
			a[i].Inline != b[i].Inline ||
			!menuItemsEqual(a[i].Children, b[i].Children) {
			return false
		}
	}
	return true
}

// ScrollMinimizer tracks a Go scroll container's vertical movement and decides
// when the Apple Music bottom dock should collapse into its .inline liquid-fused
// layout (matching UITabBarMinimizeBehavior.onScrollDown) and when it should
// expand back to .regular.
type ScrollMinimizer struct {
	routeKey string
	lastY    float32
	accum    float32
	inline   bool
	seeded   bool
}

const (
	minimizeDownThreshold float32 = 28
	minimizeUpThreshold   float32 = 20
	minimizeMinOffset     float32 = 44
	minimizeTopRestore    float32 = 16
	minimizeMinRange      float32 = 120
)

// Inline reports whether the dock is currently minimized inline.
func (m *ScrollMinimizer) Inline() bool { return m.inline }

// SetInline forces the inline state (for example when tapping the collapsed tab orb).
func (m *ScrollMinimizer) SetInline(inline bool) {
	m.inline = inline
	m.accum = 0
}

// Update advances the minimizer with the active page's scroll position and
// scrollable range. It returns the resulting inline state.
func (m *ScrollMinimizer) Update(routeKey string, y, maxY float32, eligible bool) bool {
	if !eligible || maxY < minimizeMinRange {
		m.routeKey = routeKey
		m.lastY = y
		m.accum = 0
		m.inline = false
		m.seeded = true
		return false
	}
	if !m.seeded || routeKey != m.routeKey {
		m.routeKey = routeKey
		m.lastY = y
		m.accum = 0
		m.inline = false
		m.seeded = true
		return false
	}
	if y <= minimizeTopRestore {
		m.lastY = y
		m.accum = 0
		m.inline = false
		return false
	}
	dy := y - m.lastY
	m.lastY = y
	if math.Abs(float64(dy)) < 0.25 {
		return m.inline
	}
	// Reset accumulation when scroll direction flips so tiny reversals feel immediate.
	if (dy > 0 && m.accum < 0) || (dy < 0 && m.accum > 0) {
		m.accum = 0
	}
	m.accum += dy
	if !m.inline && y >= minimizeMinOffset && m.accum >= minimizeDownThreshold {
		m.inline = true
		m.accum = 0
	} else if m.inline && m.accum <= -minimizeUpThreshold {
		m.inline = false
		m.accum = 0
	}
	return m.inline
}

// FormatHex formats an RGB color as #RRGGBB for Swift.
func FormatHex(r, g, b uint8) string {
	return fmt.Sprintf("#%02x%02x%02x", r, g, b)
}
