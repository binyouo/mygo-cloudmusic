package app

import (
	"fmt"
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

func testPhoto(w, h int, tint uint8) *artwork {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.RGBA{uint8(255 * x / w), uint8(255 * y / h), tint, 255})
		}
	}
	return &artwork{bmp: ui.NewBitmap(img), used: time.Now()}
}

// A click on a picture of an artist's event opens it whole over the
// desktop window; the buttons and the arrows go through the others, and
// Escape or a click beside the buttons closes it.
func TestEventPhotosOpenOnDesktop(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	e := netease.Event{ID: 5, Time: 1700000000000, User: netease.User{UserID: 34, Nickname: "歌手"}}
	e.Content.Msg = "三张图"
	for i, size := range [][2]int{{600, 900}, {1800, 900}, {300, 200}} {
		pic := netease.EventPicture{SquareURL: fmt.Sprintf("https://x/s%d.jpg", i), OriginURL: fmt.Sprintf("https://x/o%d.jpg", i), Width: size[0], Height: size[1]}
		e.Pictures = append(e.Pictures, pic)
		a.art.art[netease.Sized(pic.SquareURL, 400)] = testPhoto(400, 400, uint8(i*100))
		a.art.art[pic.Whole()] = testPhoto(size[0], size[1], uint8(i*100))
	}
	a.artists[12] = &artistData{
		profile: &netease.ArtistProfile{Artist: netease.Artist{ID: 12, Name: "歌手"}, AccountID: 34},
		events:  []netease.Event{e}, eventsPage: paged{loaded: true},
	}
	a.route, a.artistTab = route{page: pageArtist, id: 12}, artistEvents
	tt := ui.NewTester(a.view, 1264, 778)
	settle := func() {
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
	}
	shot := func(name string) {
		dir := os.Getenv("PHOTOS_SHOTS")
		if dir == "" {
			return
		}
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	settle()
	shot("grid")
	open := func(i int) {
		t.Helper()
		if err := tt.Click(fmt.Sprintf("动态图片 %d", i)); err != nil {
			t.Fatal(err)
		}
		settle()
		if !a.photos.open || a.photos.index != i-1 {
			t.Fatalf("picture %d opened %v at %d", i, a.photos.open, a.photos.index)
		}
	}
	open(1)
	shot("tall")
	if err := tt.Click("下一张图片"); err != nil {
		t.Fatal(err)
	}
	settle()
	if a.photos.index != 1 {
		t.Fatalf("next went to %d", a.photos.index)
	}
	shot("wide")
	for range 3 {
		tt.Key(0, ui.KeyRight)
		settle()
	}
	if a.photos.index != 2 {
		t.Fatalf("the right arrow stopped at %d", a.photos.index)
	}
	shot("small")
	tt.Key(0, ui.KeyLeft)
	settle()
	if a.photos.index != 1 {
		t.Fatalf("the left arrow went to %d", a.photos.index)
	}
	tt.Key(0, ui.KeyEscape)
	settle()
	if a.photos.open {
		t.Fatal("Escape left it open")
	}
	open(3)
	if err := tt.Click("关闭图片预览"); err != nil {
		t.Fatal(err)
	}
	settle()
	if a.photos.open {
		t.Fatal("the close button left it open")
	}
	open(2)
	tt.ClickAt(630, 740)
	settle()
	if a.photos.open || a.route.page != pageArtist {
		t.Fatalf("a click outside: open %v on %+v", a.photos.open, a.route)
	}
	if tt.FramePending() {
		t.Fatal("closed, it keeps asking for frames")
	}

	// While the whole picture loads, the square stands in.
	delete(a.art.art, e.Pictures[0].Whole())
	a.art.fetch = func(string) ([]byte, error) { select {} }
	open(1)
	shot("loading")
	// Leaving the page closes it.
	a.open(route{page: pageHome})
	if a.photos.open {
		t.Fatal("it stayed over another page")
	}
}
