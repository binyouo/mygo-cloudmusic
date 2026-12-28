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

// oceanBleedCover paints a deep-blue sea with bright wave highlights and a small
// bright subject near the middle, resembling an ocean album cover for bleed previews.
func oceanBleedCover() *image.RGBA {
	const n = 256
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		fy := float32(y) / n
		for x := 0; x < n; x++ {
			fx := float32(x) / n
			// Bright sky-tinted sea near the top, deep ocean blue at the foot.
			wave := float32(0.08) * float32(((x*7+y*13)%29)-14) / 14
			r := clamp01(0.08*(1-fy) + 0.03 + wave*0.4)
			g := clamp01(0.36*(1-fy) + 0.14 + wave*0.7)
			b := clamp01(0.62*(1-fy) + 0.28 + wave)
			// Diving board extending from the right to the center.
			if y >= 134 && y <= 144 && x >= 118 {
				r, g, b = 0.90, 0.93, 0.97
			}
			// Small subject seated at the end of the board.
			dx, dy := fx-0.46, fy-0.48
			if dx*dx+dy*dy < 0.0022 {
				r, g, b = 0.85, 0.88, 0.92
			}
			img.SetRGBA(x, y, color.RGBA{
				R: uint8(r * 255),
				G: uint8(g * 255),
				B: uint8(b * 255),
				A: 255,
			})
		}
	}
	return img
}

func bleedTestApp(animated bool) (*app, *ui.Tester) {
	a := newTestApp()
	a.phone = true
	a.settings = defaultSettings()
	img := oceanBleedCover()
	tr := netease.Track{
		ID:       42,
		Name:     "SOS",
		Duration: 180000,
		Album:    netease.Album{PicURL: "bleed-cover.webp"},
		Artists:  []netease.Artist{{Name: "SZA"}},
	}
	key := netease.Sized(tr.Album.PicURL, 600)
	art := &artwork{bmp: ui.NewBitmap(img), tint: dominantColor(img)}
	bd := *art
	bd.backdrop = ui.NewBitmap(blurImage(img))
	if animated {
		anim := &coverAnimation{shown: -1}
		anim.add(img, 80*time.Millisecond)
		anim.add(img, 80*time.Millisecond)
		bd.animation = anim
	}
	a.art.art[key], a.art.art[key+"#backdrop"] = art, &bd
	a.pl.Cue([]netease.Track{tr})
	tt := ui.NewTester(a.view, 390, 844)
	tt.SetDark(true)
	tt.Advance(time.Second)
	tt.Frame()
	return a, tt
}

// The reflection strip fades in across the cover's bottom band and mirrors the
// cover upside down from the seam, keeping the bottom hue right below the seam.
func TestBleedStripReflectsBottom(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		c := color.RGBA{R: 220, G: 40, B: 40, A: 255}
		if y >= 32 {
			c = color.RGBA{R: 30, G: 80, B: 220, A: 255}
		}
		for x := 0; x < 64; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	strip := bleedStrip(img)
	if strip.Bounds().Dx() != bleedW || strip.Bounds().Dy() != bleedBand+bleedMirror {
		t.Fatalf("strip size = %v, want %dx%d", strip.Bounds(), bleedW, bleedBand+bleedMirror)
	}
	if topA := strip.RGBAAt(bleedW/2, 0).A; topA > 40 {
		t.Fatalf("band top alpha = %d, want near transparent", topA)
	}
	seam := strip.RGBAAt(bleedW/2, bleedBand)
	if seam.A != 255 || seam.B <= seam.R {
		t.Fatalf("seam pixel = %+v, want opaque blue reflection of bottom half", seam)
	}
	foot := strip.RGBAAt(bleedW/2, bleedBand+bleedMirror-1)
	if foot.A != 255 || foot.R <= foot.B {
		t.Fatalf("foot pixel = %+v, want opaque red reflection of top half", foot)
	}
}

// A motion cover on the phone's portrait cover page displays full bleed across
// the window top, pauses the living backdrop, opens lyrics on tap, and falls
// back to the card when motion is disabled or the cover is still.
func TestPhoneBleedCoverBehavior(t *testing.T) {
	a, tt := bleedTestApp(true)
	tapPhone(t, tt, "打开正在播放")
	tt.Advance(700 * time.Millisecond)
	tt.Frame()

	if !a.phoneCoverBleed {
		t.Fatal("motion cover did not enter full-bleed mode")
	}
	wantCover, _ := bleedRects(390, 844)
	if a.phoneCoverRect.X != 0 || a.phoneCoverRect.Y != 0 || a.phoneCoverRect.W != wantCover.W || absf(a.phoneCoverRect.H-wantCover.H) > 0.5 {
		t.Fatalf("full-bleed cover rect = %+v, want %+v", a.phoneCoverRect, wantCover)
	}
	if a.livingBackdrop(a.npArt, true, false, false) {
		t.Fatal("living backdrop stayed active while full-bleed cover was showing")
	}
	// The grabber sits above the full-bleed cover and stays hittable.
	if handle, ok := tt.Find("关闭正在播放"); !ok || handle.W <= 0 || handle.H <= 0 {
		t.Fatalf("grabber handle missing over full-bleed cover: ok=%v rect=%+v", ok, handle)
	}

	// Tapping the full-bleed cover opens lyrics and exits full-bleed mode.
	tapPhone(t, tt, "专辑封面")
	tt.Frame()
	if !a.phoneDetails || a.phoneCoverBleed {
		t.Fatalf("after tapping bleed cover: details=%v bleed=%v, want true/false", a.phoneDetails, a.phoneCoverBleed)
	}
	if !a.livingBackdrop(a.npArt, true, false, false) {
		t.Fatal("living backdrop did not resume in lyrics view")
	}

	// Returning to the cover page with MotionArtwork off keeps the centered card.
	a.phoneDetails = false
	a.settings.MotionArtwork = false
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if a.phoneCoverBleed {
		t.Fatal("full-bleed stayed active with MotionArtwork disabled")
	}
	if a.phoneCoverRect.X <= 0 || a.phoneCoverRect.W >= 390 {
		t.Fatalf("card cover rect = %+v, want inset card", a.phoneCoverRect)
	}

	// A static cover stays a floating card even with MotionArtwork on.
	a2, tt2 := bleedTestApp(false)
	tapPhone(t, tt2, "打开正在播放")
	tt2.Advance(700 * time.Millisecond)
	tt2.Frame()
	if a2.phoneCoverBleed {
		t.Fatal("static cover entered full-bleed mode")
	}
}

// With NM_FRAMES set, saves full-bleed motion cover frames alongside the
// standard card for visual inspection.
func TestPhoneBleedFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	save := func(name string, tt *ui.Tester) {
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}

	a, tt := bleedTestApp(true)
	tapPhone(t, tt, "打开正在播放")
	tt.Advance(120 * time.Millisecond)
	tt.Frame()
	save("bleed-open-120ms.png", tt)
	tt.Advance(800 * time.Millisecond)
	tt.Frame()
	save("bleed-settled.png", tt)

	tapPhone(t, tt, "专辑封面")
	tt.Advance(450 * time.Millisecond)
	tt.Frame()
	save("bleed-lyrics.png", tt)
	_ = a

	_, ttStd := bleedTestApp(false)
	tapPhone(t, ttStd, "打开正在播放")
	ttStd.Advance(900 * time.Millisecond)
	ttStd.Frame()
	save("standard-settled.png", ttStd)
}
