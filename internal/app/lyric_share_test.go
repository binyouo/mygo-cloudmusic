package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// lyricShareApp is a dark phone on the lyrics pane of the player, a song
// with eight lines two seconds apart.
func lyricShareApp() (*app, *ui.Tester, []string) {
	a := newTestApp()
	a.phone = true
	a.settings = defaultSettings()
	a.settings.LyricsBlur = false
	tr := netease.Track{ID: 7, Name: "测试歌曲", Duration: 200000,
		Album:   netease.Album{PicURL: "morph-cover.jpg"},
		Artists: []netease.Artist{{Name: "测试歌手"}}}
	key := netease.Sized(tr.Album.PicURL, 600)
	art := &artwork{bmp: ui.NewBitmap(morphCover()), tint: dominantColor(morphCover())}
	bd := *art
	bd.backdrop = ui.NewBitmap(blurImage(morphCover()))
	a.art.art[key], a.art.art[key+"#backdrop"] = art, &bd
	a.pl.Cue([]netease.Track{tr})
	names := []string{"第一句歌词", "第二句歌词", "第三句歌词", "第四句歌词", "第五句歌词", "第六句歌词", "第七句歌词", "第八句歌词"}
	var lrc string
	for i, name := range names {
		lrc += fmt.Sprintf("[00:%02d.00]%s\n", 2*i, name)
	}
	lines := lyrics.Build(lrc, "", "")
	for i := range lines {
		lines[i].End = lines[i].At + 2*time.Second
	}
	a.pl.SetLyrics(lines)
	a.nowPlaying, a.npPane, a.phoneDetails = true, paneLyrics, true
	tt := ui.NewTester(a.view, 390, 844)
	tt.SetDark(true)
	a.pl.Hold(0)
	tt.Advance(time.Second)
	tt.Frame()
	return a, tt, names
}

// tapLine taps a lyric line through its label.
func tapLine(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	b, ok := tt.Find(label)
	if !ok {
		t.Fatalf("%q is not shown", label)
	}
	tt.FingerDown(b.X+30, b.Y+b.H/2)
	tt.FingerUp(b.X+30, b.Y+b.H/2)
	tt.Frame()
}

// A long-press on a lyric line opens Apple's lyric share selection with
// that line chosen and the share pill up; taps extend it, a third tap
// replaces it, and sharing hands the chosen lines to the share sheet with
// the song's page and ends the mode.
func TestPhoneLyricShareSelection(t *testing.T) {
	a, tt, names := lyricShareApp()

	// Long-press the second line: the mode opens with it chosen.
	box, ok := tt.Find(names[1])
	if !ok {
		t.Fatalf("%q is not shown", names[1])
	}
	tt.FingerDown(box.X+30, box.Y+box.H/2)
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	tt.FingerUp(box.X+30, box.Y+box.H/2)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if len(a.lyricPaneState.shareSel) != 1 || a.lyricPaneState.shareSel[0] != 1 {
		t.Fatalf("the long-press did not choose the line: %v", a.lyricPaneState.shareSel)
	}
	if _, ok := tt.Find("分享歌词"); !ok {
		t.Fatal("the share pill is not up")
	}

	// A tap past the last choice joins the selection.
	tapLine(t, tt, names[3])
	if len(a.lyricPaneState.shareSel) != 2 {
		t.Fatalf("the second line did not join: %v", a.lyricPaneState.shareSel)
	}

	// A third tap replaces the selection, Apple keeps two lines at most.
	tapLine(t, tt, names[4])
	if len(a.lyricPaneState.shareSel) != 1 || a.lyricPaneState.shareSel[0] != 4 {
		t.Fatalf("the third tap did not replace: %v", a.lyricPaneState.shareSel)
	}

	// Tapping a chosen line lets it go; the mode ends when none are left.
	tapLine(t, tt, names[4])
	if len(a.lyricPaneState.shareSel) != 0 {
		t.Fatalf("tapping the chosen line did not let it go: %v", a.lyricPaneState.shareSel)
	}
	if _, ok := tt.Find("分享歌词"); ok {
		t.Fatal("the share pill stayed up with no lines chosen")
	}

	// A quick tap (no long-press) still seeks, not selects.
	tapLine(t, tt, names[2])
	if len(a.lyricPaneState.shareSel) != 0 {
		t.Fatalf("a plain tap opened the selection: %v", a.lyricPaneState.shareSel)
	}
	if pos := a.pl.Position(); pos != 4*time.Second {
		t.Fatalf("the plain tap did not seek to the line: at %v", pos)
	}
}

// Cancelling the selection leaves the mode, and sharing hands the chosen
// verse and the song link to the system share sheet.
func TestPhoneLyricShareRunAndCancel(t *testing.T) {
	a, tt, names := lyricShareApp()

	box, ok := tt.Find(names[1])
	if !ok {
		t.Fatalf("%q is not shown", names[1])
	}
	tt.FingerDown(box.X+30, box.Y+box.H/2)
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	tt.FingerUp(box.X+30, box.Y+box.H/2)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	tapLine(t, tt, names[3])

	// Sharing hands the verse in order with the song's page, and closes
	// the mode as the sheet rises.
	calls := make(chan mygo.ShareOptions, 1)
	old := startShareSheet
	startShareSheet = func(o mygo.ShareOptions) error {
		calls <- o
		return nil
	}
	defer func() { startShareSheet = old }()
	share, ok := tt.Find("分享歌词")
	if !ok {
		t.Fatal("the share capsule is not up")
	}
	tt.FingerDown(share.X+share.W/2, share.Y+share.H/2)
	tt.FingerUp(share.X+share.W/2, share.Y+share.H/2)
	call := <-calls
	if call.Text != names[1]+"\n"+names[3] {
		t.Fatalf("the shared verse is %q", call.Text)
	}
	if call.URL != "https://music.163.com/song?id=7" {
		t.Fatalf("the shared link is %q", call.URL)
	}
	if len(a.lyricPaneState.shareSel) != 0 {
		t.Fatalf("the selection stayed on after sharing: %v", a.lyricPaneState.shareSel)
	}

	// A fresh selection cancels from the pill and from the tail space.
	box, _ = tt.Find(names[2])
	tt.FingerDown(box.X+30, box.Y+box.H/2)
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	tt.FingerUp(box.X+30, box.Y+box.H/2)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	cancel, ok := tt.Find("取消歌词分享")
	if !ok {
		t.Fatal("the cancel capsule is not up")
	}
	tt.FingerDown(cancel.X+cancel.W/2, cancel.Y+cancel.H/2)
	tt.FingerUp(cancel.X+cancel.W/2, cancel.Y+cancel.H/2)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if len(a.lyricPaneState.shareSel) != 0 {
		t.Fatalf("cancel did not clear the selection: %v", a.lyricPaneState.shareSel)
	}
	if _, ok := tt.Find("分享歌词"); ok {
		t.Fatal("the pill stayed up after cancel")
	}
}

// With NM_FRAMES set, saves the lyric share selection frames to look at:
// the lyrics at rest, one line chosen, two, after a replace, after cancel.
func TestPhoneLyricShareFrames(t *testing.T) {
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
	_, tt, names := lyricShareApp()
	save("share-0-normal.png", tt)

	longPress := func(label string) {
		b, ok := tt.Find(label)
		if !ok {
			t.Fatalf("%q is not shown", label)
		}
		tt.FingerDown(b.X+30, b.Y+b.H/2)
		tt.Advance(600 * time.Millisecond)
		tt.Frame()
		tt.FingerUp(b.X+30, b.Y+b.H/2)
		tt.Advance(400 * time.Millisecond)
		tt.Frame()
	}
	longPress(names[1])
	save("share-1-one.png", tt)
	tapLine(t, tt, names[3])
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	save("share-2-two.png", tt)
	tapLine(t, tt, names[4])
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	save("share-3-replace.png", tt)
	cancel, ok := tt.Find("取消歌词分享")
	if !ok {
		t.Fatal("the cancel capsule is not up")
	}
	tt.FingerDown(cancel.X+cancel.W/2, cancel.Y+cancel.H/2)
	tt.FingerUp(cancel.X+cancel.W/2, cancel.Y+cancel.H/2)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	save("share-4-cancel.png", tt)
}
