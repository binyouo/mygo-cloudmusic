package app

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

// The drift eases in as the music plays and glides to a stop as it
// pauses; the bass swells and settles.
func TestBackdropDrifts(t *testing.T) {
	var bd backdropCache
	now := time.Unix(0, 0)
	var quiet [player.Bands]float32
	for range 120 {
		now = now.Add(backdropFrame)
		bd.step(now, true, quiet, true)
	}
	if bd.speed != 1 || bd.drift <= 0 {
		t.Fatalf("playing: speed %v, drift %v", bd.speed, bd.drift)
	}
	var loud [player.Bands]float32
	for i := range loud {
		loud[i] = 1
	}
	now = now.Add(backdropFrame)
	bd.step(now, true, loud, true)
	if bd.level.group(0, 6) <= 0.2 {
		t.Errorf("bass %v on a beat", bd.level.group(0, 6))
	}
	moving := true
	for range 120 {
		now = now.Add(backdropFrame)
		moving = bd.step(now, false, quiet, false)
	}
	if moving || bd.speed != 0 {
		t.Errorf("paused: still moving, speed %v", bd.speed)
	}
	at := bd.drift
	now = now.Add(time.Second)
	bd.step(now, false, quiet, false)
	if bd.drift != at {
		t.Error("drifted while paused")
	}
}

// With NM_FRAMES set, saves the fog of a few covers as it drifts,
// and on a beat, one row a cover.
func TestBackdropDriftFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	const w, h = 300, 420
	var rows []*image.RGBA
	for _, q := range []string{"春日影 MyGO", "晴天 周杰伦", "夜に駆ける"} {
		hits, err := netease.Search(q, 1)
		if err != nil || len(hits) == 0 {
			t.Fatal(q, err)
		}
		img, err := fetchImage(netease.Sized(hits[0].Album.PicURL, 600))
		if err != nil {
			t.Fatal(err)
		}
		art := &artwork{tint: dominantColor(img)}
		shots := []struct{ drift, bass float32 }{{0, 0}, {2, 0}, {4, 0}, {4, 0.9}}
		row := image.NewRGBA(image.Rect(0, 0, w*len(shots), h))
		for i, s := range shots {
			tt := ui.NewTester(func(c *ui.Context) {
				ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) { drawFog(p, r, art.tint, s.drift, s.bass) })
			}, w, h)
			tt.Frame()
			shot := tt.Image()
			draw.Draw(row, image.Rect(i*w, 0, (i+1)*w, h), shot, shot.Bounds().Min, draw.Src)
		}
		rows = append(rows, row)
	}
	out := image.NewRGBA(image.Rect(0, 0, rows[0].Bounds().Dx(), h*len(rows)))
	for i, r := range rows {
		draw.Draw(out, image.Rect(0, i*h, r.Bounds().Dx(), (i+1)*h), r, image.Point{}, draw.Src)
	}
	f, _ := os.Create(filepath.Join(dir, "drift.png"))
	defer f.Close()
	png.Encode(f, out)
}

func solidTestArtwork(c color.RGBA) *artwork {
	img := image.NewRGBA(image.Rect(0, 0, 48, 48))
	draw.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
	bmp := ui.NewBitmap(img)
	return &artwork{bmp: bmp, backdrop: bmp, tint: ui.RGB(c.R, c.G, c.B)}
}

func maxChannelDiff(a, b color.RGBA) int {
	abs := func(v int) int {
		if v < 0 {
			return -v
		}
		return v
	}
	return max(
		abs(int(a.R)-int(b.R)),
		max(abs(int(a.G)-int(b.G)), abs(int(a.B)-int(b.B))),
	)
}

// During a track switch or backdrop style switch while the backdrop is still
// crossfading, the lyrics' top and bottom edge fades must blend invisibly into
// the backdrop rather than painting color-shifted bands (previously
// backdropOver drew bd.canvas at o and bd.before at o*before, shifting the
// midpoint by o*(1-o)*before^2*(new-old), and ignored bd.fadeFor).
func TestBackdropOverMatchesCrossfade(t *testing.T) {
	for _, tc := range []struct {
		name            string
		coverTransition bool
		styleSwitch     bool
	}{
		{name: "hard-cut-track-switch", coverTransition: false},
		{name: "fade-track-switch", coverTransition: true},
		{name: "style-switch", coverTransition: false, styleSwitch: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.Fog = false
			a.settings.MotionArtwork = false
			a.settings.CoverTransition = tc.coverTransition
			a.nowPlaying, a.npPane, a.npT = true, paneLyrics, 1

			url1 := "https://example.test/maroon.jpg"
			url2 := "https://example.test/blue.jpg"
			a.art.art[netease.Sized(url1, 600)+"#backdrop"] = solidTestArtwork(color.RGBA{180, 40, 50, 255})
			a.art.art[netease.Sized(url2, 600)+"#backdrop"] = solidTestArtwork(color.RGBA{30, 70, 210, 255})

			tr1 := netease.Track{ID: 101, Name: "Song One", Duration: 180000, Album: netease.Album{PicURL: url1}}
			tr2 := netease.Track{ID: 102, Name: "Song Two", Duration: 180000, Album: netease.Album{PicURL: url2}}
			a.pl.Cue([]netease.Track{tr1})
			a.pl.SetLyrics([]lyrics.Line{
				{At: time.Second, End: 5 * time.Second, Text: "Short"},
			})

			const w, h = 1200, 800
			tt := ui.NewTester(a.view, w, h)
			tt.Frame()
			tt.Advance(2 * time.Second)
			tt.Frame()
			_ = tt.Image()

			if tc.styleSwitch {
				a.settings.Fog = true
				tt.Frame()
				_ = tt.Image()
				tt.Advance(90 * time.Millisecond)
			} else {
				a.pl.Cue([]netease.Track{tr2})
				a.pl.SetLyrics([]lyrics.Line{
					{At: time.Second, End: 5 * time.Second, Text: "Short"},
				})
				tt.Frame()
				_ = tt.Image()
				tt.Advance(120 * time.Millisecond)
			}
			tt.Frame()
			img := tt.Image()
			if a.backdropCache.before == nil {
				t.Fatal("expected backdrop crossfade to be active")
			}

			if tc.styleSwitch {
				// Fog varies horizontally; compare across the vertical seam at the
				// pane's right edge (x = w - 74 inside vs w - 70 outside).
				for y := 60; y < h-30; y += 2 {
					in := img.RGBAAt(w-74, y)
					out := img.RGBAAt(w-70, y)
					if d := maxChannelDiff(in, out); d > 4 {
						t.Fatalf("style-switch fade seam mismatch at y=%d: in-pane %v vs backdrop %v (diff %d)", y, in, out, d)
					}
				}
				return
			}

			// Sample an empty column on the far right of the lyrics pane (well past "Short")
			// and compare against the background just outside the pane's right edge (x = w - 20).
			inPaneX := w - 90
			outsideX := w - 20
			for y := 60; y < h-30; y += 2 {
				in := img.RGBAAt(inPaneX, y)
				out := img.RGBAAt(outsideX, y)
				if d := maxChannelDiff(in, out); d > 2 {
					t.Fatalf("fade band color mismatch at y=%d: in-pane %v vs backdrop %v (diff %d)", y, in, out, d)
				}
			}
		})
	}
}

// During a desktop track switch, the entering lyrics container slides up from
// +12 DIPs and must stay clipped above the bottom edge of lyric-bottom-fade
// rather than peeking out below it.
func TestDesktopLyricsTransitionClipsToBottomFade(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Fog = false
	a.settings.MotionArtwork = false
	a.settings.CoverTransition = false
	a.nowPlaying, a.npPane, a.npT = true, paneLyrics, 1

	url1 := "https://example.test/clip1.jpg"
	url2 := "https://example.test/clip2.jpg"
	a.art.art[netease.Sized(url1, 600)+"#backdrop"] = solidTestArtwork(color.RGBA{40, 40, 60, 255})
	a.art.art[netease.Sized(url2, 600)+"#backdrop"] = solidTestArtwork(color.RGBA{40, 40, 60, 255})

	var many []lyrics.Line
	for i := range 30 {
		at := time.Duration(i) * 3 * time.Second
		many = append(many, lyrics.Line{
			At:          at,
			End:         at + 2500*time.Millisecond,
			Text:        "MMMMMMMMMMMMMMMMMMMMMMMM",
			Translation: "WWWWWWWWWWWWWWWWWWWWWWWW",
		})
	}
	tr1 := netease.Track{ID: 201, Name: "Track A", Duration: 180000, Album: netease.Album{PicURL: url1}}
	tr2 := netease.Track{ID: 202, Name: "Track B", Duration: 180000, Album: netease.Album{PicURL: url2}}
	a.pl.Cue([]netease.Track{tr1})
	a.pl.SetLyrics(many)

	const w, h = 1200, 800
	tt := ui.NewTester(a.view, w, h)
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	_ = tt.Image()
	tt.Advance(time.Second)

	// Switch tracks and inspect right below pane's bottom (h - 44) while Enter Y:12 is active.
	a.pl.Cue([]netease.Track{tr2})
	a.pl.SetLyrics(many)
	tt.Frame()
	tt.Advance(50 * time.Millisecond)
	tt.Frame()

	img := tt.Image()
	// Pane bottom is at h - 44 (Row bottom padding = 44). Nothing from the
	// lyrics column may paint into y in [h-43, h-20].
	for y := h - 43; y <= h-20; y++ {
		ref := img.RGBAAt(w-20, y)
		for x := w / 2; x < w-80; x += 2 {
			got := img.RGBAAt(x, y)
			if d := maxChannelDiff(got, ref); d > 4 {
				t.Fatalf("lyric leaked below bottom fade at (%d,%d): got %v, backdrop %v (diff %d)", x, y, got, ref, d)
			}
		}
	}
}
