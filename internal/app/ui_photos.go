package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// photoViewer is the pictures of an event open over the desktop window,
// one at a time. The phone has its own (phonePhotoViewer).
type photoViewer struct {
	open  bool
	pics  []netease.EventPicture
	index int
}

// step moves to the picture by places on, staying at the ends.
func (v *photoViewer) step(by int) {
	v.index = max(0, min(v.index+by, len(v.pics)-1))
}

// photoSize fits a picture of w×h into a room, never enlarging it.
func photoSize(w, h, roomW, roomH float32) (float32, float32) {
	if w <= 0 || h <= 0 {
		side := min(roomW, roomH)
		return side, side
	}
	k := min(1, roomW/w, roomH/h)
	return w * k, h * k
}

// photoDialog shows the open picture whole. A click beside its buttons or
// Escape closes it, and the arrows go through the event's others.
func (a *app) photoDialog(c *ui.Context) {
	v := &a.photos
	if len(v.pics) == 0 {
		return
	}
	ui.DialogBase(c.Key("photos"), &v.open, func(backdrop, panel ui.Element) {
		if panel.OverlayShortcut(0, ui.KeyLeft) {
			v.step(-1)
		}
		if panel.OverlayShortcut(0, ui.KeyRight) {
			v.step(1)
		}
		width, height := c.Size()
		top, _ := a.insets(c)
		fade := &ui.Animation{Duration: 160 * time.Millisecond}
		backdrop.Background(ui.RGBA(0, 0, 0, 0.86)).Transition(ui.ElementTransition{Animation: fade, Enter: &ui.Motion{}, Exit: &ui.Motion{}})
		panel.Size(width, height).TextColor(white).Label("图片预览")
		if panel.Clicked() {
			v.open = false
		}

		// The buttons keep to the sides and the count to the bottom, clear
		// of the picture and of the window's own buttons at the top.
		const side, foot = 76, 52
		pic := v.pics[v.index]
		art := a.art.get(pic.Whole(), false)
		bmp := bitmap(art)
		w, h := float32(pic.Width), float32(pic.Height)
		if bmp != nil {
			bw, bh := bmp.Size()
			w, h = float32(bw), float32(bh)
		}
		roomW, roomH := max(80, width-2*side), max(80, height-top-foot)
		w, h = photoSize(w, h, roomW, roomH)
		ui.Box(c.Key(v.index)).Absolute().Left((width-w)/2).Top(top+(roomH-h)/2).Size(w, h).Radius(6).Clip().PassThrough().
			Children(func() {
				if bmp == nil {
					// The grid's copy stands in while the whole one loads.
					a.coverFill(c, pic.SquareURL, 400, 6)
				}
				whole := ui.Box(c.Key("whole")).Fill().PassThrough()
				in := artIn(whole, bmp)
				whole.Children(func() { artImage(c, bmp, 6, in) })
			})
		// The next and the last load ahead.
		for _, i := range []int{v.index - 1, v.index + 1} {
			if i >= 0 && i < len(v.pics) {
				a.art.get(v.pics[i].Whole(), false)
			}
		}

		photoButton(c.Key("close"), iconX, 16, "关闭图片预览").Absolute().Top(top + 6).Right(18).
			OnClick(func() { v.open = false })
		note := ""
		if art != nil && art.failed {
			note = "原图加载失败，稍后自动重试"
		}
		if len(v.pics) > 1 {
			mid := top + (roomH-photoButtonSize)/2
			photoButton(c.Key("prev"), iconBack, 20, "上一张图片").Absolute().Left(18).Top(mid).
				Disabled(v.index == 0).Opacity(photoButtonShown(v.index > 0)).OnClick(func() { v.step(-1) })
			photoButton(c.Key("next"), iconForward, 20, "下一张图片").Absolute().Right(18).Top(mid).
				Disabled(v.index == len(v.pics)-1).Opacity(photoButtonShown(v.index < len(v.pics)-1)).OnClick(func() { v.step(1) })
		}
		ui.Row(c.Key("foot")).Absolute().Left(0).Right(0).Bottom(0).Height(foot).Gap(12).Center().PassThrough().Children(func() {
			if len(v.pics) > 1 {
				ui.Textf(c, "%d / %d", v.index+1, len(v.pics)).FontSize(13).FontWeight(600).FontFeatures("tnum").TextColor(white.Alpha(0.8))
			}
			if note != "" {
				ui.Text(c, note).FontSize(13).TextColor(white.Alpha(0.6))
			}
		})
	})
}

const photoButtonSize = 40

// photoButton is a round button over the dark of the viewer.
func photoButton(c *ui.Context, icon *ui.SVG, size float32, label string) ui.Element {
	b := ui.ButtonBase(c).Size(photoButtonSize, photoButtonSize).Radius(photoButtonSize / 2).Center().Label(label).FocusRing(false)
	bg := white.Alpha(0.14)
	if b.Hovered() {
		bg = white.Alpha(0.26)
	}
	b.Background(bg).Children(func() { ui.Icon(c, icon).Size(size, size).TextColor(white) })
	return b
}

// photoButtonShown dims a button with nowhere to go.
func photoButtonShown(on bool) float32 {
	if on {
		return 1
	}
	return 0.3
}
