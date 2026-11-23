package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// phoneStandby covers the window with the landscape playback card while the
// phone rests on its side with a song on, like the iPhone's StandBy: a
// display, not a page. A tap outside the card or a turn back to portrait
// puts it away, and the dismissal holds until the phone leaves landscape.
func (a *app) phoneStandby(c *ui.Context, tr *netease.Track) {
	winW, winH := c.Size()
	top, right, bottom, left := phoneSafeArea(c)
	wide := phonePlayerIsWide(winW-left-right, winH-top-bottom)
	if tr == nil || !wide {
		a.phoneStandbyDismissed = false
		return
	}
	if a.phoneStandbyDismissed {
		return
	}
	ui.Overlay(c, func() { a.phoneStandbyView(c, tr) })
}

// phoneStandbyView paints the standby display: the cover's bloom under a
// centered translucent card, the clock small at the window's top right.
func (a *app) phoneStandbyView(c *ui.Context, tr *netease.Track) {
	pl := a.pl
	art := a.art.get(netease.Sized(tr.Album.PicURL, 600), true)
	if tr.Album.PicURL == "" {
		a.npVisual.clearArtwork()
	}
	if a.npVisual.track != tr.ID {
		a.prefetchNowPlaying()
	}
	progress, duration, mixing := pl.TransitionProgress()
	a.npVisual.step(c.Now(), tr.ID, art, c.Preferences().ReduceMotion, progress, duration, mixing, a.settings.CoverTransition)
	// The colors stay the last song's while its cover loads, rather than
	// going gray between the two.
	shown := art
	if art == nil && tr.Album.PicURL != "" {
		shown = a.npVisual.current
	}
	a.npArt = shown
	tint := ui.RGB(120, 120, 130)
	if shown != nil && !shown.failed {
		tint = shown.tint
	}
	accent := tint.Mix(white, 0.45)

	// The backdrop's tap is the way out; the layer above it holds the card,
	// whose own taps stay on its controls.
	ui.ButtonBase(c.Key("phone-standby")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
		Background(ui.Hex("#0b0b0d")).TextColor(white).Modal().FocusRing(false).
		Label("退出待机显示").OnClick(func() { a.phoneStandbyDismissed = true })
	ui.Box(c.Key("standby-layer")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().Children(func() {
		ui.Box(c.Key("bloom")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().Children(func() {
			a.backdrop(c, shown, tint)
		})
		top, right, bottom, left := phoneSafeArea(c)
		winW, winH := c.Size()
		content := ui.Box(c).Absolute().Top(top).Left(left).Right(right).Bottom(bottom).Center().PassThrough()
		pose := ui.Pose{Fade: 1, Scale: 0.95}
		motion := ui.Animation{Duration: 380 * time.Millisecond, Ease: ui.CubicBezier(0.22, 1, 0.36, 1)}
		if c.Preferences().ReduceMotion {
			pose.Scale = 1
			motion.Duration = 160 * time.Millisecond
		}
		content.AnimatePose(pose, motion)
		content.Children(func() { a.phoneStandbyCard(c, tr, art, accent, winW-left-right, winH-top-bottom) })
		a.phoneStandbyClock(c, top, right)
	})
}

// phoneStandbyCard is the translucent card the standby display is: cover at
// the left, the song, its lyric and the slim transport at the right.
func (a *app) phoneStandbyCard(c *ui.Context, tr *netease.Track, art *artwork, accent ui.Color, w, h float32) {
	const pad = 22
	cardW := min(w*0.88, 680)
	cardH := min(h*0.86, 300)
	cover := cardH - 2*pad
	ui.Row(c.Key("standby-card")).Width(cardW).Height(cardH).Padding(pad, 26).Gap(24).Radius(24).
		Background(ui.RGBA(18, 14, 18, 0.55)).AlignItems(ui.Center).Label("待机显示").Children(func() {
		ui.Box(c.Key("cover")).Size(cover, cover).Children(func() {
			a.npCover(c, tr, art, cover)
		})
		ui.Column(c).Grow(1).MinWidth(0).AlignSelf(ui.Stretch).Children(func() {
			// The track is the key so a song change replays the entrance;
			// the phoneTimeline below takes the bare one.
			metadata := ui.Column(c.Key(struct{ meta int64 }{tr.ID})).Gap(3).MinWidth(0)
			if !c.Preferences().ReduceMotion {
				metadata.Transition(ui.ElementTransition{Duration: 380 * time.Millisecond, Enter: &ui.Motion{Y: 6}, Exit: &ui.Motion{Y: -4}})
			}
			metadata.Children(func() {
				ui.Text(c, tr.Name).FontSize(20).FontWeight(700).LetterSpacing(-0.3).SingleLine()
				a.artistLinks(c, tr, white.Alpha(0.6), white, true).FontSize(13).SingleLine()
			})
			a.phoneStandbyLyrics(c, tr)
			ui.Row(c).Gap(16).AlignItems(ui.Center).Justify(ui.Center).Margin(0, 0, 8, 0).Children(func() {
				if iconButton(c.Key("prev"), iconPrev, 18, white, "上一首").Clicked() {
					a.pl.Prev()
				}
				if playButton(c.Key("play"), a.pl.Playing(), 26, white).Clicked() {
					a.pl.TogglePlay()
				}
				if iconButton(c.Key("next"), iconNext, 18, white, "下一首").Clicked() {
					a.pl.Next()
				}
			})
			a.phoneTimeline(c, tr, accent)
			if err := a.pl.Err(); err != "" {
				ui.Text(c, err).FontSize(11).LineHeight(1.35).TextColor(white.Alpha(0.75)).MaxLines(2)
			}
		})
	})
}

// phoneStandbyLyrics shows the line sung in bold and the next one dimmed in
// the middle of the card, where there are timed lyrics; an episode or a
// song without them leaves the space to the controls instead of a
// placeholder.
func (a *app) phoneStandbyLyrics(c *ui.Context, tr *netease.Track) {
	pl := a.pl
	lines, _ := pl.Lyrics()
	if tr.ProgramID != 0 || len(lines) == 0 {
		ui.Box(c).Grow(1)
		return
	}
	pos := pl.Position()
	cur := lyrics.Index(lines, pos)
	show := max(cur, 0)
	if pl.Playing() && cur+1 < len(lines) {
		// Redraw as the next line begins.
		c.After(lines[cur+1].At - pos + 20*time.Millisecond)
	}
	ui.Column(c).Grow(1).Justify(ui.Center).Gap(6).Margin(10, 0, 10, 0).Children(func() {
		l := lines[show]
		line := ui.ButtonBase(c.Key("lyric")).Column().AlignItems(ui.Start).FocusRing(false).Label(l.Text)
		line.Children(func() {
			ui.Text(c, l.Text).FontSize(17).FontWeight(700).LineHeight(1.3).TextColor(white)
			if l.Translation != "" {
				ui.Text(c, l.Translation).FontSize(12).FontWeight(600).TextColor(white.Alpha(0.7))
			}
		})
		if line.Clicked() {
			pl.Seek(l.At)
		}
		if show+1 < len(lines) {
			ui.Text(c, lines[show+1].Text).FontSize(13).FontWeight(500).SingleLine().TextColor(white.Alpha(0.45))
		}
	})
}

// phoneStandbyClock is the small time at the display's top right, inside the
// safe area so the cutout never covers it.
func (a *app) phoneStandbyClock(c *ui.Context, top, right float32) {
	ui.Box(c.Key("standby-clock")).Absolute().Top(top + 12).Right(right + 18).Label("待机时钟").Children(func() {
		ui.Text(c, c.Now().Format("15:04")).FontSize(14).FontFeatures("tnum").TextColor(white.Alpha(0.55))
	})
	// The minute changes without a frame to ask for one.
	next := c.Now().Truncate(time.Minute).Add(time.Minute)
	c.After(next.Sub(c.Now()) + 20*time.Millisecond)
}
