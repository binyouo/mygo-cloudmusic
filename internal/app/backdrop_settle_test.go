package app

import (
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// The bands that fade the lyrics into the backdrop follow it to the end of
// a crossfade, though nothing else moves while the song is paused: they
// stayed as the fade's first frame painted them, two bars of the backdrop
// before.
func TestLyricFadesSettleWithPausedBackdrop(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Fog, a.settings.MotionArtwork = false, false
	a.nowPlaying, a.npPane, a.npT = true, paneLyrics, 1
	url := "https://example.test/gray.jpg"
	a.art.art[netease.Sized(url, 600)+"#backdrop"] = solidTestArtwork(color.RGBA{150, 150, 152, 255})
	a.pl.Cue([]netease.Track{{ID: 301, Name: "Song", Duration: 180000, Album: netease.Album{PicURL: url}}})
	a.pl.SetLyrics([]lyrics.Line{{At: time.Second, End: 5 * time.Second, Text: "Short"}})

	const w, h = 1200, 800
	tt := ui.NewTester(a.view, w, h)
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	_ = tt.Image()

	a.settings.MotionArtwork = true
	tt.Frame()
	_ = tt.Image()
	for range 60 {
		tt.Advance(16 * time.Millisecond)
		_ = tt.Image()
	}
	img := tt.Image()
	if a.backdropCache.before != nil {
		t.Fatal("the backdrop did not settle")
	}
	for y := 60; y < h-30; y += 2 {
		in, out := img.RGBAAt(w-74, y), img.RGBAAt(w-70, y)
		if d := maxChannelDiff(in, out); d > 3 {
			t.Fatalf("at y=%d the lyrics' fade is %v over a backdrop of %v", y, in, out)
		}
	}
}
