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
)

// With NM_FRAMES set, saves the landscape two-column player as it is now.
func TestPhoneWidePlayerFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to inspect the wide player")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	save := func(tt *ui.Tester, name string) {
		t.Helper()
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}

	a := newTestApp()
	a.phone, a.nowPlaying = true, true
	a.pl.Cue([]netease.Track{{ID: 11, Name: "正在播放的歌", Duration: 225000, Album: netease.Album{PicURL: "qa-cover"}, Artists: []netease.Artist{{Name: "歌手甲"}}}, {ID: 22, Name: "第二首", Duration: 200000}})
	a.pl.SetLyrics(lyrics.Build("[00:00]第一句歌词\n[00:16]第二句歌词\n[00:30]第三句歌词\n[00:45]第四句歌词\n[01:00]第五句歌词\n[01:15]第六句歌词\n[01:30]第七句歌词", "", ""))
	a.pl.Hold(18 * time.Second)
	img := image.NewRGBA(image.Rect(0, 0, 160, 160))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{R: 150, G: 60, B: 110, A: 255}), image.Point{}, draw.Src)
	art := &artwork{bmp: ui.NewBitmap(img), backdrop: ui.NewBitmap(img), tint: ui.RGB(150, 60, 110)}
	a.art.art[netease.Sized("qa-cover", 600)+"#backdrop"] = art
	a.art.art[netease.Sized("qa-cover", 600)] = art
	a.art.art[netease.Sized("qa-cover", 120)] = art
	a.art.art["qa-cover"] = art

	tt := ui.NewTester(a.view, 844, 390)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.SetInsets(0, 47, 21, 47)
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	save(tt, "wide-lyrics")

	tapPhone(t, tt, "待播清单")
	tt.Frame()
	save(tt, "wide-queue")
}
