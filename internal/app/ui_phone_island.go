package app

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

// islandBox is a capsule's rectangle in window DIPs.
type islandBox struct{ x, y, w, h float32 }

// phoneIslandSpec places the playback island against the screen's cutout
// and returns its compact and expanded rectangles. Phones with a Dynamic
// Island report a 59–62pt top inset and get a capsule grown from the
// island's pill; phones with a notch (44–50pt) grow theirs from the
// notch's height at the top edge; phones with neither get a floating
// pill. In landscape UIKit insets both sides alike and MyGo reports no
// orientation, so the island's side cannot be told and it stays away —
// the dock's mini player carries playback there.
func phoneIslandSpec(c *ui.Context) (compact, expanded islandBox, ok bool) {
	top, right, _, left := phoneSafeArea(c)
	winW, winH := c.Size()
	if winW > winH || max(left, right) > top {
		return islandBox{}, islandBox{}, false
	}
	var cutTop, cutH float32
	hasCut := true
	switch {
	case top >= 56: // Dynamic Island phones
		cutH = 37.33
		cutTop = (top - cutH) / 2
	case top >= 38: // notch phones
		cutH = 32
	default: // no cutout: home-button phones, previews, tests
		hasCut = false
	}
	cx := winW / 2
	cw, ch := float32(204), float32(44)
	var cy float32
	if hasCut {
		cy = cutTop + cutH/2
	} else {
		// With no cutout there is no room above the navigation bar, so
		// the capsule floats under it instead.
		cy = top + 44 + ch/2 + 6
	}
	compact = islandBox{cx - cw/2, max(0, cy-ch/2), cw, ch}
	ew := min(winW-24, 400)
	eh := float32(138)
	ey := float32(6)
	if hasCut {
		ey = max(0, cutTop-4)
		if cutH <= 34 { // a notch's capsule grows from the top edge
			ey = 0
		}
	}
	expanded = islandBox{(winW - ew) / 2, ey, ew, eh}
	return compact, expanded, true
}

var islandSpring = ui.SpringOptions{Duration: 460 * time.Millisecond, Bounce: 0.14}

// phoneIsland is the capsule at the top of the phone's pages: it rests on
// the screen's cutout with the cover, the track's name and the music's
// levels, and grows into mini controls on a tap, moving cover and title
// continuously without duplicate cross-fading nodes.
func (a *app) phoneIsland(c *ui.Context, tr *netease.Track) {
	if tr == nil {
		return
	}
	if top, _, _, _ := phoneSafeArea(c); top < 38 && a.phoneHeaderInFlow() {
		return
	}
	compact, expanded, ok := phoneIslandSpec(c)
	if !ok {
		return
	}
	target := float32(0)
	if a.phoneIslandOpen {
		target = 1
	} else {
		a.phoneIslandScrub = scrubState{}
	}
	capsule := ui.Box(c.Key("phone-island"))
	t := capsule.AnimateTo("open", target, ui.Animation{Spring: islandSpring})
	k := clamp01(t)
	w := compact.w + (expanded.w-compact.w)*t
	h := compact.h + (expanded.h-compact.h)*t
	x := compact.x + (expanded.x-compact.x)*t
	y := compact.y + (expanded.y-compact.y)*t
	capsule.Absolute().Top(y).Left(x).Width(w).Height(h).Radius(min(h/2, 36)).Clip().
		Background(ui.RGB(0, 0, 0)).TextColor(white).
		Shadow(0, 12, 30, -12, ui.RGBA(0, 0, 0, 0.4*k)).
		Label("播放灵动岛").Role(ui.RoleToggleButton).Checked(a.phoneIslandOpen).
		OnClick(func() {
			a.phoneIslandOpen = !a.phoneIslandOpen
			mygo.Haptics.Selection()
		})
	capsule.Children(func() {
		// Shared cover & single-line title move and scale continuously from compact to expanded.
		art := a.art.get(netease.Sized(tr.Album.PicURL, 200), false)
		if art == nil {
			art = a.art.get(netease.Sized(tr.Album.PicURL, 96), false)
		}
		covSize := lerp(28, 40, k)
		covRad := lerp(8, 10, k)
		headPadX := lerp(14, 18, k)
		headTop := lerp((compact.h-covSize)*0.5, 13, k)

		headRow := ui.Row(c.Key("island-head")).Absolute().Top(headTop).Left(headPadX).Right(headPadX).
			Height(covSize).Gap(10).AlignItems(ui.Center)
		if k <= 0.5 {
			headRow.PassThrough()
		}
		headRow.Children(func() {
			openLead := ui.ButtonBase(c.Key("island-open")).Grow(1).MinWidth(0).Height(covSize).Gap(10).
				AlignItems(ui.Center).Justify(ui.Start).Label("灵动岛：打开正在播放").
				IgnoreInput(k < 0.85).AccessHidden(k < 0.85).OnClick(a.phoneIslandNowPlaying)
			if k >= 0.85 {
				phonePressScale(c, openLead, 0.98)
			}
			openLead.Children(func() {
				cov := ui.Box(c).Size(covSize, covSize).Radius(covRad).Shrink(0)
				in := artIn(cov, bitmap(art))
				if in < 1 {
					cov.Background(white.Alpha(0.12))
				}
				cov.Children(func() { artImage(c, bitmap(art), covRad, in) })
				titleSc := lerp(12.0/15.0, 1.0, k)
				subSc := lerp(10.0/12.0, 1.0, k)
				ui.Column(c).Grow(1).MinWidth(0).Gap(lerp(1, 2, k)).Children(func() {
					ui.Text(c, tr.Name).FontSize(15).FontWeight(700).SingleLine().
						TransformOrigin(0, 0.5).Scale(titleSc, titleSc)
					sub := a.phonePlaybackStatus(tr)
					if sub == "" {
						sub = tr.ArtistNames()
					}
					ui.Text(c, sub).FontSize(12).TextColor(white.Alpha(lerp(0.55, 0.60, k))).SingleLine().
						TransformOrigin(0, 0.5).Scale(subSc, subSc)
				})
			})
			// Start-only level bars fade out in first 30%; end-only like button fades in after 50%.
			if lvlAlpha := 1 - smoothstep(0, 0.30, k); lvlAlpha > 0.02 {
				ui.Box(c).Opacity(lvlAlpha).IgnoreInput(true).Children(func() {
					a.phoneIslandLevels(c, 18, 26, 4)
				})
			}
			if likeAlpha := smoothstep(0.50, 0.95, k); likeAlpha > 0.02 {
				ui.Box(c).Size(34, 34).Center().Shrink(0).Opacity(likeAlpha).IgnoreInput(likeAlpha < 0.95).Children(func() {
					a.likeButton(c.Key("island-like"), tr, 16, white.Alpha(0.6))
				})
			}
		})

		// End-only scrubber and transport fade in once 50% of expansion completes.
		if shown := smoothstep(0.48, 0.98, k); shown > 0.02 {
			a.phoneIslandExpandedControls(c, tr, shown)
		}
	})
}

// phoneIslandLevels draws the strip of bars that follows the music's
// levels on the compact capsule.
func (a *app) phoneIslandLevels(c *ui.Context, w, h float32, n int) {
	ui.Box(c).Size(w, h).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
		lv, live := a.pl.Levels()
		a.phoneIslandBars.step(p.Now(), lv, live)
		drawBars(p, r, &a.phoneIslandBars, n, white.Alpha(0.85), 2)
		if live || a.phoneIslandBars.group(0, player.Bands) > 0.01 {
			p.AnimationFrameRate(30)
		}
	})
}

func (a *app) phoneIslandExpandedControls(c *ui.Context, _ *netease.Track, shown float32) {
	pl := a.pl
	a.tickTimes(c)
	ui.Column(c).Absolute().Top(60).Left(0).Right(0).Bottom(0).Clip().
		Padding(0, 18, 10, 18).Gap(6).Opacity(shown).IgnoreInput(shown < 0.95).
		TextColor(white).Children(func() {
		position := pl.Position()
		if a.phoneIslandScrub.active {
			position = secs(a.phoneIslandScrub.v)
		}
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, clock(position)).FontSize(10.5).FontFeatures("tnum").SingleLine().TextColor(white.Alpha(0.5)).Width(36)
			a.scrubber(c.Key("island-scrub"), &a.phoneIslandScrub, white.Alpha(0.16), white.Alpha(0.9), 12, ui.Color{}).Grow(1)
			ui.Text(c, "-"+clock(pl.Duration()-position)).FontSize(10.5).FontFeatures("tnum").SingleLine().TextColor(white.Alpha(0.5)).Width(38).TextAlign(ui.End)
		})
		ui.Row(c).Height(44).AlignItems(ui.Center).Justify(ui.Center).Gap(36).Children(func() {
			iconButton(c.Key("island-prev"), iconPrev, 20, white.Alpha(0.85), "灵动岛上一首").Size(44, 44).OnClick(pl.Prev)
			islandPlay(c, pl.Playing(), func() {
				pl.TogglePlay()
				mygo.Haptics.Light()
			})
			iconButton(c.Key("island-next"), iconNext, 20, white.Alpha(0.85), "灵动岛下一首").Size(44, 44).OnClick(pl.Next)
		})
	})
}

// islandPlay is the capsule's play/pause button, labeled for the island.
func islandPlay(c *ui.Context, playing bool, onClick func()) {
	b := ui.ButtonBase(c.Key("island-play")).Size(52, 52).Center().Radius(999).
		Label("灵动岛播放/暂停").TextColor(white).OnClick(onClick)
	phonePressScale(c, b, 0.85)
	b.Children(func() { playPause(c, b, playing, 24) })
}

// phoneIslandNowPlaying is the open path shared by the capsule's cover
// and title, the same one the mini player takes.
func (a *app) phoneIslandNowPlaying() {
	a.phoneIslandOpen = false
	a.dismissSuggestions()
	a.phoneSearchEditing, a.phonePlaylistEditing = false, false
	a.phoneDetails = false
	a.phoneSheet = phoneSheetClosed
	a.nowPlaying = true
}
