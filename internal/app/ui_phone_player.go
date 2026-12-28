package app

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

type npCoverMatch struct{ track int64 }

func phonePlayerIsWide(w, h float32) bool {
	return w >= 700 || w >= 560 && w > h
}

// phoneMorph is the sheet's grow out of the mini player's capsule into
// the window, and back: k(now) is how far it is, 0 the capsule, 1 the
// window, on the trajectory the sheet's poses follow.
type phoneMorph struct {
	from, to float64
	at, end  time.Time
	// land is when a close first reaches the capsule: the spring's dip
	// past it draws nothing, so the sheet is done there — waiting for
	// the settle kept the page dead after the cover had landed.
	land   time.Time
	spring ui.SpringOptions
}

var phoneMorphSpring = ui.SpringOptions{Duration: 325 * time.Millisecond, Bounce: 0.2, Precision: 0.002}

func (a *app) phoneStagedPose(c *ui.Context, from, to, drift float32) (ui.Pose, ui.Animation) {
	if c.Preferences().ReduceMotion || a.phoneMiniAxis == phoneAxisY || a.phoneSheetAxis == phoneAxisY ||
		a.phonePullOpen || a.phoneClosingRides {
		return ui.Pose{}, ui.Animation{}
	}
	if !a.phoneStaged && !a.phoneClosing {
		return ui.Pose{}, ui.Animation{}
	}
	k := clamp01(float32(a.phoneMorph.k(c.Now())))
	var fade float32
	if a.phoneClosing {
		// Closing: end-only groups fade out in the first ~30% of travel.
		fade = 1 - smoothstep(0.68, 0.98, k)
	} else {
		// Opening: end-only groups fade in once ~48% of motion completes.
		fade = 1 - smoothstep(max(0.46, from), to, k)
	}
	if fade >= 1 {
		fade = 0.996
	}
	return ui.Pose{Y: drift * fade, Fade: fade}, ui.Animation{Duration: time.Nanosecond}
}

func (a *app) phoneControlsReveal(c *ui.Context) (ui.Pose, ui.Animation) {
	if c.Preferences().ReduceMotion {
		return ui.Pose{}, ui.Animation{}
	}
	hand := a.phoneMiniAxis == phoneAxisY || a.phoneSheetAxis == phoneAxisY ||
		a.phonePullOpen || a.phoneClosingRides
	if !hand && !a.phoneStaged && !a.phoneClosing {
		return ui.Pose{}, ui.Animation{}
	}
	k := clamp01(float32(a.phoneMorph.k(c.Now())))
	var fade float32
	if a.phoneClosing && !hand {
		fade = 1 - smoothstep(0.70, 0.98, k)
	} else {
		fade = 1 - smoothstep(0.50, 0.94, k)
	}
	if fade <= 0 && !hand {
		return ui.Pose{}, ui.Animation{}
	}
	return ui.Pose{Y: 10 * fade, Fade: fade}, ui.Animation{Duration: time.Nanosecond}
}

// phoneContentReveal is the pose the sheet's whole inside rides. A pull or
// a ride drives it by hand — the inside rises with the finger and with the
// spring it handed off to. A tap open stages the portrait's groups instead
// (phoneStagedPose); wide, which has no groups, stages as one. A close
// from rest fades the inside out where it stands; a pull let go short of
// its mark eases home on a timer, the channel carrying it the rest of the
// way.
// phoneDragCard computes the 1:1 downward-dragged player card rect, corner
// radius, and scale from the current pull offset.
func (a *app) phoneDragCard(full ui.Rect) (box ui.Rect, radius, scale float32) {
	dragT := clamp01(a.phonePull.Y / 240)
	scale = lerp(1, 0.82, dragT)
	w, h := full.W*scale, full.H*scale
	box = ui.Rect{
		X: full.X + (full.W-w)*0.5,
		Y: full.Y + a.phonePull.Y*0.58 + (full.H-h)*0.18,
		W: w,
		H: h,
	}
	radius = lerp(0, 32, dragT)
	return box, radius, scale
}

// phoneRectInBox maps a full-screen layout rect affinely into a shrunken or
// translated player card so cover, title, and controls never drift out of it.
func phoneRectInBox(rc, full, box ui.Rect) ui.Rect {
	sx, sy := box.W/max(1, full.W), box.H/max(1, full.H)
	return ui.Rect{
		X: box.X + (rc.X-full.X)*sx,
		Y: box.Y + (rc.Y-full.Y)*sy,
		W: rc.W * sx,
		H: rc.H * sy,
	}
}

func (a *app) phoneContentReveal(c *ui.Context, closing, wide bool) (ui.Pose, ui.Animation) {
	if c.Preferences().ReduceMotion {
		return ui.Pose{}, ui.Animation{}
	}
	winW, winH := c.Size()
	full := ui.Rect{W: winW, H: winH}
	if a.phoneSheetAxis == phoneAxisY && !closing {
		box, _, sc := a.phoneDragCard(full)
		return ui.Pose{X: box.X, Y: box.Y, Scale: sc, Fade: clamp01(a.phonePull.Y/360) * 0.45},
			ui.Animation{Duration: time.Nanosecond}
	}
	if a.phoneDragBox.W > 0 {
		now := c.Now()
		k := float32(a.phoneMorph.k(now))
		if closing {
			u := clamp01(k / max(0.001, a.phoneDragStartK))
			from := a.phonePlatter
			if from.W <= 0 || from.H <= 0 {
				from = ui.Rect{Y: winH, W: winW, H: phoneMiniSize}
			}
			box := phoneMorphRect(from, a.phoneDragBox, u)
			sc := box.W / max(1, full.W)
			return ui.Pose{X: box.X, Y: box.Y, Scale: sc, Fade: 1 - smoothstep(0.65, 0.98, u)},
				ui.Animation{Duration: time.Nanosecond}
		}
		u := clamp01((k - a.phoneDragStartK) / max(0.001, 1-a.phoneDragStartK))
		box := phoneMorphRect(a.phoneDragBox, full, u)
		sc := box.W / max(1, full.W)
		return ui.Pose{X: box.X, Y: box.Y, Scale: sc, Fade: (1 - u) * 0.35},
			ui.Animation{Duration: time.Nanosecond}
	}
	if a.phoneMiniAxis == phoneAxisY || a.phonePullOpen || closing && a.phoneClosingRides {
		k := clamp01(float32(a.phoneMorph.k(c.Now())))
		return ui.Pose{Y: a.phoneMorphTravel(c) * (1 - k), Fade: 1 - smoothstep(0.35, 0.8, k)},
			ui.Animation{Duration: time.Nanosecond}
	}
	if closing || a.phoneStaged {
		if !wide {
			return ui.Pose{}, ui.Animation{}
		}
		k := clamp01(float32(a.phoneMorph.k(c.Now())))
		fade := 1 - smoothstep(0.30, 0.72, k)
		return ui.Pose{Y: 16 * fade, Fade: fade}, ui.Animation{Duration: time.Nanosecond}
	}
	if !a.phoneMorph.settled(c.Now()) {
		delay := time.Duration(150 * float64(time.Millisecond) * (1 - a.phoneMorph.from))
		return ui.Pose{}, ui.Animation{Duration: 180 * time.Millisecond, Delay: delay, Ease: ui.EaseOut}
	}
	return ui.Pose{}, ui.Animation{}
}

// k is how far the sheet is from its capsule to the window at now.
func (m phoneMorph) k(now time.Time) float64 {
	if m.settled(now) {
		return m.to
	}
	return m.from + (m.to-m.from)*m.spring.Progress(now.Sub(m.at))
}

// settled reports whether the sheet's spring has come to rest.
func (m phoneMorph) settled(now time.Time) bool {
	return !now.Before(m.end)
}

// retarget aims the morph at to from where it is now, keeping its
// velocity so a close in the middle of an open does not jump.
func (m *phoneMorph) retarget(to float64, now time.Time) {
	const sample = time.Millisecond
	velocity := (m.k(now.Add(sample)) - m.k(now)) / sample.Seconds()
	m.aim(to, now, float32(velocity))
}

func (m *phoneMorph) aim(to float64, now time.Time, velocity float32) {
	from := float64(clamp01(float32(m.k(now))))
	distance := to - from
	if math.Abs(distance) <= phoneMorphSpring.Precision {
		*m = phoneMorph{to: to}
		return
	}
	spring := phoneMorphSpring
	spring.Velocity = float32(float64(velocity) / distance)
	settle := spring.SettleTime()
	var land time.Time
	if to < from {
		for t := time.Duration(0); t <= settle; t += 2 * time.Millisecond {
			if spring.Progress(t) >= 1 {
				land = now.Add(t)
				break
			}
		}
	}
	*m = phoneMorph{from: from, to: to, at: now, end: now.Add(settle), land: land, spring: spring}
}

func phonePullCommits(distance, velocity, travel float32) bool {
	return distance >= 20 && ui.Project(distance, velocity) >= min(120, travel*0.25)
}

func phoneMorphRect(from, to ui.Rect, progress float32) ui.Rect {
	return ui.Rect{
		X: lerp(from.X, to.X, progress), Y: lerp(from.Y, to.Y, progress),
		W: lerp(from.W, to.W, progress), H: lerp(from.H, to.H, progress),
	}
}

func (a *app) phoneMorphTravel(c *ui.Context) float32 {
	if a.phonePlatter.Y > 0 {
		return a.phonePlatter.Y
	}
	_, height := c.Size()
	return max(1, height-phoneMiniSize)
}

func (a *app) phoneNowPlaying(c *ui.Context, tr *netease.Track) bool {
	winW, winH := c.Size()
	a.npT = 1 // The phone opens a full-screen player without the desktop cover morph.
	art, tint := a.prepareNowPlayingArt(c, tr)
	now, reduced := c.Now(), c.Preferences().ReduceMotion
	if a.phoneOpening {
		if a.phoneMorph.k(now) > 0.005 {
			a.phoneMorph.retarget(1, now)
		} else {
			a.phoneMorph.aim(1, now, 0)
		}
		a.phoneOpening = false
	}
	player := ui.Column(c.Key("phone-playing")).Absolute().Top(0).Left(0).Right(0).Bottom(0).TransformOrigin(0, 0)
	miniPull := a.phoneMiniAxis == phoneAxisY
	if !miniPull && a.phoneSheet == phoneSheetClosed {
		a.phonePartDrag(c, "surface", player, 0)
	}
	closing := a.phoneClosing
	if closing && a.phoneMorph.to != 0 {
		a.phoneMorph.retarget(0, now)
	}
	morph := a.phoneMorph
	if closing {
		if reduced || morph.settled(now) || !morph.land.IsZero() && !now.Before(morph.land) {
			a.closeNowPlaying()
			c.AnimationFrame()
			return true
		}
	}
	if miniPull {
		player.IgnoreInput(true).AccessHidden(true)
	} else if closing {
		player.AccessHidden(true)
	}
	if !reduced && !morph.settled(now) {
		delay := morph.end.Sub(now)
		if closing && !morph.land.IsZero() {
			delay = morph.land.Sub(now)
		}
		c.After(delay)
	}
	moving := miniPull || a.phonePull.Y > 0 || !reduced && !morph.settled(now)
	a.phonePlayerMoving = moving
	if morph.settled(now) && !closing {
		// Home: the tap-open staging and the pull's handoff are spent.
		a.phoneStaged, a.phonePullOpen = false, false
		a.phoneDragBox, a.phoneDragRadius, a.phoneDragStartK, a.phoneDragScale = ui.Rect{}, 0, 0, 1
	}
	from := a.phonePlatter
	if from.W <= 0 || from.H <= 0 {
		from = ui.Rect{Y: winH, W: winW, H: phoneMiniSize}
	}
	a.phoneSurfaceAlpha = 1
	shape := func(r ui.Rect, at time.Time) (box ui.Rect, radius, alpha float32, sheetMoving bool) {
		if reduced {
			a.phoneDragScale = 1
			return r, 0, 1, false
		}
		if a.phoneSheetAxis == phoneAxisY && !closing {
			// 1:1 downward finger drag: panel follows finger and shrinks smoothly toward 0.82.
			box, radius, a.phoneDragScale = a.phoneDragCard(r)
			a.phoneDragBox = box
			a.phoneDragRadius = radius
			alpha = 1
			sheetMoving = true
			return
		}
		a.phoneDragScale = 1
		if a.phoneDragBox.W > 0 {
			k := float32(morph.k(at))
			if closing {
				u := clamp01(k / max(0.001, a.phoneDragStartK))
				box = phoneMorphRect(from, a.phoneDragBox, u)
				radius = lerp(phoneMiniRadius, a.phoneDragRadius, u)
				alpha = smoothstep(0, 0.03, u)
			} else {
				u := clamp01((k - a.phoneDragStartK) / max(0.001, 1-a.phoneDragStartK))
				box = phoneMorphRect(a.phoneDragBox, r, u)
				radius = lerp(a.phoneDragRadius, 0, u)
				alpha = 1
			}
			sheetMoving = !morph.settled(at) || moving
			return
		}
		k := clamp01(float32(morph.k(at)))
		box = phoneMorphRect(from, r, k)
		radius = lerp(phoneMiniRadius, 44, k) * (1 - smoothstep(0.92, 1, k))
		// Keep the expanding panel opaque throughout its rise across the page,
		// stepping clear only at k→0 where it seats onto the mini-player capsule.
		alpha = smoothstep(0, 0.03, k)
		sheetMoving = !morph.settled(at) || moving
		return
	}
	a.phoneGhostLive = moving && !reduced && a.settings.PlayerStyle == "" && a.phoneMiniArt.W > 0
	player.Children(func() {
		surface := ui.Column(c.Key("player-surface")).Fill().TextColor(white)
		a.phonePlayingContent(c, surface, tr, art, tint, shape, closing)
		a.phoneCoverGhost(c, tr, art, morph, shape)
	})
	return moving
}

func (a *app) phoneMorphArtwork(c *ui.Context, box ui.Element, thumbnail bool) {
	if bounds := box.LayoutBounds(); bounds.W > 0 && bounds.H > 0 {
		a.phoneCoverRect, a.phoneCoverThumbnail = bounds, thumbnail
		if a.phoneGhostLive {
			box.Opacity(0)
		}
		return
	}
	if !a.chromeActive {
		a.phoneCoverRect = ui.Rect{}
	}
	if a.phoneGhostLive {
		box.Opacity(0)
		c.AnimationFrame()
	}
}

func (a *app) phoneThumbBitmap(tr *netease.Track) *ui.Bitmap {
	url := tr.Album.PicURL
	if bmp := bitmap(a.art.get(netease.Sized(url, 120), false)); bmp != nil {
		return bmp
	}
	return bitmap(a.art.art[netease.Sized(url, 600)+"#backdrop"])
}

func (a *app) phoneCoverGhost(c *ui.Context, tr *netease.Track, art *artwork, morph phoneMorph, shape func(r ui.Rect, at time.Time) (ui.Rect, float32, float32, bool)) {
	if !a.phoneGhostLive {
		return
	}
	mini, expanded := a.phoneMiniArt, a.phoneCoverRect
	if expanded.W <= 0 || expanded.H <= 0 {
		// First opening frame before phoneMorphArtwork has layout bounds: anchor
		// at the mini thumbnail so the cover never blinks out for a frame.
		expanded = mini
	}
	radius, shadowY, blur, spread, shade := min(18, expanded.W*0.057), float32(18), float32(34), float32(-16), float32(0.30)
	if a.phoneCoverThumbnail {
		radius, shadowY, blur, spread, shade = 8, 4, 12, -5, 0.24
	} else if a.phoneCoverBleed {
		// Full bleed lands square on the window's top, with no shadow and
		// no shrinking on pause.
		radius, shade = 0, 0
	} else if !a.pl.Playing() && a.phoneCoverRect.W > 0 {
		expanded.X += expanded.W * 0.05
		expanded.Y += expanded.H * 0.05
		expanded.W *= 0.9
		expanded.H *= 0.9
		radius, shadowY, blur, spread, shade = radius*0.9, 10, 22, -12, 0.16
	}
	bmp := a.playingArtworkStill(art)
	if bmp == nil {
		bmp = a.playingArtworkStill(a.npArt)
	}
	if bmp == nil || a.phoneCoverThumbnail {
		bmp = a.phoneThumbBitmap(tr)
	}
	miniTitle, fullTitle := a.phoneMiniTitleRect, a.phoneFullTitleRect
	bleed := a.phoneCoverBleed && !a.phoneCoverThumbnail
	miniPlay, fullPlay := a.phoneMiniPlayRect, a.phoneFullPlayRect
	playing := a.pl.Playing()
	miniFg := a.pal.text
	titleSz := a.phoneFullTitleSz
	if titleSz <= 0 {
		titleSz = 26
	}
	titleLayout := a.phoneGhostTitle.layout
	if titleLayout == nil || a.phoneGhostTitle.text != tr.Name || a.phoneGhostTitle.size != titleSz {
		titleLayout = ui.ShapeText(tr.Name, ui.Font{Size: titleSz, Weight: 700}, 0)
		a.phoneGhostTitle.text, a.phoneGhostTitle.size, a.phoneGhostTitle.layout = tr.Name, titleSz, titleLayout
	}
	_, titleH := titleLayout.Size()

	ui.Box(c.Key("cover-ghost")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
		IgnoreInput(true).AccessHidden(true).Draw(func(p *ui.Painter, full ui.Rect) {
		now := p.Now()
		panelBox, panelRadius, panelAlpha, _ := shape(full, now)
		if !morph.settled(now) {
			p.AnimationFrame()
		}
		if panelAlpha <= 0.001 {
			return
		}

		// Compute unified target rects so cover, title, and play button always
		// move inside panelBox without ever freezing or protruding during drags.
		var cBox, tBox, pBox ui.Rect
		var kp, titleScale float32
		hasTitle := miniTitle.W > 0 && fullTitle.W > 0
		hasPlay := miniPlay.W > 0 && fullPlay.W > 0

		switch {
		case a.phoneSheetAxis == phoneAxisY && !a.phoneClosing, !a.phoneClosing && a.phoneDragBox.W > 0:
			// 1:1 downward drag or snapping back open: lock all elements to the card.
			cBox = phoneRectInBox(expanded, full, panelBox)
			if hasTitle {
				tBox = phoneRectInBox(fullTitle, full, panelBox)
			}
			if hasPlay {
				pBox = phoneRectInBox(fullPlay, full, panelBox)
			}
			kp = 1
			titleScale = panelBox.W / max(1, full.W)
		case a.phoneClosing && a.phoneDragBox.W > 0:
			// Closing from a released downward drag: morph smoothly from the
			// exact dragged card positions into the mini-player anchors.
			u := clamp01(float32(morph.k(now)) / max(0.001, a.phoneDragStartK))
			dragCover := phoneRectInBox(expanded, full, a.phoneDragBox)
			cBox = phoneMorphRect(mini, dragCover, u)
			if hasTitle {
				tBox = phoneMorphRect(miniTitle, phoneRectInBox(fullTitle, full, a.phoneDragBox), u)
			}
			if hasPlay {
				pBox = phoneMorphRect(miniPlay, phoneRectInBox(fullPlay, full, a.phoneDragBox), u)
			}
			kp = u
			dragScale := a.phoneDragBox.W / max(1, full.W)
			titleScale = lerp(15.0/titleSz, dragScale, kp)
		default:
			// Standard tap open, pull-up open, or tap close.
			kp = clamp01(float32(morph.k(now)))
			cBox = phoneMorphRect(mini, expanded, kp)
			if hasTitle {
				tBox = phoneMorphRect(miniTitle, fullTitle, kp)
			}
			if hasPlay {
				pBox = phoneMorphRect(miniPlay, fullPlay, kp)
			}
			titleScale = lerp(15.0/titleSz, 1.0, kp)
		}

		alpha := smoothstep(0, 0.04, kp)
		if alpha <= 0.001 {
			return
		}
		p.Clip(panelBox, panelRadius, func() {
			corner := lerp(7, radius*(cBox.W/max(1, expanded.W)), kp)
			p.Shadow(cBox, corner, 0, shadowY*kp, blur*kp, spread*kp, a.phoneCoverShadowColor(shade*kp))
			if bmp == nil {
				p.Fill(cBox, white.Alpha(0.08*alpha), corner)
			}
			p.Clip(cBox, corner, func() {
				paintCoverBitmap(p, cBox, bmp, alpha)
				if bleed {
					// Its foot melts into the reflection and its top dims for the status bar as it lands.
					cur := a.bleedArt()
					drawBleedBand(p, cBox, a.bleedFrame(p, cur), bleedAspect(cur), alpha*kp)
					drawBleedTop(p, cBox, full.H, alpha*kp)
				}
			})

			// Single-node title scale & flight clipped cleanly to its slot.
			if hasTitle {
				col := miniFg.Mix(white, smoothstep(0.05, 0.55, kp)).Alpha(alpha)
				ty := tBox.Y + (tBox.H-titleH*titleScale)*0.5
				p.Clip(tBox, 0, func() {
					p.Transform(ui.Scaling(titleScale, titleScale), tBox.X, ty, func() {
						p.TextLayout(titleLayout, tBox.X, ty, col)
					})
				})
			}

			// Primary play/pause button flight from mini bar to full transport.
			if hasPlay {
				pRad := min(pBox.W, pBox.H) * 0.5
				platterA := 0.93 * smoothstep(0.12, 0.85, kp) * alpha
				if platterA > 0.01 {
					p.Fill(pBox, white.Alpha(platterA), pRad)
				}
				glyphCol := miniFg.Mix(ui.Hex("#17171b"), smoothstep(0.15, 0.85, kp)).Alpha(alpha)
				gSize := min(pBox.W, pBox.H) * 0.42
				cx, cy := pBox.X+pBox.W*0.5, pBox.Y+pBox.H*0.5
				if playing {
					bw := max(2.5, gSize*0.22)
					bh := gSize * 0.82
					gap := gSize * 0.16
					p.Fill(ui.Rect{X: cx - gap - bw, Y: cy - bh*0.5, W: bw, H: bh}, glyphCol, bw*0.4)
					p.Fill(ui.Rect{X: cx + gap, Y: cy - bh*0.5, W: bw, H: bh}, glyphCol, bw*0.4)
				} else {
					var tri ui.Path
					r := gSize * 0.46
					tri.MoveTo(cx-r*0.65, cy-r)
					tri.LineTo(cx+r*0.95, cy)
					tri.LineTo(cx-r*0.65, cy+r)
					tri.Close()
					p.FillPath(&tri, glyphCol)
				}
			}
		})
	})
}

func (a *app) phonePlayerSafeArea(c *ui.Context) (top, right, bottom, left float32) {
	top, right, bottom, left = phoneSafeArea(c)
	if !a.chromeActive {
		return top, right, bottom, left
	}
	winW, winH := c.Size()
	if a.phoneScreenW == winW && a.phoneScreenH == winH &&
		(a.phoneScreenSafe[0] > 0 || a.phoneScreenSafe[1] > 0 || a.phoneScreenSafe[2] > 0 || a.phoneScreenSafe[3] > 0) {
		return a.phoneScreenSafe[0], a.phoneScreenSafe[1], a.phoneScreenSafe[2], a.phoneScreenSafe[3]
	}
	// If rotated while Now Playing is resting open, adopt its fresh safe area.
	if !a.chromeMorphing && winW > 0 && winH > 0 && (top > 0 || right > 0 || bottom > 0 || left > 0) {
		a.phoneScreenSafe = [4]float32{top, right, bottom, left}
		a.phoneScreenW, a.phoneScreenH = winW, winH
	}
	return top, right, bottom, left
}

func (a *app) phonePlayingContent(c *ui.Context, player ui.Element, tr *netease.Track, art *artwork, tint ui.Color, shape func(r ui.Rect, now time.Time) (box ui.Rect, radius, alpha float32, moving bool), closing bool) {
	winW, winH := c.Size()
	top, right, bottom, left := a.phonePlayerSafeArea(c)
	w, h := winW-left-right, winH-top-bottom
	wide := phonePlayerIsWide(w, h)
	accent := tint.Mix(white, 0.45)
	a.drawPlayingBackdrop(c, player, a.npArt, tint, shape)
	isPodcast := tr.ProgramID != 0
	hasText := !isPodcast || a.captionsShown()
	// With room for two columns, keep the panes beside the cover.
	if wide {
		if isPodcast {
			switch a.npPane {
			case paneLyrics, paneStage, paneWall:
				a.npPane = paneProgram
				if a.captionsShown() {
					a.npPane = paneCaptions
				}
			case paneCaptions:
				if !a.captionsShown() {
					a.npPane = paneProgram
				}
			}
		} else {
			switch a.npPane {
			case paneLyrics, paneStage, paneQueue, paneWall:
			case paneComments:
				if tr.LocalPath != "" {
					a.npPane = a.lyricsPaneChosen()
				}
			default:
				a.npPane = a.lyricsPaneChosen()
			}
		}
		// Back upright, the words stay open where there are any.
		if hasText {
			a.phoneDetails = true
		}
	} else if isPodcast {
		if a.npPane != paneCaptions {
			a.npPane = paneCaptions
		}
	} else if a.npPane != paneLyrics && a.npPane != paneStage {
		a.npPane = a.lyricsPaneChosen()
	}
	if a.npPane != paneQueue && a.phoneSheet != phoneSheetQueue {
		a.queueAt = -1
	}
	if a.npPane != paneWall {
		a.wallState.track = 0
	}
	if tr.LocalPath == "" && (a.phoneSheet != phoneSheetComments || a.comments.matchesTrack(tr)) {
		// commentsFor is a no-op once a track's comments load: it kicks
		// the load once a song, so the bottom row's count has one to show.
		// A comments sheet open on another track keeps its own thread.
		a.commentsFor(tr)
	}
	padding := min(28, max(18, w*0.062))
	if wide && h >= 560 {
		padding = min(72, max(28, w*0.057))
	}
	contentWidth := max(0, w-2*padding)
	// A motion cover fills the top of the cover page, as Apple's full
	// bleed art; the words, and two columns, keep the card.
	bleed := !wide && !(a.phoneDetails && hasText) && a.phoneBleeds(a.npArt, c.Preferences().ReduceMotion)
	a.phoneCoverBleed = bleed
	// Bring the controls in once the sheet reaches them, and fade them
	// early on close before the shrinking edge passes through them.
	player.Children(func() {
		content := ui.Box(c.Key("player-content")).Fill().TransformOrigin(0, 0)
		contentPose, contentMotion := a.phoneContentReveal(c, closing, wide)
		if contentMotion.Duration != 0 || contentPose != (ui.Pose{}) {
			content.AnimatePose(contentPose, contentMotion)
		}
		content.Children(func() {
			if bleed {
				a.phoneBleedCover(c, tr, art, winW, winH)
			}
			chrome := ui.Column(c.Key("player-chrome")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
				Padding(top+4, right+padding, bottom+12, left+padding)
			if bleed {
				chrome.PassThrough()
			}
			chrome.Children(func() {
				if wide {
					a.phoneWidePlayer(c, tr, art, accent, contentWidth, h)
				} else {
					a.phonePortraitPlayer(c, tr, art, accent, contentWidth, h, hasText, bleed)
				}
			})
		})
	})
}

func (a *app) phonePortraitPlayer(c *ui.Context, tr *netease.Track, art *artwork, accent ui.Color, width, height float32, hasText, bleed bool) {
	details := a.phoneDetails && hasText
	ui.Box(c.Key("player-handle")).Height(28).Shrink(0).Center().Children(func() {
		handle := ui.ButtonBase(c.Key("close")).Size(108, 28).Center().Label("关闭正在播放").OnClick(func() {
			// A press the sheet read as a drag is no tap on the handle.
			if a.phoneSheetAxis == 0 && !a.phoneSheetAte {
				a.startPhoneClose()
			}
			a.phoneSheetAte = false
		})
		a.phonePartDrag(c, "handle", handle, 0)
		handle.Children(func() {
			ui.Box(c).Size(36, 5).Radius(2.5).Background(white.Alpha(0.36))
		})
	})
	if radio := a.pl.Radio(); radio != "" {
		ui.Row(c).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
			a.radioChip(c, radio)
		})
	}
	if details {
		header := ui.Column(c).Shrink(0)
		if pose, motion := a.phoneStagedPose(c, 0.38, 0.78, 12); motion.Duration != 0 {
			header.AnimatePose(pose, motion)
		}
		header.Children(func() {
			a.phonePlayerTitle(c.Key("player-header"), tr, 17, 13, true)
		})
		media := ui.Column(c.Key("player-media").Key(a.npPane)).Grow(1).MinWidth(0).MinHeight(0)
		if a.phonePaneAnim {
			a.phonePaneAnim = false
			media.Transition(ui.ElementTransition{
				Animation: &ui.Animation{Spring: npSpring},
				Enter:     &ui.Motion{YPercent: 4, Opacity: 0},
				Exit:      &ui.Motion{Opacity: 0},
			})
		}
		media.Clip()
		mediaHeight := max(0, height-292)
		if bounds := media.LayoutBounds(); bounds.W > 0 && bounds.H > 0 {
			mediaHeight = bounds.H
		}
		if pose, motion := a.phoneStagedPose(c, 0.30, 0.72, 16); motion.Duration != 0 {
			media.AnimatePose(pose, motion)
		}
		media.Children(func() {
			a.phonePlayerMedia(c, tr, art, accent, width, mediaHeight, details)
		})
		a.phonePortraitControls(c, tr, accent, hasText, height < 650)
		return
	}
	compact := height < 700
	if bleed {
		// Full bleed, the cover is behind the page (phoneBleedCover): the
		// title and the controls stand at the foot, over its reflection.
		ui.Spacer(c).Grow(1).MinHeight(16).PassThrough()
	} else {
		// The cover page: the artwork is Apple's — wide, floating centred
		// between the handle and the title, the room split evenly around
		// it, so the stack below fills the bottom half on any height.
		size := max(120, min(width, height*0.42, float32(460)))
		if compact {
			size = max(120, min(width-24, height*0.40, float32(360)))
		}
		ui.Spacer(c).MinHeight(16)
		cover := ui.Column(c.Key("cover-block")).AlignItems(ui.Center).Shrink(0)
		if pose, motion := a.phoneStagedPose(c, 0.30, 0.72, 16); motion.Duration != 0 {
			cover.AnimatePose(pose, motion)
		}
		cover.Children(func() {
			box := ui.Box(c).Size(size, size)
			// Lyrics opening flies it into the header's thumbnail, as
			// Apple's artwork shrinks into the title row.
			box.Transition(ui.ElementTransition{
				Match:     npCoverMatch{tr.ID},
				Fly:       true,
				Animation: &ui.Animation{Spring: npSpring},
			})
			a.phoneMorphArtwork(c, box, false)
			box.Children(func() { a.npCover(c, tr, art, size) })
		})
		ui.Spacer(c).MinHeight(20)
	}
	title := ui.Column(c).Shrink(0).Gap(2)
	if pose, motion := a.phoneStagedPose(c, 0.38, 0.78, 12); motion.Duration != 0 {
		title.AnimatePose(pose, motion)
	}
	title.Children(func() {
		titleSize, subtitleSize := float32(22), float32(17)
		if compact {
			titleSize, subtitleSize = 20, 15
		}
		a.phonePlayerTitle(c.Key("cover-title"), tr, titleSize, subtitleSize, false)
	})
	ui.Box(c).Height(10).Shrink(0)
	a.phonePortraitControls(c, tr, accent, hasText, compact)
}

// phonePortraitControls is the stack under the player's title: the
// timeline, the transport and the tools, the last group to show as the
// sheet opens and the first to go as it closes.
func (a *app) phonePortraitControls(c *ui.Context, tr *netease.Track, accent ui.Color, hasText, compact bool) {
	controls := ui.Column(c.Key("player-controls")).Shrink(0).Gap(12)
	if pose, motion := a.phoneControlsReveal(c); motion.Duration != 0 {
		controls.AnimatePose(pose, motion)
	}
	controls.Children(func() {
		a.phoneTimeline(c.Key("timeline"), tr, accent)
		a.phoneTransport(c.Key("transport"), compact)
		a.phonePlayerActions(c, tr, hasText)
	})
}

func (a *app) phonePlayerTitle(c *ui.Context, tr *netease.Track, titleSize, subtitleSize float32, thumbnail bool) {
	ui.Row(c).AlignItems(ui.Center).Gap(12).Shrink(0).MinHeight(48).Children(func() {
		if thumbnail {
			ui.ButtonBase(c.Key("to-cover")).Size(44, 44).Shrink(0).Radius(8).Label("返回封面").
				OnClick(func() {
					a.phoneDetails = false
					a.phonePaneAnim = true
				}).Children(func() {
				box := ui.Box(c.Key("header-art")).Fill().IgnoreInput(true).Radius(8).
					Shadow(0, 4, 12, -5, a.phoneCoverShadowColor(0.24)).
					Transition(ui.ElementTransition{
						Match: npCoverMatch{tr.ID}, Fly: true, Animation: &ui.Animation{Spring: npSpring},
					})
				a.phoneMorphArtwork(c, box, true)
				box.Children(func() { a.coverFill(c, tr.Album.PicURL, 120, 8) })
			})
		}
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			tEl := ui.Text(c, tr.Name).FontSize(titleSize).FontWeight(700).SingleLine()
			if r := tEl.LayoutBounds(); r.W > 0 && r.H > 0 {
				a.phoneFullTitleRect = r
				a.phoneFullTitleSz = titleSize
			}
			if a.phoneGhostLive && !a.chromeActive && a.phoneMiniTitleRect.W > 0 {
				tEl.Opacity(0)
			}
			if status := a.phonePlaybackStatus(tr); status != "" && !thumbnail {
				ui.Text(c, status).FontSize(subtitleSize).TextColor(white.Alpha(0.72)).SingleLine()
			} else {
				a.artistLinks(c, tr, white.Alpha(0.72), white, true).FontSize(subtitleSize).SingleLine()
			}
		})
		ui.Row(c.Key("track-actions")).Shrink(0).Gap(8).AlignItems(ui.Center).Children(func() {
			if tr.LocalPath == "" {
				likeBox := ui.Box(c.Key("like-slot")).Size(36, 36).Radius(18).Center()
				if r := likeBox.LayoutBounds(); r.W > 0 && r.H > 0 {
					a.chromeLikeRect = r
				}
				if a.chromeActive {
					likeBox.Opacity(0).IgnoreInput(true)
				} else {
					likeBox.Background(white.Alpha(0.14)).Children(func() {
						a.likeButton(c.Key("like"), tr, 17, white.Alpha(0.92)).Size(36, 36)
					})
				}
			} else {
				a.chromeLikeRect = ui.Rect{}
			}
			moreBox := ui.Box(c.Key("more-slot")).Size(36, 36).Radius(18).Center()
			if r := moreBox.LayoutBounds(); r.W > 0 && r.H > 0 {
				a.chromeMoreRect = r
			}
			if a.chromeActive {
				moreBox.Opacity(0).IgnoreInput(true)
			} else {
				moreBox.Background(white.Alpha(0.14)).Children(func() {
					moreBtn := iconButton(c.Key("more"), iconMore, 17, white.Alpha(0.92), "更多").Size(36, 36)
					if moreBtn.Clicked() {
						a.setPhoneMenuAnchor(moreBtn.Bounds())
						a.phoneSheet = phoneSheetOptions
					}
				})
			}
		})
	})
}

// phoneWidePlayer renders the Apple Music iOS 26 landscape two-column Now
// Playing stage: a top grabber above a balanced left artwork/controls column
// and right lyrics/stage/queue/comments column over the full-bleed living backdrop.
func (a *app) phoneWidePlayer(c *ui.Context, tr *netease.Track, art *artwork, accent ui.Color, w, h float32) {
	compact := h < 520
	gutter := min(52, max(20, w*0.045))

	// Top grabber centered above the two columns for tap-or-drag dismiss,
	// matching Apple Music's clean landscape modal sheet.
	ui.Box(c.Key("player-handle")).Height(20).Shrink(0).Center().Children(func() {
		handle := ui.ButtonBase(c.Key("close")).Size(108, 20).Center().Label("关闭正在播放").OnClick(func() {
			if a.phoneSheetAxis == 0 && !a.phoneSheetAte {
				a.startPhoneClose()
			}
			a.phoneSheetAte = false
		})
		a.phonePartDrag(c, "handle", handle, 0)
		handle.Children(func() {
			ui.Box(c).Size(36, 4.5).Radius(2.25).Background(white.Alpha(0.36))
		})
	})

	columns := ui.Row(c.Key("player-columns")).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Gap(gutter)
	controls := float32(158)
	if compact {
		controls = 148
	}
	if a.pl.Radio() != "" {
		controls += 26
	}
	colH := max(160, h-36)
	if bounds := columns.LayoutBounds(); bounds.H > 0 {
		colH = bounds.H
	}
	leftMaxW := min(max(240, w*0.42), 380)
	coverSize := min(leftMaxW, max(120, colH-controls))
	side := max(coverSize, min(leftMaxW, 270))

	columns.Children(func() {
		ui.Column(c.Key("player-side")).Width(side).Shrink(0).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
			ui.Spacer(c).MinHeight(2)
			if coverSize > 0 {
				ui.Box(c).AlignItems(ui.Center).Shrink(0).Children(func() {
					box := ui.Box(c.Key("cover")).Size(coverSize, coverSize).Shrink(0)
					a.phoneMorphArtwork(c, box, false)
					box.Children(func() { a.npCover(c, tr, art, coverSize) })
				})
			}
			if radio := a.pl.Radio(); radio != "" {
				ui.Row(c).Justify(ui.Center).Margin(6, 0, 0, 0).Shrink(0).Children(func() {
					a.radioChip(c, radio)
				})
			}
			ui.Box(c).Height(8).Shrink(0)
			titleSize, subSize := float32(20), float32(14.5)
			if compact {
				titleSize, subSize = 18, 13.5
			}
			a.phonePlayerTitle(c.Key("wide-title"), tr, titleSize, subSize, false)
			a.phoneTimeline(c.Key("timeline"), tr, accent)
			a.phoneWideTransport(c.Key("transport"), compact)
			ui.Spacer(c).MinHeight(2)
		})
		pane := ui.Column(c.Key("pane")).Grow(1).MinHeight(0).MinWidth(0).Clip()
		pw, ph := max(0, w-side-gutter), colH
		if bounds := pane.LayoutBounds(); bounds.W > 0 && bounds.H > 0 {
			pw, ph = bounds.W, bounds.H
		}
		pane.Children(func() {
			ui.Row(c.Key("pane-bar")).Height(34).Shrink(0).Gap(6).AlignItems(ui.Center).Margin(0, 0, 4, 0).Children(func() {
				if h >= 360 {
					a.phoneWidePlayerSwitches(c)
				}
				ui.Spacer(c)
				ui.Row(c.Key("pane-tabs")).Shrink(0).Gap(2).Padding(3).Radius(999).Background(white.Alpha(0.11)).Children(func() {
					a.paneTabs(c)
				})
			})
			a.phoneWidePane(c, tr, accent, pw, max(80, ph-38))
		})
	})
}

func (a *app) phoneWidePlayerSwitches(c *ui.Context) {
	if a.npPane == paneLyrics {
		a.lyricClarityButton(c.Key("lyric-clarity"))
	}
	a.coverTransitionButton(c.Key("cover-transition"))
}

func (a *app) phoneWidePane(c *ui.Context, tr *netease.Track, accent ui.Color, w, h float32) {
	switch a.npPane {
	case paneStage:
		a.stageIn(c, tr, accent, w, h)
	case paneQueue:
		a.queuePane(c)
	case paneWall:
		a.wall(c, 0, w, h, 8, 0, 0)
	case paneComments:
		if a.comments != nil {
			a.commentsPane(c)
		}
	case paneProgram:
		a.programPane(c, tr, white)
	case paneCaptions:
		a.captionsPane(c, tr, h)
	default:
		a.lyricsPane(c, tr, h)
	}
}

func (a *app) phonePlayerMedia(c *ui.Context, tr *netease.Track, art *artwork, accent ui.Color, width, height float32, details bool) {
	if a.npPane != paneLyrics && len(a.lyricPaneState.shareSel) > 0 {
		// Leaving the lyrics puts the share selection away.
		a.phoneLyricShareLeave(&a.lyricPaneState)
	}
	if details && a.npPane == paneStage {
		// Timed lists handle their own taps. The stage has no lyric rows.
		ui.ButtonBase(c.Key("pane-bg")).Absolute().Top(0).Left(0).Right(0).Bottom(0).ZIndex(-1).
			Label("返回封面").OnClick(func() {
			a.phoneDetails = false
			a.phonePaneAnim = true
			mygo.Haptics.Selection()
		})
	}
	switch a.npPane {
	case paneLyrics:
		a.lyricsPane(c, tr, height)
	case paneStage:
		a.stageIn(c, tr, accent, width, height)
	case paneCaptions:
		a.captionsPane(c, tr, height)
	}
}

func (a *app) phonePlayerActions(c *ui.Context, tr *netease.Track, hasText bool) {
	row := ui.Row(c.Key("phone-player-actions")).Height(52).Shrink(0).AlignItems(ui.Center)
	if r := row.LayoutBounds(); r.W > 0 && r.H > 0 {
		a.chromeActionsRect = r
	}
	if a.chromeActive {
		// Native iOS 26 NowPlayingGlassOverlayView hosts .clear UIGlassEffect pills here.
		row.Opacity(0).IgnoreInput(true)
		return
	}
	row.Children(func() {
		if hasText {
			label, name := "歌词", "歌词"
			if tr.ProgramID != 0 {
				label, name = "字幕", "字幕"
			}
			if a.phoneDetails {
				label = "返回封面"
			}
			phonePlayerAction(c.Key("text"), iconLyrics, label, name, "", a.phoneDetails, func() {
				a.phoneDetails = !a.phoneDetails
				a.phonePaneAnim = true
				if tr.ProgramID != 0 {
					a.npPane = paneCaptions
				} else {
					a.npPane = a.lyricsPaneChosen()
				}
			}).Role(ui.RoleToggleButton).Checked(a.phoneDetails)
		}
		if tr.LocalPath == "" {
			value := ""
			if n := a.commentCount(); n > 0 {
				value = count(n)
			}
			phonePlayerAction(c.Key("comments"), iconComment, "评论", "评论", value, false, func() {
				a.openPhoneComments(tr)
			})
		}
		phonePlayerAction(c.Key("queue"), iconQueue, "待播清单", "待播", "", a.phoneSheet == phoneSheetQueue, func() {
			a.phoneSheet = phoneSheetQueue
		})
	})
}

func phonePlayerAction(c *ui.Context, icon *ui.SVG, label, title, value string, selected bool, run func()) ui.Element {
	fg := white.Alpha(0.70)
	b := ui.ButtonBase(c).Grow(1).Basis(0).MinWidth(0).Height(52).Radius(12).
		Margin(0, 4).Center().Label(label).OnClick(run)
	if selected || b.Pressed() {
		b.Background(white.Alpha(0.10))
		fg = white
	}
	b.Children(func() {
		ui.Column(c).Gap(5).AlignItems(ui.Center).TextColor(fg).Children(func() {
			ui.Icon(c, icon).Size(22, 22).Shrink(0)
			ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
				ui.Text(c, title).FontSize(13.5).FontWeight(500).SingleLine()
				if value != "" {
					ui.Text(c, value).FontSize(12).FontFeatures("tnum").TextColor(white.Alpha(0.52)).SingleLine()
				}
			})
		})
	})
	return b
}

var phoneSkipSpring = ui.Animation{Spring: ui.SpringOptions{Mass: 1, Stiffness: 1311.13, Damping: 72.4189}}

// MediaCoreUI's transport uses separate springs for the two glyphs and
// the layer they share. Use the same curve in both playback directions.
var (
	phoneGlyphIn     = ui.Animation{Spring: ui.SpringOptions{Mass: 2, Stiffness: 300, Damping: 30}}
	phoneGlyphOut    = ui.Animation{Spring: ui.SpringOptions{Mass: 1, Stiffness: 845.74, Damping: 58.1632}}
	phoneGlyphOrigin = ui.Animation{Spring: ui.SpringOptions{Mass: 2, Stiffness: 300, Damping: 50}}
)

func phonePlayPause(c *ui.Context, button ui.Element, playing bool, size float32) {
	previous := ui.Local(button, "playing", func() bool { return playing })
	if *previous != playing {
		*previous = playing
		if !c.Preferences().ReduceMotion {
			button.Jump("origin", 0.92)
		}
	}
	pulse := button.AnimateTo("origin", 1, phoneGlyphOrigin)
	ui.Box(c).Size(size, size).Scale(pulse, pulse).Children(func() {
		for _, glyph := range []struct {
			key     string
			icon    *ui.SVG
			visible bool
		}{{"play-glyph", iconPlay, !playing}, {"pause-glyph", iconPause, playing}} {
			target, spring := float32(0), phoneGlyphOut
			if glyph.visible {
				target, spring = 1, phoneGlyphIn
			}
			shown := button.AnimateTo(glyph.key, target, spring)
			if shown > 0.01 {
				scale := 0.5 + 0.5*shown
				ui.Icon(c.Key(glyph.key), glyph.icon).Size(size, size).Absolute().Top(0).Left(0).
					Scale(scale, scale).Opacity(min(1, shown))
			}
		}
	})
}

func (a *app) phoneTransport(c *ui.Context, compact bool) {
	height, playSize, glyph, playGlyph := float32(68), float32(68), float32(30), float32(38)
	if compact {
		height, playSize, glyph, playGlyph = 58, 58, 26, 33
	}
	ui.Row(c).Height(height).Shrink(0).AlignItems(ui.Center).Justify(ui.Center).Gap(30).Children(func() {
		phoneSkipButton(c.Key("prev"), "上一首", height, -1, iconPrev, glyph, a.pl.Prev)
		play := ui.ButtonBase(c.Key("play")).Size(playSize, playSize).Radius(playSize / 2).Center().
			TextColor(white).Label("播放/暂停").OnClick(func() {
			a.pl.TogglePlay()
			mygo.Haptics.Light()
		})
		if play.Pressed() {
			play.Background(white.Alpha(0.16))
		}
		if r := play.LayoutBounds(); r.W > 0 && r.H > 0 {
			a.phoneFullPlayRect = r
		}
		if a.phoneGhostLive && !a.chromeActive && a.phoneMiniPlayRect.W > 0 {
			play.Opacity(0)
		}
		phonePressScale(c, play, 0.88)
		play.Children(func() { phonePlayPause(c, play, a.pl.Playing(), playGlyph) })
		phoneSkipButton(c.Key("next"), "下一首", height, 1, iconNext, glyph, a.pl.Next)
	})
}

func (a *app) phoneWideTransport(c *ui.Context, compact bool) {
	height, playSize, glyph, playGlyph := float32(58), float32(56), float32(24), float32(32)
	if compact {
		height, playSize, glyph, playGlyph = 52, 50, 22, 29
	}
	repeatIcon, repeatLabel := iconRepeat, "循环播放"
	if a.pl.Repeat() == player.RepeatOne {
		repeatIcon, repeatLabel = iconRepeat1, "单曲循环"
	} else if a.pl.Repeat() == player.RepeatAll {
		repeatLabel = "列表循环"
	}
	modeButton := func(key string, icon *ui.SVG, label string, active bool, run func()) {
		fg := white.Alpha(0.56)
		b := ui.ButtonBase(c.Key(key)).Size(36, 36).Radius(18).Center().Label(label).OnClick(func() {
			run()
			mygo.Haptics.Selection()
		})
		if active {
			fg = white
			b.Background(white.Alpha(0.16))
		} else if b.Pressed() {
			b.Background(white.Alpha(0.10))
		}
		b.TextColor(fg).Children(func() {
			ui.Icon(c, icon).Size(17, 17)
		})
	}
	ui.Row(c).Height(height).Shrink(0).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
		modeButton("shuffle", iconShuffle, "随机播放", a.pl.Shuffle(), a.pl.ToggleShuffle)
		phoneSkipButtonSized(c.Key("prev"), "上一首", 48, height, -1, iconPrev, glyph, a.pl.Prev)
		play := ui.ButtonBase(c.Key("play")).Size(playSize, playSize).Radius(playSize / 2).Center().
			TextColor(white).Label("播放/暂停").OnClick(func() {
			a.pl.TogglePlay()
			mygo.Haptics.Light()
		})
		if play.Pressed() {
			play.Background(white.Alpha(0.16))
		}
		if r := play.LayoutBounds(); r.W > 0 && r.H > 0 {
			a.phoneFullPlayRect = r
		}
		if a.phoneGhostLive && !a.chromeActive && a.phoneMiniPlayRect.W > 0 {
			play.Opacity(0)
		}
		phonePressScale(c, play, 0.88)
		play.Children(func() { phonePlayPause(c, play, a.pl.Playing(), playGlyph) })
		phoneSkipButtonSized(c.Key("next"), "下一首", 48, height, 1, iconNext, glyph, a.pl.Next)
		modeButton("repeat", repeatIcon, repeatLabel, a.pl.Repeat() != player.RepeatOff, a.pl.CycleRepeat)
	})
}

func phoneSkipButton(c *ui.Context, label string, height, direction float32, icon *ui.SVG, size float32, run func()) {
	phoneSkipButtonSized(c, label, 64, height, direction, icon, size, run)
}

func phoneSkipButtonSized(c *ui.Context, label string, width, height, direction float32, icon *ui.SVG, size float32, run func()) {
	b := ui.ButtonBase(c).Size(width, height).Radius(min(width, height) * 0.5).Center().Label(label).OnClick(func() {
		mygo.Haptics.Selection()
		run()
	}).TextColor(white)
	pressed := float32(0)
	if b.Pressed() {
		pressed = 1
		b.Background(white.Alpha(0.1))
	}
	press := b.AnimateTo("press", pressed, phoneSkipSpring)
	b.Children(func() {
		scale := 1 - 0.12*press
		glyph := ui.Icon(c, icon).Size(size, size).Scale(scale, scale)
		if !c.Preferences().ReduceMotion {
			glyph.Translate(direction*4*press, 0)
		}
	})
}

// phonePartDrag reads a drag on a part of the sheet — the handle at
// the top, the cover — as a pull on the sheet itself when it goes down,
// which a release far enough sends home, and on the cover a sideways
// one as a track swipe; slide is how wide that part is, 0 that it does
// not slide. A touch that stays put remains the part's own tap.
func (a *app) phonePartDrag(c *ui.Context, key string, e ui.Element, slide float32) {
	dx, dy, held := e.Dragged()
	vx, vy, ended := e.DragEnded()
	canceled := e.PressCanceled()
	switch {
	case held && (a.phoneSheetHeld == key || a.phoneSheetHeld == ""):
		if a.phoneClosing {
			// Grabbing the closing sheet mid-flight takes over 1:1 from where it stands.
			a.phoneClosing, a.phoneClosingRides = false, false
			a.phoneDragBox, a.phoneDragRadius, a.phoneDragStartK = ui.Rect{}, 0, 0
		}
		if a.phoneSheetHeld != key {
			// A press on this part starts the totals over.
			a.phoneSheetHeld, a.phoneSheetAxis, a.phoneSheetDX, a.phoneSheetDY = key, 0, 0, 0
			a.phoneSheetAte = false
		}
		a.phoneSheetDX += dx
		a.phoneSheetDY += dy
		if a.phoneSheetAxis == 0 {
			if ax, ay := absf(a.phoneSheetDX), absf(a.phoneSheetDY); max(ax, ay) >= 12 {
				if ay > ax {
					if !a.chromeActive {
						a.phoneSheetAxis = phoneAxisY
						a.phoneSheetStart = clamp01(float32(a.phoneMorph.k(c.Now())))
					}
				} else {
					a.phoneSheetAxis = phoneAxisX
				}
			}
		}
		switch a.phoneSheetAxis {
		case phoneAxisY:
			travel := a.phoneMorphTravel(c)
			a.phonePull.Y = clampL(a.phoneSheetDY, 0, travel)
			progress := float64(clamp01(a.phoneSheetStart - a.phonePull.Y/travel))
			if a.phoneMorph.to != progress || !a.phoneMorph.at.IsZero() {
				a.phoneMorph = phoneMorph{to: progress}
				c.AnimationFrame()
			}
		case phoneAxisX:
			if slide > 0 {
				a.phoneCoverOff = ui.Rubberband(a.phoneSheetDX, -slide*0.55, slide*0.55, slide)
			}
		}
	case a.phoneSheetHeld == key:
		switch a.phoneSheetAxis {
		case phoneAxisY:
			travel := a.phoneMorphTravel(c)
			a.phoneDragStartK = clamp01(float32(a.phoneMorph.k(c.Now())))
			if ended && !canceled && phonePullCommits(a.phonePull.Y, vy, travel) {
				a.phoneClosing = true
				a.phoneClosingRides = true
				a.phoneMorph.aim(0, c.Now(), -vy/travel)
			} else {
				a.phonePull = ui.Point{}
				a.phoneMorph.aim(1, c.Now(), -vy/travel)
			}
			c.AnimationFrame()
		case phoneAxisX:
			if total := a.phoneSheetDX; ended && !canceled && slide > 0 && (absf(total) >= slide*0.3 || absf(vx) >= 800) {
				if total < 0 {
					a.pl.Next()
				} else {
					a.pl.Prev()
				}
				mygo.Haptics.Selection()
			}
		}
		// The press's own click lands on a later build; a drag's is no tap.
		a.phoneSheetAte = a.phoneSheetAxis != 0
		a.phoneSheetHeld, a.phoneSheetAxis, a.phoneSheetDX, a.phoneSheetDY = "", 0, 0, 0
		a.phoneCoverOff = 0
	}
}

// startPhoneClose asks Now Playing to go: on the phone it shrinks back
// into the mini player's capsule on the morph machinery, which closes it
// at the bottom; elsewhere it closes.
func (a *app) startPhoneClose() {
	if a.chromeActive && a.nowPlaying && a.pl.Current() != nil {
		a.chromeMorphing = true
		if a.chrome != nil {
			a.chrome.RequestClosePlayer(true)
		}
		if a.npWin != nil {
			a.npWin.Invalidate()
		}
		return
	}
	if a.phone && a.nowPlaying && a.pl.Current() != nil {
		a.phoneClosing = true
		return
	}
	a.closeNowPlaying()
}
