package app

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// Shared iOS continuous-transition curves and spring presets (§3 Rendering & Timing).
var (
	// phoneExpandCurve is the fast-start, slow-finish cubic Bézier (.32, .72, 0, 1)
	// used across phone expansions, collapses, and directional entrances.
	phoneExpandCurve = ui.CubicBezier(0.32, 0.72, 0, 1)

	// Full-screen expansions (450–700 ms on phone).
	phoneFullExpandAnim = ui.Animation{Duration: 520 * time.Millisecond, Ease: phoneExpandCurve}
	phoneNavSpring      = ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.06, Precision: 0.002}}
	phoneCardSpring     = ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.06, Precision: 0.002}

	// Menus, corner panels, and compact drawers (350–500 ms on phone).
	phonePanelAnim   = ui.Animation{Duration: 400 * time.Millisecond, Ease: phoneExpandCurve}
	phonePanelSpring = ui.SpringOptions{Duration: 400 * time.Millisecond, Bounce: 0.08, Precision: 0.002}

	// Selection capsule dual springs: leading edge advances quickly while
	// trailing edge follows, settling in the 400–450 ms window.
	phonePillLeadAnim  = ui.Animation{Spring: ui.SpringOptions{Duration: 245 * time.Millisecond, Bounce: 0.10, Precision: 0.05}}
	phonePillTrailAnim = ui.Animation{Spring: ui.SpringOptions{Duration: 430 * time.Millisecond, Bounce: 0.04, Precision: 0.05}}
	phonePillSettle    = ui.Animation{Duration: 420 * time.Millisecond, Ease: phoneExpandCurve}

	// Same-screen filtering and layout reflows (ease-in-out / low-bounce spring).
	phoneReflowAnim   = ui.Animation{Duration: 400 * time.Millisecond, Ease: ui.EaseInOut}
	phoneReflowSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 400 * time.Millisecond, Bounce: 0.04, Precision: 0.05}}
)

type phonePillStateKey struct{}

type phonePillState struct {
	ready bool
	lastL float32
	lastR float32
	span  float32
	dir   int
}

// phoneElasticPillRect drives a shared selection capsule's local rectangle
// inside host without mutating layout geometry: when target [targetL, targetR]
// shifts, the leading edge advances on phonePillLeadAnim while the trailing
// edge follows on phonePillTrailAnim, stretching mid-flight and compressing
// height by ~15% at peak elongation before settling cleanly back to baseH.
func phoneElasticPillRect(host ui.Element, targetL, targetR, baseY, baseH float32, instant bool) ui.Rect {
	st := ui.Local(host, phonePillStateKey{}, func() phonePillState { return phonePillState{} })
	targetW := max(1, targetR-targetL)
	if !st.ready || targetR <= targetL {
		host.Jump("pill-l", targetL)
		host.Jump("pill-r", targetR)
		*st = phonePillState{
			ready: true,
			lastL: targetL,
			lastR: targetR,
			span:  targetW,
		}
		return ui.Rect{X: targetL, Y: baseY, W: targetW, H: baseH}
	}
	if dL := targetL - st.lastL; abs32(dL) > 0.5 || abs32(targetR-st.lastR) > 0.5 {
		if dL >= 0 {
			st.dir = 1
		} else {
			st.dir = -1
		}
		st.span = max(abs32(dL), targetW)
		st.lastL, st.lastR = targetL, targetR
	}

	lAnim, rAnim := phonePillTrailAnim, phonePillTrailAnim
	switch {
	case instant:
		lAnim, rAnim = phoneTabTouch, phoneTabTouch
	case st.dir >= 0:
		rAnim = phonePillLeadAnim
	default:
		lAnim = phonePillLeadAnim
	}

	curL := host.AnimateTo("pill-l", targetL, lAnim)
	curR := host.AnimateTo("pill-r", targetR, rAnim)
	l, r := min(curL, curR), max(curL, curR)
	w := max(min(targetW, 12), r-l)

	denom := max(st.span*0.36, targetW*0.34, 10)
	stretch := clamp01((w - targetW) / denom)
	h := baseH * (1 - 0.15*stretch)
	y := baseY + (baseH-h)*0.5
	return ui.Rect{X: l, Y: y, W: w, H: h}
}

type phoneDirSlotKey struct{}

// phoneDirectionalDeck wraps a tab-switched or segmented body on the phone so
// newly selected content enters from the chosen tab's side while outgoing
// content leaves to the opposite side over 420ms without locking input.
func phoneDirectionalDeck(c *ui.Context, key any, slot int, build func()) {
	deck := ui.Column(c.Key(key)).MinWidth(0).PassThrough()
	prev := ui.Local(deck, phoneDirSlotKey{}, func() int { return slot })
	dir := 0
	if *prev != slot {
		if slot > *prev {
			dir = 1
		} else {
			dir = -1
		}
		*prev = slot
	}
	reduced := c.Preferences().ReduceMotion
	if !reduced && dir != 0 {
		deck.ChildExit(ui.Motion{
			XPercent: float32(-12 * dir),
			Opacity:  0,
		})
	}
	deck.Children(func() {
		pane := ui.Column(c.Key(slot)).MinWidth(0)
		if !reduced {
			enter := &ui.Motion{Opacity: 0}
			if dir != 0 {
				enter.XPercent = float32(18 * dir)
			}
			pane.Transition(ui.ElementTransition{
				Animation:    &phonePillSettle,
				ExitDuration: 130 * time.Millisecond, // Outgoing fades within first ~30%
				Enter:        enter,
				Exit:         &ui.Motion{Opacity: 0},
			})
		}
		pane.Children(build)
	})
}
