package app

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// Interactive Liquid Glass stays idle after its initial settle and respects ReduceTransparency without panicking.
func TestLiquidGlassIdleAndAccessibility(t *testing.T) {
	a := newTestApp()
	a.phone = true
	a.pl.Cue([]netease.Track{{ID: 1, Name: "春日影", Artists: []netease.Artist{{Name: "MyGO!!!!!"}}}})
	tt := ui.NewTester(a.view, 390, 844)
	tt.SetInsets(47, 0, 34, 0)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	tt.Advance(time.Second)
	if tt.FramePending() {
		t.Fatal("phone dock with Liquid Glass kept requesting frames at rest")
	}
	tt.SetPreferences(ui.Preferences{ReduceTransparency: true, HighContrast: true})
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("ReduceTransparency Liquid Glass kept requesting frames at rest")
	}
}

// With NM_FRAMES set, renders colorful artwork behind the floating Liquid Glass
// dock, mini player, and scrolled top bar in both light and dark modes.
func TestLiquidGlassColorfulFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to inspect Liquid Glass frames")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	makeCover := func(r0, g0, b0, r1, g1, b1 uint8) *artwork {
		img := image.NewRGBA(image.Rect(0, 0, 160, 160))
		for y := range 160 {
			for x := range 160 {
				t := float32(x+y) / 320
				r := uint8(float32(r0)*(1-t) + float32(r1)*t)
				g := uint8(float32(g0)*(1-t) + float32(g1)*t)
				b := uint8(float32(b0)*(1-t) + float32(b1)*t)
				img.SetRGBA(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
			}
		}
		bmp := ui.NewBitmap(img)
		return &artwork{bmp: bmp, backdrop: bmp, tint: ui.RGB(r0, g0, b0)}
	}
	palettes := [][6]uint8{
		{235, 70, 95, 255, 175, 70},
		{45, 130, 230, 120, 220, 200},
		{150, 75, 225, 245, 110, 175},
		{35, 175, 120, 175, 225, 75},
		{245, 115, 55, 225, 55, 125},
		{65, 90, 210, 170, 95, 235},
	}
	for _, dark := range []bool{false, true} {
		a := newTestApp()
		a.phone = true
		a.settings = defaultSettings()
		tracks := make([]netease.Track, 0, 24)
		for i := range 24 {
			key := "cov-" + string(rune('a'+i%len(palettes)))
			c := palettes[i%len(palettes)]
			art := makeCover(c[0], c[1], c[2], c[3], c[4], c[5])
			a.art.art[key] = art
			a.art.art[netease.Sized(key, 300)] = art
			a.art.art[netease.Sized(key, 400)] = art
			a.art.art[netease.Sized(key, 120)] = art
			a.art.art[netease.Sized(key, 600)] = art
			tracks = append(tracks, netease.Track{
				ID:      int64(200 + i),
				Name:    "折射色彩曲目 " + string(rune('A'+i)),
				Artists: []netease.Artist{{Name: "MyGO!!!!!"}},
				Album:   netease.Album{PicURL: key},
			})
		}
		a.playlists[99] = &netease.Playlist{
			ID:       99,
			Name:     "色彩玻璃测试歌单",
			CoverURL: "cov-a",
			Tracks:   tracks,
		}
		a.route = route{page: pagePlaylist, id: 99}
		a.history = []route{{page: pageHome}}
		a.pl.Cue([]netease.Track{tracks[0]})
		tt := ui.NewTester(a.view, 390, 844)
		tt.SetDark(dark)
		tt.SetInsets(47, 0, 34, 0)
		tt.Frame()
		// Scroll partway down so colorful track covers sit behind BOTH the top nav edge and the bottom glass dock.
		tt.Scroll(195, 420, 0, 340)
		tt.Advance(500 * time.Millisecond)
		tt.Frame()
		tt.Frame()

		name := "glass-colorful-light.png"
		if dark {
			name = "glass-colorful-dark.png"
		}
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			f.Close()
			t.Fatal(err)
		}
		f.Close()
	}
}
