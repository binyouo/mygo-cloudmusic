package app

import (
	"image"

	"github.com/egoist/mygo/ui"
)

// A motion cover on the phone fills Now Playing edge to edge, as Apple
// Music shows a tall motion asset (MediaCoreUI's FullScreenArtworkView,
// "full bleed art"): the cover across the top of the window, and under it
// its reflection — MirroredVideoView, flipped and stretched by
// mirrorStretchFactor, then MaterialRenderer's resize, gaussian blur and
// "Reflect, saturate + scrim" passes — that the controls sit on. The last
// stretch of the cover melts into that reflection through a band blurred
// the same way, so there is no seam.
//
// Each frame of the animation keeps a small strip for this, bleedW pixels
// across: bleedBand rows of the bottom of the cover, fading in from clear,
// and below them bleedMirror rows of the whole cover upside down, all
// blurred as one column so the two meet without an edge.
const (
	bleedW      = 48
	bleedMirror = 48
	bleedBand   = 12 // rows of the cover's last bleedBandPart, at the mirror's scale
	// bleedBandPart is how much of the cover's height the band covers.
	bleedBandPart = float32(bleedBand) / bleedMirror
	// bleedStretch is how much longer the reflection is than what it
	// reflects, as mirrorStretchFactor draws it out.
	bleedStretch = 1.5
	// bleedSaturation is the treatment's saturation, which brings back the
	// color the blur takes out.
	bleedSaturation = 1.3
)

// bleedStrip returns the strip a frame of a motion cover reflects into.
func bleedStrip(frame image.Image) *image.RGBA {
	small := shrink(frame, bleedW)
	const h = bleedBand + bleedMirror
	px := make([][3]float32, bleedW*h)
	for y := range h {
		// The band repeats the cover's bottom rows, top to bottom; the
		// mirror goes back up from its bottom row.
		sy := bleedW - bleedBand + y
		if y >= bleedBand {
			sy = bleedW - 1 - (y-bleedBand)*bleedW/bleedMirror
		}
		for x := range bleedW {
			o := sy*small.Stride + x*4
			px[y*bleedW+x] = [3]float32{float32(small.Pix[o]), float32(small.Pix[o+1]), float32(small.Pix[o+2])}
		}
	}
	tmp := make([][3]float32, len(px))
	for range 3 {
		blurStrip(px, tmp, bleedW, h, 3)
	}
	out := image.NewRGBA(image.Rect(0, 0, bleedW, h))
	for y := range h {
		alpha := float32(1)
		if y < bleedBand {
			// The band comes in from clear at its top to whole at the seam.
			alpha = smoothstep(0, 1, (float32(y)+0.5)/bleedBand)
		}
		for x := range bleedW {
			p := px[y*bleedW+x]
			l := 0.3*p[0] + 0.59*p[1] + 0.11*p[2]
			o := y*out.Stride + x*4
			for c := range 3 {
				v := (l + (p[c]-l)*bleedSaturation) * alpha
				out.Pix[o+c] = uint8(min(255*alpha, max(0, v)))
			}
			out.Pix[o+3] = uint8(255*alpha + 0.5)
		}
	}
	return out
}

// blurStrip blurs px, w×h, by a box of radius r across then down,
// clamping at the edges.
func blurStrip(px, tmp [][3]float32, w, h, r int) {
	inv := 1 / float32(2*r+1)
	for y := range h {
		for x := range w {
			var s [3]float32
			for k := -r; k <= r; k++ {
				p := px[y*w+min(w-1, max(0, x+k))]
				s[0], s[1], s[2] = s[0]+p[0], s[1]+p[1], s[2]+p[2]
			}
			tmp[y*w+x] = [3]float32{s[0] * inv, s[1] * inv, s[2] * inv}
		}
	}
	for y := range h {
		for x := range w {
			var s [3]float32
			for k := -r; k <= r; k++ {
				p := tmp[min(h-1, max(0, y+k))*w+x]
				s[0], s[1], s[2] = s[0]+p[0], s[1]+p[1], s[2]+p[2]
			}
			px[y*w+x] = [3]float32{s[0] * inv, s[1] * inv, s[2] * inv}
		}
	}
}

// bleedRects is where a full-bleed cover goes in a window of w×h: the
// cover across its top, and its reflection below, to the foot. Tall
// phones extend the cover slightly past square toward Apple's 3:4 full
// bleed framing so the melt meets the title, while compact screens stay
// square above the controls.
func bleedRects(w, h float32) (cover, mirror ui.Rect) {
	ch := min(w*1.22, h*0.56)
	if ch < w {
		ch = min(w, h)
	}
	cover = ui.Rect{W: w, H: ch}
	return cover, ui.Rect{Y: cover.H, W: w, H: max(0, h-cover.H)}
}

// bleedStripX returns the horizontal sub-range of a strip that matches
// ui.Cover's center crop when cover is taller than a square image.
func bleedStripX(cover ui.Rect, srcAspect float32) (x, w float32) {
	if cover.W <= 0 || cover.H <= 0 || srcAspect <= 0 {
		return 0, bleedW
	}
	dstAspect := cover.W / cover.H
	if dstAspect < srcAspect {
		vw := bleedW * (dstAspect / srcAspect)
		return (bleedW - vw) * 0.5, vw
	}
	return 0, bleedW
}

// drawBleedBand melts the bottom of cover into the reflection below it.
func drawBleedBand(p *ui.Painter, cover ui.Rect, strip *ui.Bitmap, srcAspect, alpha float32) {
	if strip == nil || alpha <= 0.001 {
		return
	}
	sx, sw := bleedStripX(cover, srcAspect)
	band := ui.Rect{X: cover.X, Y: cover.Y + cover.H*(1-bleedBandPart), W: cover.W, H: cover.H * bleedBandPart}
	p.ImageRegion(strip, ui.Rect{X: sx, W: sw, H: bleedBand}, band, ui.ImageOptions{Tint: white.Alpha(alpha)})
	// The scrim the reflection carries begins over the band.
	p.FillGradient(band, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: ui.RGBA(0, 0, 0, 0), At: 0},
		{Color: ui.RGBA(0, 0, 0, bleedScrimTop*alpha), At: 1},
	}}, 0)
}

// The reflection's black scrim, at the seam and at the foot, so white
// controls read over any cover.
const bleedScrimTop, bleedScrimFoot = 0.2, 0.46

// drawBleedMirror paints the reflection of cover into mirror (the box
// under it). When fillTop is true (while the sheet is morphing and the
// flying cover has not filled the width yet), it also extends the seam's
// blurred tone up behind the cover so no backdrop split shows beside it.
func drawBleedMirror(p *ui.Painter, cover, mirror ui.Rect, strip *ui.Bitmap, srcAspect, alpha float32, fillTop bool) {
	if strip == nil || cover.H <= 0 || alpha <= 0.001 {
		return
	}
	sx, sw := bleedStripX(cover, srcAspect)
	if fillTop && cover.H > 0 {
		p.ImageRegion(strip, ui.Rect{X: sx, Y: bleedBand, W: sw, H: 1}, cover, ui.ImageOptions{Tint: white.Alpha(alpha)})
		p.Fill(cover, ui.RGBA(0, 0, 0, bleedScrimTop*alpha), 0)
	}
	if mirror.H <= 0 {
		return
	}
	// The reflection covers mirror.H of the window with mirror.H/stretch
	// of the cover, from the seam back up it.
	rows := min(bleedMirror, bleedMirror*mirror.H/(cover.H*bleedStretch))
	p.ImageRegion(strip, ui.Rect{X: sx, Y: bleedBand, W: sw, H: rows}, mirror, ui.ImageOptions{Tint: white.Alpha(alpha)})
	p.FillGradient(mirror, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: ui.RGBA(0, 0, 0, bleedScrimTop*alpha), At: 0},
		{Color: ui.RGBA(0, 0, 0, bleedScrimFoot*alpha), At: 1},
	}}, 0)
}

// drawBleedTop darkens the top of a full-bleed cover for the status bar
// and the grabber, as LiveColorAdjustmentsLayer does over the backdrop:
// black .54 at the very top, clear by a fifth of the window.
func drawBleedTop(p *ui.Painter, cover ui.Rect, winH, alpha float32) {
	if alpha <= 0.001 {
		return
	}
	top := ui.Rect{X: cover.X, Y: cover.Y, W: cover.W, H: min(cover.H, winH*0.2)}
	p.FillGradient(top, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: ui.RGBA(0, 0, 0, 0.54*alpha), At: 0},
		{Color: ui.RGBA(0, 0, 0, 0.30*alpha), At: 0.35},
		{Color: ui.RGBA(0, 0, 0, 0.10*alpha), At: 0.7},
		{Color: ui.RGBA(0, 0, 0, 0), At: 1},
	}}, 0)
}

// bleedBitmap is the strip of the animation's frame index, on the GPU.
func (a *coverAnimation) bleedBitmap(index int) *ui.Bitmap {
	if a == nil || index < 0 || index >= len(a.bleeds) {
		return nil
	}
	if a.bleedBmp == nil {
		a.bleedBmp = ui.NewBitmap(a.bleeds[index])
		a.bleedShown = index
	} else if a.bleedShown != index {
		a.bleedBmp.Update(a.bleeds[index])
		a.bleedShown = index
	}
	return a.bleedBmp
}

// phoneBleeds reports whether Now Playing shows art full bleed: a motion
// cover, with motion on, on the phone's cover page. Apple keeps the full
// bleed for motion assets; a still cover stays the floating card.
func (a *app) phoneBleeds(art *artwork, reduced bool) bool {
	return a.phone && a.settings.MotionArtwork && a.settings.PlayerStyle == "" && !reduced &&
		art != nil && !art.failed && art.animation != nil && len(art.animation.bleeds) > 0
}

// bleedArt is the cover Now Playing paints, whose strips the full bleed
// shows.
func (a *app) bleedArt() *artwork {
	if v := a.npVisual.current; v != nil {
		return v
	}
	return a.npArt
}

// bleedAspect returns the aspect ratio (w/h) of art's animated frames,
// defaulting to 1 for square covers.
func bleedAspect(art *artwork) float32 {
	if art != nil && art.animation != nil && len(art.animation.frames) > 0 {
		b := art.animation.frames[0].Bounds()
		if b.Dx() > 0 && b.Dy() > 0 {
			return float32(b.Dx()) / float32(b.Dy())
		}
	}
	return 1
}

// bleedFrame is the strip for the frame of art's animation that shows
// now, advancing it as paintPlayingArtwork does.
func (a *app) bleedFrame(p *ui.Painter, art *artwork) *ui.Bitmap {
	if art == nil || art.animation == nil {
		return nil
	}
	anim := art.animation
	if a.phonePlayerMoving {
		return anim.bleedBitmap(max(0, anim.shown))
	}
	playing := a.pl.Playing()
	index, delay := anim.step(p.Now(), playing)
	if playing && delay > 0 {
		p.After(delay)
	}
	return anim.bleedBitmap(index)
}
