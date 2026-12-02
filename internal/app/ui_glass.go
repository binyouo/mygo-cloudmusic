package app

import (
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// liquidGlassKind selects the optical profile of a Liquid Glass surface.
type liquidGlassKind uint8

const (
	// glassRegular is the translucent floating glass for dock capsules,
	// mini players, search orbs, and navigation buttons.
	glassRegular liquidGlassKind = iota
	// glassClear is the crystal-clear refractive glass placed over dark
	// blurred artwork headers and detail action bars.
	glassClear
	// glassLens is the nested selection pill inside a glass bar; raising
	// Lift (0→1) morphs it into a clear magnifying Liquid Glass droplet.
	glassLens
)

// liquidGlass is a custom ui.Material rendered by a GPU/CPU fragment shader
// (ui/shader) with curved bezel refraction, subtle chromatic dispersion,
// vibrant translucent body tone, and razor-sharp dual-angle Fresnel specular
// rim lighting.
type liquidGlass struct {
	Kind        liquidGlassKind
	Tint        ui.Color
	Interactive bool
	Lift        float32 // 0..1: elevates refraction, clarity and specular light (e.g. active tab drag)
	OnDark      bool    // use dark-backdrop optics even in light mode (over dark artwork headers)
	grow        float32
	hover       float32
}

type (
	liquidPressKey struct{}
	liquidHoverKey struct{}
)

// BuildMaterial animates press and hover feedback on interactive glass
// without requesting frames at rest.
func (g liquidGlass) BuildMaterial(e ui.Element) ui.Material {
	if !g.Interactive {
		return g
	}
	pressTarget, hoverTarget := float32(0), float32(0)
	if e.Pressed() {
		pressTarget = 1
	}
	if e.Hovered() {
		hoverTarget = 1
	}
	g.grow = e.Animate(liquidPressKey{}, pressTarget, 140*time.Millisecond)
	g.hover = e.Animate(liquidHoverKey{}, hoverTarget, 120*time.Millisecond)
	return g
}

// PaintMaterial renders the Liquid Glass surface over box rounded by radii.
func (g liquidGlass) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	if box.W <= 0 || box.H <= 0 {
		return
	}
	if g.grow > 0 {
		dx, dy := 1.1*g.grow, 0.55*g.grow
		box = ui.Rect{X: box.X - dx, Y: box.Y - dy, W: box.W + 2*dx, H: box.H + 2*dy}
		for i := range radii {
			if radii[i] > 0 {
				radii[i] += dy
			}
		}
	}
	if p.Preferences().ReduceTransparency {
		paintLiquidOpaque(p, box, radii, g)
		return
	}
	dark := p.Theme().Dark || g.OnDark
	m := min(box.W, box.H)
	lift := clamp01(g.Lift)
	energy := clamp01(g.hover*0.55 + g.grow*0.95)

	var (
		blur       float32
		bezel      float32
		refraction float32
		dispersion float32
		sat        float32
		veil       ui.Color
		rimPeak    float32
		rimAmbient float32
		rimWidth   float32
		sheen      float32
		caustic    float32
		edgeDark   float32
	)

	switch g.Kind {
	case glassClear:
		blur = 6.0
		bezel = min(m*0.46, 14.0)
		refraction = bezel * 0.90
		dispersion = 0.24
		sat = 1.32
		veil = ui.RGBA(22, 24, 30, 0.16)
		rimPeak = 0.52
		rimAmbient = 0.06
		rimWidth = 0.92
		sheen = 0.032
		caustic = 0.025
		edgeDark = 0.0

	case glassLens:
		bezel = min(m*0.46, 13.0)
		if dark {
			blur = lerp(3.5, 1.2, lift)
			refraction = bezel * lerp(0.35, 1.25, lift)
			dispersion = lerp(0.06, 0.28, lift)
			sat = lerp(1.22, 1.48, lift)
			veil = ui.RGBA(255, 255, 255, lerp(0.13, 0.06, lift))
			rimPeak = lerp(0.32, 0.65, lift)
			rimAmbient = lerp(0.035, 0.08, lift)
			rimWidth = lerp(0.85, 1.05, lift)
			sheen = lerp(0.024, 0.065, lift)
			caustic = lerp(0.015, 0.045, lift)
			edgeDark = 0.0
		} else {
			blur = lerp(3.5, 1.2, lift)
			refraction = bezel * lerp(0.30, 1.25, lift)
			dispersion = lerp(0.05, 0.26, lift)
			sat = lerp(1.16, 1.40, lift)
			// At rest, a cool translucent pill distinguishes the active tab
			// even over pure white; while dragging (Lift→1) it clears into a
			// magnifying Liquid Glass droplet.
			veil = ui.RGBA(120, 124, 136, lerp(0.105, 0.03, lift))
			rimPeak = lerp(0.68, 0.92, lift)
			rimAmbient = lerp(0.12, 0.20, lift)
			rimWidth = lerp(0.85, 1.05, lift)
			sheen = lerp(0.035, 0.075, lift)
			caustic = lerp(0.015, 0.045, lift)
			edgeDark = lerp(0.035, 0.065, lift)
		}

	default: // glassRegular
		blur = 9.5
		bezel = min(m*0.45, 15.0)
		refraction = bezel * 0.78
		if dark {
			dispersion = 0.22
			sat = 1.62
			veil = ui.RGBA(34, 36, 42, 0.42)
			rimPeak = 0.46
			rimAmbient = 0.055
			rimWidth = 0.90
			sheen = 0.028
			caustic = 0.024
			edgeDark = 0.0
		} else {
			dispersion = 0.18
			sat = 1.40
			veil = ui.RGBA(252, 253, 255, 0.56)
			rimPeak = 0.84
			rimAmbient = 0.14
			rimWidth = 0.90
			sheen = 0.038
			caustic = 0.024
			edgeDark = 0.072
		}
	}

	if energy > 0 {
		rimPeak = min(rimPeak+0.22*energy, 1.0)
		sheen = min(sheen+0.04*energy, 0.16)
		caustic = min(caustic+0.025*energy, 0.10)
	}
	if p.Preferences().HighContrast {
		rimPeak = min(rimPeak+0.24, 1.0)
		rimAmbient = min(rimAmbient+0.12, 0.40)
		rimWidth = max(rimWidth, 1.25)
		if !dark {
			edgeDark = max(edgeDark, 0.16)
		}
	}

	tint := g.Tint
	tintAlpha := float32(tint.A) / 255.0
	if tintAlpha > 0 {
		// Preserve crisp glass optics over semantic tints (e.g. ruby search orb).
		tintAlpha = min(tintAlpha*0.84, 0.86)
		if tintAlpha > 0.45 {
			rimPeak = max(rimPeak, 0.68)
			rimAmbient = max(rimAmbient, 0.08)
			sheen = max(sheen, 0.045)
			caustic = 0.02
			edgeDark *= 0.25
		}
	}

	rad := min(max(radii[0], radii[1], radii[2], radii[3]), m/2)

	// Primary key light from top-left (~-56°), matching iOS overhead speculars.
	const lightAngle = -0.98
	liquidGlassShader().Draw(p, box, shader.Options{
		BackdropBlur: blur,
		Radius:       rad,
		Uniforms: map[string]any{
			"Radius":     rad,
			"Bezel":      bezel,
			"Refraction": refraction,
			"Dispersion": dispersion,
			"Saturation": sat,
			"Veil":       veil,
			"Tint":       []float32{float32(tint.R) / 255, float32(tint.G) / 255, float32(tint.B) / 255, tintAlpha},
			"RimPeak":    rimPeak,
			"RimAmbient": rimAmbient,
			"RimWidth":   rimWidth,
			"Sheen":      sheen,
			"Caustic":    caustic,
			"EdgeDark":   edgeDark,
			"Light":      []float32{float32(math.Cos(lightAngle)), float32(math.Sin(lightAngle))},
		},
	})
}

func paintLiquidOpaque(p *ui.Painter, box ui.Rect, radii [4]float32, g liquidGlass) {
	t := p.Theme()
	c := t.Surface
	if g.Kind == glassClear {
		c = t.Background
	}
	if g.Tint.A > 0 {
		c = c.Mix(g.Tint, float32(g.Tint.A)/255*0.88)
	}
	p.FillRadii(box, radii, c)
	if p.Preferences().HighContrast {
		p.Stroke(box, t.Border, max(radii[0], radii[1], radii[2], radii[3]), 1)
	}
}

// glassShadowColor returns a soft ambient drop-shadow color tailored for
// floating Liquid Glass capsules.
func glassShadowColor(dark bool) ui.Color {
	if dark {
		return ui.RGBA(0, 0, 0, 0.34)
	}
	return ui.RGBA(0, 0, 0, 0.11)
}

// phoneTopEdge is a soft progressive blur and translucent background veil
// behind the phone's top navigation bar, dissolving scrolled content without
// a hard horizontal hairline seam.
type phoneTopEdge struct {
	Background ui.Color
}

func (e phoneTopEdge) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	if box.W <= 0 || box.H <= 0 {
		return
	}
	bg := e.Background
	if bg.A == 0 {
		bg = p.Theme().Background
	}
	if p.Preferences().ReduceTransparency {
		bg.A = 255
		p.FillRadii(box, radii, bg)
		return
	}
	glass.Blur{
		Radius: 11,
		Mask: &ui.LinearGradient{
			From:  ui.RGB(0, 0, 0),
			To:    ui.Transparent,
			Angle: 180,
			Start: 0.48,
			End:   1,
		},
	}.PaintMaterial(p, box, radii)
	p.FillGradient(box, ui.LinearGradient{
		Angle: 180,
		Stops: []ui.GradientStop{
			{Color: bg.Alpha(0.84), At: 0},
			{Color: bg.Alpha(0.62), At: 0.55},
			{Color: bg.Alpha(0.20), At: 0.82},
			{Color: bg.Alpha(0), At: 1},
		},
	}, 0)
}

// paintPillHighlight paints a subtle directional top-specular edge on an
// opaque raised pill (such as a segmented control thumb) without drawing a
// flat wireframe border.
func paintPillHighlight(p *ui.Painter, r ui.Rect, radius float32, dark bool) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	topAlpha := float32(0.55)
	if dark {
		topAlpha = 0.18
	}
	p.FillGradient(r, ui.LinearGradient{
		Angle: 180,
		Stops: []ui.GradientStop{
			{Color: ui.RGBA(255, 255, 255, topAlpha*0.24), At: 0},
			{Color: ui.RGBA(255, 255, 255, 0), At: 0.42},
		},
	}, radius)
	p.Stroke(r, ui.RGBA(255, 255, 255, topAlpha*0.42), radius, 0.5)
}

const liquidGlassSource = `package main

var Radius float
var Bezel float
var Refraction float
var Dispersion float
var Saturation float
var Veil vec4
var Tint vec4
var RimPeak float
var RimAmbient float
var RimWidth float
var Sheen float
var Caustic float
var EdgeDark float
var Light vec2

func Fragment(dst vec4, pos vec2) vec4 {
	size := rectSize()
	h := size * 0.5
	q := pos - h
	aq := abs(q)
	a := aq - (h - Radius)
	d := length(max(a, 0.0)) + min(max(a.x, a.y), 0.0) - Radius
	t := max(-d, 0.0)

	nearBezel := t < Bezel
	nearRim := t < RimWidth*3.0

	var n vec2
	var c vec3
	if nearBezel || nearRim {
		srad := min(Radius*1.35, min(h.x, h.y))
		sa := aq - (h - srad)
		if sa.x > 0.0 || sa.y > 0.0 {
			sm := max(sa, 0.0)
			sl := length(sm)
			if sl > 0.00001 {
				n = sign(q) * sm / sl
			}
		} else if sa.x > sa.y {
			n = vec2(sign(q.x), 0.0)
		} else {
			n = vec2(0.0, sign(q.y))
		}
	}

	if nearBezel && Refraction > 0.01 {
		u := 1.0 - t/Bezel
		u2 := u * u
		v := max(1.0-u2*u2, 0.0001)
		la := sqrt(v * sqrt(v))
		lb := u2 * u
		ln := sqrt(la*la + lb*lb)
		ls := lb / ln
		lc := la / ln
		st := ls / 1.48
		ct := sqrt(max(1.0-st*st, 0.0001))
		disp := Refraction * ((ls*ct - lc*st) / (lc*ct + ls*st) / 1.08)
		if disp > 0.02 && Dispersion > 0.001 {
			c = vec3(
				backdropSample(pos-n*(disp*(1.0-Dispersion))).r,
				backdropSample(pos-n*disp).g,
				backdropSample(pos-n*(disp*(1.0+Dispersion))).b,
			)
		} else {
			c = backdropSample(pos - n*disp).rgb
		}
	} else {
		c = backdropSample(pos).rgb
	}

	// Vibrancy lift + translucent glass body veil.
	luma := dot(c, vec3(0.2126, 0.7152, 0.0722))
	c = mix(clamp(mix(vec3(luma), c, Saturation), 0.0, 1.0), Veil.rgb, Veil.a)
	if Tint.a > 0.001 {
		c = mix(c, Tint.rgb, Tint.a)
	}

	// Delicate top-down surface sheen + tight directional inner bezel glint.
	lit := smoothstep(0.45, 0.0, pos.y/max(size.y, 1.0)) * Sheen
	var spec float
	if nearBezel || nearRim {
		ndL := dot(n, Light)
		topS := max(ndL, 0.0)
		botS := max(-ndL, 0.0)
		spec = min(topS*sqrt(topS)+0.52*botS*botS, 1.0)
		if nearBezel && Caustic > 0.001 {
			lit += exp(-t/max(Bezel*0.24, 1.5)) * Caustic * (0.25 + 0.75*spec)
		}
	}
	if lit > 0.0005 {
		c = mix(c, vec3(1.0), min(lit, 0.35))
	}

	// Razor-sharp dual-angle Fresnel specular rim (no dark sides, no wireframe).
	if nearRim {
		r := t / max(RimWidth, 0.45)
		rimStr := (RimAmbient + (RimPeak-RimAmbient)*spec) * exp(-r*r)
		c = mix(c, vec3(1.0), min(rimStr, 0.95))
		if EdgeDark > 0.001 && t < 1.0 {
			c = mix(c, vec3(0.06, 0.09, 0.16), EdgeDark*(1.0-t)*(1.0-0.6*spec))
		}
	}

	return vec4(clamp(c, 0.0, 1.0), 1.0)
}
`

var liquidGlassShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(liquidGlassSource)
})
