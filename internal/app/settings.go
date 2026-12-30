package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"

	"github.com/egoist/mygo"
)

// settings are the listener's choices, kept in settings.json in the user
// data directory.
type settings struct {
	WallpaperIdleSeconds int `json:"wallpaperIdleSeconds"`
	// MenuBarLyrics shows the current lyric and playback controls in macOS's menu bar.
	MenuBarLyrics bool `json:"menuBarLyrics"`
	// MenuBarWidth is the space for lyrics in points, excluding controls.
	MenuBarWidth float64 `json:"menuBarWidth"`
	// Notch shows the quick player around the notch: the listener turns
	// it on.
	Notch bool `json:"notch"`
	// NotchActivity shows the cover and the music's levels beside the
	// notch while music plays, which hides the menu bar there.
	NotchActivity bool `json:"notchActivity"`
	// NotchVirtual keeps a notch of the app's own showing at the top of a
	// display without one; else it shows only while the pointer asks.
	NotchVirtual bool `json:"notchVirtual"`
	// NotchGreeted says the notch showed itself, once, as the first song
	// played (greet).
	NotchGreeted bool `json:"notchGreeted"`
	// Quality is the level of the streams: standard, higher, exhigh,
	// lossless or hires.
	Quality string `json:"quality"`
	// Appearance is light, dark, or system to follow the system.
	Appearance string `json:"appearance"`
	// Smoke makes the progress bars comets trailing smoke as music plays,
	// for a few percent of a core: the listener turns it on.
	Smoke bool `json:"smoke"`
	// LyricsStage shows lyrics on the stage, Folia's style, in Now
	// Playing, rather than scrolling.
	LyricsStage bool `json:"lyricsStage"`
	// LyricsBlur softens inactive lines in the scrolling lyrics pane.
	LyricsBlur bool `json:"lyricsBlur"`
	// StageStyle is how the stage sets its lyrics (stageStyles): empty for
	// Folia's classic, or the id of another of its visualizers.
	StageStyle string `json:"stageStyle,omitempty"`
	// PlayerStyle is how Now Playing shows the song playing
	// (playerStyles): empty for its cover, or a retro player's id.
	PlayerStyle string `json:"playerStyle,omitempty"`
	// StageSparks throws sparks off each word on the stage as it is sung,
	// whatever its style.
	StageSparks bool `json:"stageSparks,omitempty"`
	// Volume is where the volume was left, from 0 to 1.
	Volume float64 `json:"volume"`
	// Normalize evens out the loudness of tracks, by what NetEase
	// measured of each.
	Normalize   bool `json:"normalize"`
	AdaptiveMix bool `json:"adaptiveMix"`
	// MotionArtwork enables animated covers and the flowing album-color background.
	MotionArtwork bool `json:"motionArtwork"`
	// CoverTransition dissolves one song's cover into the next's; off, the
	// new cover shows at once.
	CoverTransition bool `json:"coverTransition"`
	// HotComments shows a song's hot comments in its quiet parts, in
	// place of the lyrics (quietComment): the listener turns it on.
	HotComments bool `json:"hotComments"`
	// Fog fills Now Playing's backdrop with fog of the cover's color,
	// rising and swelling with the bass: an experiment the listener turns
	// on, but for the platforms of fogByDefault.
	Fog bool `json:"fog"`
	// FogChosen says Fog is the listener's choice, or this platform's
	// default (fogByDefault) already applied: versions up to 0.1.28 saved
	// it off for everyone who had never seen the switch.
	FogChosen bool `json:"fogChosen,omitempty"`
	// The landscape player defaults to the same smoky backdrop as the desktop
	// presentation. An override keeps that choice separate from portrait.
	PhoneLandscapeFog *bool `json:"phoneLandscapeFog,omitempty"`
	// PhoneBackdropMotion turns the phone's Now Playing backdrop into the
	// cover come alive; off, it stays the still wash. On unless turned off.
	PhoneBackdropMotion *bool `json:"phoneBackdropMotion,omitempty"`
	// AppIcon is where the app's icon shows on macOS (appIcons); elsewhere
	// it is always in the notification area.
	AppIcon string `json:"appIcon"`
	// Captions writes down episodes as they play, for their captions,
	// once the listener has downloaded the model.
	Captions bool `json:"captions"`
	// CacheMB is how many megabytes the songs kept on disk may take; 0
	// keeps none.
	CacheMB int `json:"cacheMB"`
	// SearchHistory keeps submitted keywords, most recent first.
	SearchHistory []string        `json:"searchHistory,omitempty"`
	Shortcuts     *shortcutConfig `json:"shortcuts,omitempty"`
	// MsgRead is when each private-message thread was last read, by the
	// other account's ID: unread counts older than it stay quiet.
	MsgRead map[int64]int64 `json:"msgRead,omitempty"`
	// NoticeRead is when each message-center notification category was
	// last read, by its stable key.
	NoticeRead map[string]int64 `json:"noticeRead,omitempty"`
	// NoticeSeen is how many unread notifications NetEase still counted in
	// a category when it was last read, by account and category: those
	// stay quiet though NetEase never clears them.
	NoticeSeen map[string]int `json:"noticeSeen,omitempty"`
	// LocalTagsVersion records the one-time reread of legacy MP3 tags.
	LocalTagsVersion int `json:"localTagsVersion,omitempty"`

	path string // where they were loaded from, and are saved to
}

// fogByDefault is whether Now Playing's fog is on until the listener turns
// it off.
var fogByDefault = runtime.GOOS == "windows"

func defaultSettings() settings {
	return settings{Fog: fogByDefault, FogChosen: true, AdaptiveMix: true, MotionArtwork: true, CoverTransition: true, LyricsBlur: true, WallpaperIdleSeconds: 120, MenuBarWidth: 180, NotchActivity: true, Quality: "exhigh", Appearance: "system", Volume: 0.8, Normalize: true, AppIcon: "dock-and-menubar", CacheMB: 2048, Captions: true}
}

func (s settings) playingFog(phone, wide bool) bool {
	if phone && wide {
		return s.PhoneLandscapeFog == nil || *s.PhoneLandscapeFog
	}
	return s.Fog
}

func (s settings) phoneBackdropMotion() bool {
	return s.PhoneBackdropMotion == nil || *s.PhoneBackdropMotion
}

func settingsPath() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "settings.json"), nil
}

// oldName is what the app was called before it took its bundle's name, and
// kept its data under.
const oldName = "网易云音乐"

// moveOldData moves the user data and the song cache kept under oldName to
// the directories of the app's name, unless those hold something already:
// the login, settings and where playback was left go on. It must run before
// anything reads them.
func moveOldData() {
	for _, name := range []mygo.PathName{mygo.PathUserData, mygo.PathCache} {
		dir, err := mygo.App.Path(name)
		if err != nil {
			continue
		}
		moveDir(filepath.Join(filepath.Dir(dir), oldName), dir)
	}
}

// moveDir moves the directory old to dir when dir is empty, as Path made
// it, and old exists.
func moveDir(old, dir string) {
	if old == dir {
		return
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) > 0 {
		return
	}
	if _, err := os.Stat(old); err != nil {
		return
	}
	if os.Remove(dir) == nil {
		if err := os.Rename(old, dir); err != nil {
			os.MkdirAll(dir, 0o700)
		}
	}
}

// loadSettings reads the settings, or returns the defaults.
func loadSettings() settings {
	s := defaultSettings()
	if path, err := settingsPath(); err == nil {
		if b, err := os.ReadFile(path); err == nil {
			s = parseSettings(b)
		}
		s.path = path
	}
	return s
}

func parseSettings(b []byte) settings {
	s := defaultSettings()
	s.FogChosen = false
	json.Unmarshal(b, &s)
	if !s.FogChosen {
		s.Fog = s.Fog || fogByDefault
		s.FogChosen = true
	}
	// Retired fixed-duration choices become AutoMix. Preserve explicit gapless,
	// including preferences saved before adaptiveMix was introduced.
	var previous struct {
		AdaptiveMix      *bool `json:"adaptiveMix"`
		CrossfadeSeconds *int  `json:"crossfadeSeconds"`
	}
	if json.Unmarshal(b, &previous) == nil && previous.CrossfadeSeconds != nil {
		if *previous.CrossfadeSeconds > 0 {
			s.AdaptiveMix = true
		} else if previous.AdaptiveMix == nil && *previous.CrossfadeSeconds == 0 {
			s.AdaptiveMix = false
		}
	}
	return s
}

// save keeps the settings where they were loaded from; defaults that were
// never loaded, as in tests, are not saved.
func (s settings) save() error {
	path := s.path
	if path == "" {
		return nil
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

// setThemeSource applies the appearance through mygo's theme module.
// Tests stub it: it needs the running event loop.
var setThemeSource = mygo.Theme.SetSource

// applyAppearance makes the windows light, dark, or follow the system.
func (s settings) applyAppearance() {
	switch s.Appearance {
	case "light":
		setThemeSource(mygo.ThemeLight)
	case "dark":
		setThemeSource(mygo.ThemeDark)
	default:
		setThemeSource(mygo.ThemeSystem)
	}
}

// qualityLevel is the stream level NetEase names a quality by.
var qualityLevels = []struct{ level, label string }{
	{"standard", "标准（128k）"},
	{"higher", "较高（192k）"},
	{"exhigh", "极高（320k）"},
	{"lossless", "无损（FLAC）"},
	{"hires", "Hi-Res"},
}

// cacheLimits are the sizes the song cache may take, in megabytes.
var cacheLimits = []struct {
	mb    int
	label string
}{
	{0, "关闭"},
	{1024, "1 GB"},
	{2048, "2 GB"},
	{5120, "5 GB"},
	{10240, "10 GB"},
}
