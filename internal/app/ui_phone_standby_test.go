package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// dismissPhoneStandby taps the open margin outside the card, the way out of
// the standby display, once it shows.
func dismissPhoneStandby(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if _, ok := tt.Find("待机显示"); !ok {
		return
	}
	if touch, ok := any(tt).(interface {
		FingerDown(float32, float32)
		FingerUp(float32, float32)
	}); ok {
		touch.FingerDown(14, 14)
		touch.FingerUp(14, 14)
	} else {
		tt.ClickAt(14, 14)
	}
	tt.Frame()
	if _, ok := tt.Find("待机显示"); ok {
		t.Fatal("a tap outside the card did not put the standby display away")
	}
}

// Landscape with a song on brings up the standby card; portrait does not,
// and a tap outside it stays dismissed until the phone leaves landscape.
func TestPhoneStandbyLandscapeLifecycle(t *testing.T) {
	a := newTestApp()
	a.phone = true
	a.pl.Cue([]netease.Track{{ID: 11, Name: "第一首", Duration: 90000}})
	tt := ui.NewTester(a.view, 390, 844)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.SetInsets(59, 0, 34, 0)
	tt.Frame()
	if _, ok := tt.Find("待机显示"); ok {
		t.Fatal("the standby display showed in portrait")
	}

	tt.SetSize(844, 390)
	tt.SetInsets(0, 47, 21, 47)
	tt.Frame()
	if _, ok := tt.Find("待机显示"); !ok {
		t.Fatal("landscape with a song did not bring up the standby display")
	}
	if _, ok := tt.Find("待机时钟"); !ok {
		t.Fatal("the standby display lost its clock")
	}

	dismissPhoneStandby(t, tt)
	tt.Frame()
	if _, ok := tt.Find("待机显示"); ok {
		t.Fatal("the standby display came back while still in landscape")
	}

	tt.SetSize(390, 844)
	tt.SetInsets(59, 0, 34, 0)
	tt.Frame()
	tt.SetSize(844, 390)
	tt.SetInsets(0, 47, 21, 47)
	tt.Frame()
	if _, ok := tt.Find("待机显示"); !ok {
		t.Fatal("the standby display did not return on the next landscape")
	}
}

// standbyTap taps the control named label inside the standby card, where
// the mini player beneath can name a button the same.
func standbyTap(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	card, ok := tt.Find("待机显示")
	if !ok {
		t.Fatal("the standby display is not up")
	}
	var box ui.Rect
	found := false
	for _, info := range tt.AccessAll() {
		b := info.Bounds
		if info.Name != label || b.W == 0 {
			continue
		}
		if b.X >= card.X && b.Y >= card.Y && b.X+b.W <= card.X+card.W && b.Y+b.H <= card.Y+card.H {
			box, found = b, true
		}
	}
	if !found {
		t.Fatalf("missing standby control %q", label)
	}
	x, y := box.X+box.W/2, box.Y+box.H/2
	if touch, ok := any(tt).(interface {
		FingerDown(float32, float32)
		FingerUp(float32, float32)
	}); ok {
		touch.FingerDown(x, y)
		touch.FingerUp(x, y)
		return
	}
	tt.ClickAt(x, y)
}

// The standby card plays, pauses, skips and seeks to the lyric tapped.
func TestPhoneStandbyCardControls(t *testing.T) {
	a := newTestApp()
	a.phone = true
	a.pl.Cue([]netease.Track{{ID: 11, Name: "第一首", Duration: 90000}, {ID: 22, Name: "第二首", Duration: 90000}})
	a.pl.SetLyrics(lyrics.Build("[00:00]第一句\n[00:16]第二句\n[00:30]第三句\n[00:45]第四句", "", ""))
	a.pl.Hold(18 * time.Second)
	tt := ui.NewTester(a.view, 844, 390)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.SetInsets(0, 47, 21, 47)
	tt.Frame()

	standbyTap(t, tt, "第二句")
	if a.pl.Position() != 16*time.Second {
		t.Fatalf("tapping the standby lyric left playback at %v", a.pl.Position())
	}
	standbyTap(t, tt, "下一首")
	if a.pl.Current().ID != 22 {
		t.Fatal("the standby next button did not change the track")
	}
	standbyTap(t, tt, "播放/暂停")
	if a.pl.Playing() {
		t.Fatal("the standby pause button did not pause")
	}
	standbyTap(t, tt, "播放/暂停")
	if !a.pl.Playing() {
		t.Fatal("the standby play button did not resume")
	}
}

// An episode or a song without timed lyrics leaves the card's middle to the
// controls instead of showing a placeholder line.
func TestPhoneStandbyNoLyricsOmitsBlock(t *testing.T) {
	a := newTestApp()
	a.phone = true
	a.pl.Cue([]netease.Track{{ID: 11, Name: "单集", Duration: 90000, ProgramID: 5}})
	a.pl.Hold(3 * time.Second)
	tt := ui.NewTester(a.view, 844, 390)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.SetInsets(0, 47, 21, 47)
	tt.Frame()
	for _, label := range []string{"待机显示", "上一首", "下一首"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("the standby card lost %q without lyrics", label)
		}
	}
}
