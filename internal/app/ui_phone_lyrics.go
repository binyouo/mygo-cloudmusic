package app

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// joinLyricWords joins the words of a line back into its text: karaoke
// timings may normalise the line's whitespace, so the words are what a
// word-timed line shows, sung or not.
func joinLyricWords(words []lyrics.Word) string {
	n := 0
	for _, w := range words {
		n += len(w.Text)
	}
	var b strings.Builder
	b.Grow(n)
	for _, w := range words {
		b.WriteString(w.Text)
	}
	return b.String()
}

// utf16Len is the length of s in UTF-16 code units, the offsets a
// TextLayout's ranges take.
func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// phoneKaraoke is the cached shape of a phone line's words for the wipe:
// the layout it draws, and each word's rectangles in it, so a frame that
// only paints never shapes.
type phoneKaraoke struct {
	words  *lyrics.Word
	n      int
	size   float32
	weight int
	height float32
	lang   string
	width  float32
	layout *ui.TextLayout
	rects  [][]ui.Rect
}

// phoneLyricWords draws the line being sung on the phone as Apple Music
// does: the words dim, and the sung part wipes bright across them as a
// soft front, in frames that only paint. The Text element gives the line
// its place and height; everything seen comes from the layout.
func (a *app) phoneLyricWords(c *ui.Context, words []lyrics.Word, st linesStyle, lang string) {
	joined := joinLyricWords(words)
	text := ui.Text(c.Key("phone-words"), joined).Lang(lang).FontSize(st.size).FontWeight(st.weight).
		LineHeight(st.lineHeight).LetterSpacing(-0.4).TextColor(ui.Transparent)
	kc := ui.Local(text, "wipe", func() *phoneKaraoke { return nil })
	text.DrawOver(func(p *ui.Painter, r ui.Rect) {
		k := *kc
		if k == nil || k.words != &words[0] || k.n != len(words) || k.size != st.size ||
			k.weight != st.weight || k.height != st.lineHeight || k.lang != lang || k.width != r.W {
			k = shapePhoneKaraoke(words, st, lang, r.W)
			*kc = k
		}
		a.paintPhoneKaraoke(p, r, k, words, st)
	})
}

// shapePhoneKaraoke lays the joined words out as the line shows them and
// keeps each word's share of it, by its UTF-16 range.
func shapePhoneKaraoke(words []lyrics.Word, st linesStyle, lang string, w float32) *phoneKaraoke {
	layout := ui.ShapeRichText(
		[]ui.Span{{Text: joinLyricWords(words), Size: st.size, Weight: st.weight, Lang: lang, LetterSpacing: -0.4}},
		ui.Font{Size: st.size, Weight: st.weight, Lang: lang, LineHeight: st.lineHeight}, w+0.5)
	rects := make([][]ui.Rect, len(words))
	at := 0
	for i, wd := range words {
		n := utf16Len(wd.Text)
		rects[i] = layout.SelectionRects(ui.TextInputRange{Start: at, End: at + n})
		at += n
	}
	return &phoneKaraoke{words: &words[0], n: len(words), size: st.size, weight: st.weight,
		height: st.lineHeight, lang: lang, width: w, layout: layout, rects: rects}
}

// paintPhoneKaraoke paints the wipe: the words dim under the sung part
// drawn bright, line by line up to where the word being sung has got,
// then a soft ramp a little ahead of it.
func (a *app) paintPhoneKaraoke(p *ui.Painter, r ui.Rect, k *phoneKaraoke, words []lyrics.Word, st linesStyle) {
	pos := a.pl.Position()
	p.TextLayout(k.layout, r.X, r.Y, white.Alpha(0.35))
	// A band is one visual line of the layout, lit to right of its left.
	type band struct {
		y, h, right float32
	}
	var bandBuf [8]band
	bands := bandBuf[:0]
	lit := func(rc ui.Rect, right float32) {
		for i := range bands {
			if b := &bands[i]; b.y == rc.Y && b.h == rc.H {
				b.right = max(b.right, right)
				return
			}
		}
		bands = append(bands, band{rc.Y, rc.H, right})
	}
	var edgeX, edgeY, edgeH float32
	edge := false
	var next time.Duration
	for i, wd := range words {
		span := max(50*time.Millisecond, wd.End-wd.Start)
		switch {
		case pos >= wd.Start+span:
			for _, rc := range k.rects[i] {
				lit(rc, rc.X+rc.W)
			}
		case pos >= wd.Start:
			f := float64(pos-wd.Start) / float64(span)
			var total float32
			for _, rc := range k.rects[i] {
				total += rc.W
			}
			rem := f * float64(total)
			for _, rc := range k.rects[i] {
				if rem > float64(rc.W) {
					lit(rc, rc.X+rc.W)
					rem -= float64(rc.W)
					continue
				}
				lit(rc, rc.X+float32(rem))
				edgeX, edgeY, edgeH, edge = rc.X+float32(rem), rc.Y, rc.H, true
				break
			}
		default:
			if d := wd.Start - pos; next == 0 || d < next {
				next = d
			}
		}
	}
	// The bright text draws inside clips, a little wider than the text on
	// the left, where a glyph's ink can pass its bounds.
	for _, b := range bands {
		right := b.right
		p.Clip(ui.Rect{X: r.X - 2, Y: r.Y + b.y, W: right + 2, H: b.h}, 0, func() {
			p.TextLayout(k.layout, r.X, r.Y, white)
		})
	}
	if edge {
		// A soft leading edge eases from bright into the dim ahead in two
		// steps, keeping karaoke smooth without re-emitting the whole paragraph
		// four extra times per frame.
		fw := st.size * 0.45
		for j := range 2 {
			alpha := 0.35 + 0.65*(1-(float32(j)+0.5)/2)
			p.Clip(ui.Rect{X: r.X + edgeX + float32(j)*fw/2, Y: r.Y + edgeY, W: fw / 2, H: edgeH}, 0, func() {
				p.TextLayout(k.layout, r.X, r.Y, white.Alpha(alpha))
			})
		}
	}
	if a.pl.Playing() && !st.quiet && !a.phonePlayerMoving {
		if edge {
			p.AnimationFrameRate(60)
		} else if next > 0 {
			p.After(next)
		}
	}
}

// lyricOmegaPhone is the phone lyric glide's ω: critically damped with
// the spring the rows' poses run, it settles within half a pixel in well
// under the budget lyricScrollTime gives a line change.
const lyricOmegaPhone = 14

// lyricRowSpring is the pose spring of a phone lyric row's glide: its
// numbers are lyricOmegaPhone's, damping 2ω, mass 1.
var lyricRowSpring = ui.SpringOptions{Mass: 1, Stiffness: lyricOmegaPhone * lyricOmegaPhone, Damping: 2 * lyricOmegaPhone, Precision: 0.5}

// phoneLag is a row's lag τ after it was let go: a critically damped
// fall from a at rest, a·(1+ωτ)e^(−ωτ), a until then.
func phoneLag(a float64, tau time.Duration) float64 {
	t := tau.Seconds()
	if t <= 0 {
		return a
	}
	return a * (1 + lyricOmegaPhone*t) * math.Exp(-lyricOmegaPhone*t)
}

// phoneLyricShareMaxLines is how many lines a lyric share selection keeps,
// Apple's LyricsX default: a tap beyond the last replaces the selection.
const phoneLyricShareMaxLines = 2

// startShareSheet shows the system share sheet; swapped out in tests.
var startShareSheet = mygo.Share

// shareInk is the cached shape of a chosen line's text, so the capsule
// painted behind it hugs the ink without shaping it again every frame.
type shareInk struct {
	text   string
	size   float32
	weight int
	height float32
	lang   string
	width  float32
	layout *ui.TextLayout
}

// paintLyricShareCapsule paints Apple's lyric share highlight behind a
// chosen line: a rounded veil (white at 8%, corner 16) reaching Apple's
// 16pt margin past the ink and 7pt above and below it, with the soft glow
// its spec gives (radius 5) breathing through.
func (a *app) paintLyricShareCapsule(p *ui.Painter, r ui.Rect, cell **shareInk, ink string, st linesStyle, lang string) {
	k := *cell
	if k == nil || k.text != ink || k.size != st.size || k.weight != st.weight ||
		k.height != st.lineHeight || k.lang != lang || k.width != r.W {
		k = &shareInk{text: ink, size: st.size, weight: st.weight, height: st.lineHeight,
			lang: lang, width: r.W, layout: ui.ShapeRichText(
				[]ui.Span{{Text: ink, Size: st.size, Weight: st.weight, Lang: lang, LetterSpacing: -0.4}},
				ui.Font{Size: st.size, Weight: st.weight, Lang: lang, LineHeight: st.lineHeight}, r.W+0.5)}
		*cell = k
	}
	w, _ := k.layout.Size()
	// The height reaches past the whole line, a translation under it
	// included, so the capsule covers what is shared.
	box := ui.Rect{X: r.X - 16, Y: r.Y - 7, W: w + 32, H: r.H + 14}
	p.Shadow(box, 16, 0, 0, 5, 0, white.Alpha(0.4))
	p.Fill(box, white.Alpha(0.08), 16)
}

// phoneLyricShareEnter opens the lyric share selection on the line a
// finger long-pressed: the line chosen, the list held where it is.
func (a *app) phoneLyricShareEnter(state *lyricPaneState, i int) {
	state.shareSel = []int{i}
	state.seeking, state.seekStamp, state.seekY = true, time.Now(), state.lyricScroll.Y
	mygo.Haptics.Selection()
}

// phoneLyricShareLeave ends the share selection and hands the list back
// to the line being sung, the way the mode closes in Apple's.
func (a *app) phoneLyricShareLeave(state *lyricPaneState) {
	if len(state.shareSel) == 0 {
		return
	}
	state.shareSel = nil
	state.seeking, state.lyricAt = false, -2
}

// phoneLyricShareTap toggles a tapped line in the share selection. Past
// Apple's two lines a tap replaces the selection with the new line.
func (a *app) phoneLyricShareTap(state *lyricPaneState, i int) {
	for r, s := range state.shareSel {
		if s == i {
			state.shareSel = append(state.shareSel[:r], state.shareSel[r+1:]...)
			mygo.Haptics.Selection()
			return
		}
	}
	if len(state.shareSel) >= phoneLyricShareMaxLines {
		state.shareSel = []int{i}
	} else {
		state.shareSel = append(state.shareSel, i)
	}
	mygo.Haptics.Selection()
}

// phoneLyricShareRun hands the chosen lines to the system share sheet with
// the song's page, as Apple shares the verse with its track. The sheet
// shows over the player; the selection ends as it rises.
func (a *app) phoneLyricShareRun(tr *netease.Track, state *lyricPaneState) {
	lines, _ := a.pl.Lyrics()
	idx := append([]int(nil), state.shareSel...)
	sort.Ints(idx)
	var b strings.Builder
	for _, i := range idx {
		if i >= 0 && i < len(lines) {
			b.WriteString(strings.TrimSpace(lines[i].Text))
			b.WriteString("\n")
		}
	}
	text := strings.TrimRight(b.String(), "\n")
	a.phoneLyricShareLeave(state)
	if text == "" {
		return
	}
	mygo.Haptics.Light()
	// Share shows the sheet and waits for it, so it leaves the UI loop.
	share := mygo.ShareOptions{Text: text}
	if tr.LocalPath == "" && tr.ID > 0 {
		share.URL = fmt.Sprintf("https://music.163.com/song?id=%d", tr.ID)
	}
	go func() { _ = startShareSheet(share) }()
}

// phoneLyricSharePill floats the share controls over the lyrics while
// lines are chosen: a cancel capsule and the share one, rising from the
// pane's bottom edge the way Apple's toolbar does.
func (a *app) phoneLyricSharePill(c *ui.Context, tr *netease.Track, state *lyricPaneState) {
	bar := ui.Row(c.Key("lyric-share-pill")).Absolute().Bottom(12).Left(0).Right(0).ZIndex(6).
		Justify(ui.Center).AlignItems(ui.Center).Gap(10).PassThrough()
	if !c.Preferences().ReduceMotion {
		bar.Transition(ui.ElementTransition{
			Animation: &ui.Animation{Spring: npSpring},
			Enter:     &ui.Motion{Y: 14, Opacity: 0},
			Exit:      &ui.Motion{Y: 14, Opacity: 0},
		})
	}
	bar.Children(func() {
		cancel := ui.ButtonBase(c.Key("share-cancel")).Height(44).Radius(999).Padding(0, 16).Center().
			Background(white.Alpha(0.07)).Shadow(0, 1, 8, 0, black.Alpha(0.25)).
			Label("取消歌词分享").Description("取消选择，返回歌词").OnClick(func() {
			a.phoneLyricShareLeave(state)
		})
		cancel.Children(func() {
			ui.Text(c, "取消").FontSize(14).FontWeight(600).TextColor(white.Alpha(0.85))
		})
		share := ui.ButtonBase(c.Key("share-run")).Height(44).Radius(999).Padding(0, 18).Gap(7).AlignItems(ui.Center).
			Background(white).TextColor(black).Shadow(0, 1, 8, 0, black.Alpha(0.25)).
			Label("分享歌词").Description("轻点选择一行来分享").OnClick(func() {
			a.phoneLyricShareRun(tr, state)
		})
		share.Children(func() {
			ui.Icon(c, iconShare).Size(16, 16).TextColor(black).Shrink(0)
			ui.Text(c, "分享歌词").FontSize(14).FontWeight(600).TextColor(black)
		})
	})
}
