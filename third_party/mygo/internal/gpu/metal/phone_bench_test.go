//go:build darwin && !ios

package metal

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/scene"
)

// phoneGlassScene constructs a 1179x2556 (iPhone 15 Pro @ 3x) scene mirroring
// the phone app's scrolled pages: cards, shadows, a progressive top blur edge,
// and multiple floating Liquid Glass controls.
func phoneGlassScene(topEdgePasses int, glassBoxes []scene.Rect, blur float32, groupShadows bool) *scene.Scene {
	const w, h = 1179, 2556
	s := &scene.Scene{Width: w, Height: h, Clear: scene.Color{R: 245, G: 245, B: 247, A: 255}}
	s.Ops = append(s.Ops, scene.Op{Kind: scene.OpFill, Rect: scene.Rect{W: w, H: h}, Color: scene.Color{R: 245, G: 245, B: 247, A: 255}})
	// 18 list rows with cover cards, text placeholders, and dividers.
	for i := range 18 {
		y := float32(180 + i*140)
		card := scene.Rect{X: 48, Y: y, W: w - 96, H: 124}
		s.Ops = append(s.Ops,
			scene.Op{Kind: scene.OpFill, Rect: card, Radii: scene.Uniform(36), Continuous: true, Color: scene.Color{R: 255, G: 255, B: 255, A: 255}},
			scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: 72, Y: y + 18, W: 88, H: 88}, Radii: scene.Uniform(18), Continuous: true, Color: scene.Color{R: 210, G: 60, B: 70, A: 255}},
			scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: 184, Y: y + 28, W: 460, H: 24}, Radii: scene.Uniform(8), Color: scene.Color{R: 28, G: 28, B: 32, A: 255}},
			scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: 184, Y: y + 66, W: 300, H: 18}, Radii: scene.Uniform(6), Color: scene.Color{R: 130, G: 130, B: 140, A: 255}},
		)
	}
	fx := &scene.Effect{
		Name:     "bench-glass",
		Backdrop: true,
		Metal: scene.EffectCode{
			Source: `float4 effect(float2 p, Effect e, texture2d<float> backdrop) {
				float3 c = sampleBackdrop(backdrop, e, p);
				c = mix(c, float3(0.98, 0.99, 1.0), 0.45);
				return float4(c, 1.0);
			}`,
		},
	}
	// Top progressive blur edge (6 stacked levels at 3x scale for Radius=11).
	topBlurs := []float32{1.03, 2.06, 4.12, 8.25, 16.5, 33.0}
	for i := range min(topEdgePasses, len(topBlurs)) {
		s.Ops = append(s.Ops, scene.Op{
			Kind:  scene.OpEffect,
			Rect:  scene.Rect{X: 0, Y: 0, W: w, H: 345},
			Start: int32(len(s.Effects)),
		})
		s.Effects = append(s.Effects, scene.EffectOp{Effect: fx, Blur: topBlurs[i]})
	}
	if groupShadows {
		for _, r := range glassBoxes {
			s.Ops = append(s.Ops, scene.Op{
				Kind:      scene.OpShadow,
				Rect:      r,
				Radii:     scene.Uniform(min(r.W, r.H) / 2),
				Cast:      r,
				CastRadii: scene.Uniform(min(r.W, r.H) / 2),
				Blur:      72,
				Color:     scene.Color{R: 0, G: 0, B: 0, A: 28},
			})
		}
		for _, r := range glassBoxes {
			s.Ops = append(s.Ops, scene.Op{
				Kind:       scene.OpEffect,
				Rect:       r,
				Radii:      scene.Uniform(min(r.W, r.H) / 2),
				Continuous: true,
				Start:      int32(len(s.Effects)),
			})
			s.Effects = append(s.Effects, scene.EffectOp{Effect: fx, Blur: blur})
		}
	} else {
		for _, r := range glassBoxes {
			s.Ops = append(s.Ops, scene.Op{
				Kind:      scene.OpShadow,
				Rect:      r,
				Radii:     scene.Uniform(min(r.W, r.H) / 2),
				Cast:      r,
				CastRadii: scene.Uniform(min(r.W, r.H) / 2),
				Blur:      72,
				Color:     scene.Color{R: 0, G: 0, B: 0, A: 28},
			})
			s.Ops = append(s.Ops, scene.Op{
				Kind:       scene.OpEffect,
				Rect:       r,
				Radii:      scene.Uniform(min(r.W, r.H) / 2),
				Continuous: true,
				Start:      int32(len(s.Effects)),
			})
			s.Effects = append(s.Effects, scene.EffectOp{Effect: fx, Blur: blur})
		}
	}
	return s
}

func BenchmarkPhoneFrameMetal(b *testing.B) {
	glassBoxes := []scene.Rect{
		{X: 48, Y: 186, W: 220, H: 108},  // back capsule
		{X: 960, Y: 186, W: 171, H: 108}, // toolbar capsule
		{X: 48, Y: 2040, W: 1083, H: 168}, // mini player
		{X: 48, Y: 2232, W: 885, H: 174},  // tab capsule
		{X: 60, Y: 2244, W: 215, H: 150},  // nested glassLens
		{X: 957, Y: 2232, W: 174, H: 174}, // search orb
	}
	cases := []struct {
		name         string
		iosLegacy    bool
		topPasses    int
		glassBoxes   []scene.Rect
		blur         float32
		groupShadows bool
	}{
		{"current_ios_general_6top_6glass", true, 6, glassBoxes, 28.5, false},
		{"specialized_1top_5glass_interleaved", false, 1, append(append([]scene.Rect{}, glassBoxes[:4]...), glassBoxes[5]), 32.25, false},
		{"specialized_1top_5glass_grouped", false, 1, append(append([]scene.Rect{}, glassBoxes[:4]...), glassBoxes[5]), 32.25, true},
		{"specialized_0top_4glass_grouped", false, 0, []scene.Rect{glassBoxes[0], glassBoxes[2], glassBoxes[3], glassBoxes[5]}, 32.25, true},
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			s := phoneGlassScene(tc.topPasses, tc.glassBoxes, tc.blur, tc.groupShadows)
			o, err := NewOffscreen(s.Width, s.Height)
			if err != nil {
				b.Skip("no Metal:", err)
			}
			defer o.Release()
			if tc.iosLegacy {
				o.r.canSpecialize = false
				o.r.b.Classes = false
			}
			// Warm pipelines.
			for range 5 {
				if _, err := o.Render(s); err != nil {
					b.Fatal(err)
				}
			}
			var gpu, encoded time.Duration
			b.ResetTimer()
			for b.Loop() {
				d, err := o.Render(s)
				if err != nil {
					b.Fatal(err)
				}
				gpu += d
				encoded += o.Encoded()
			}
			b.ReportMetric(gpu.Seconds()*1000/float64(b.N), "GPU-ms")
			b.ReportMetric(encoded.Seconds()*1000/float64(b.N), "encode-ms")
			b.ReportMetric(float64(len(o.r.b.Backdrops)), "backdrops")
			b.ReportMetric(float64(len(o.r.b.Batches)), "batches")
		})
	}
}
