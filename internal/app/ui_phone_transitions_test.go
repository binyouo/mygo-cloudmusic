package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// Switching tabs stretches the shared selection capsule leading-edge-first, compresses its height by ~15% at peak stretch, supports mid-flight reversal, and settles with zero pending frames.
func TestPhoneElasticPillStretchAndIdle(t *testing.T) {
	a := newTestApp()
	a.phone = true
	a.profile = &netease.Profile{UserID: 1, Nickname: "乐迷"}
	a.mine = []netease.Playlist{{ID: 10, Name: "自建歌单"}}
	a.saved = []netease.Playlist{{ID: 11, Name: "收藏歌单"}}
	a.podcastTab = &podcastTab{hotPage: paged{loaded: true}}
	a.feedPage = paged{loaded: true}

	tt := ui.NewTester(a.view, 390, 844)
	tt.SetInsets(47, 0, 34, 0)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("phone view requested frames at rest before tab switch")
	}

	rest := a.phoneTabPillRect
	if rest.W <= 0 || rest.H <= 0 {
		t.Fatalf("expected non-empty resting tab pill rect, got %+v", rest)
	}

	// Switch from 推荐 (0) to 我的 (3): leading edge advances first, stretching width and compressing height ~15%.
	tapPhone(t, tt, "我的")
	minH := rest.H
	maxW := rest.W
	for range 8 {
		tt.Advance(25 * time.Millisecond)
		tt.Frame()
		cur := a.phoneTabPillRect
		if cur.W > maxW {
			maxW = cur.W
		}
		if cur.H > 0 && cur.H < minH {
			minH = cur.H
		}
	}
	if maxW < rest.W*1.25 {
		t.Fatalf("expected tab pill to stretch mid-flight: rest.W=%.2f maxW=%.2f", rest.W, maxW)
	}
	squash := 1 - minH/rest.H
	if squash < 0.08 || squash > 0.20 {
		t.Fatalf("expected ~15%% peak height compression during stretch, got %.1f%% (rest.H=%.2f minH=%.2f)", squash*100, rest.H, minH)
	}

	// Mid-flight interruption: reverse to 播客 before settling — input must never lock.
	tapPhone(t, tt, "播客")
	if a.phoneTab != pagePodcasts {
		t.Fatalf("mid-flight tab tap was ignored: phoneTab=%v", a.phoneTab)
	}

	tt.Advance(time.Second)
	tt.Frame()
	tt.Advance(time.Second)
	if tt.FramePending() {
		t.Fatal("elastic tab pill kept requesting frames after settling")
	}
	settled := a.phoneTabPillRect
	if abs32(settled.H-rest.H) > 0.5 || abs32(settled.W-rest.W) > 1.0 {
		t.Fatalf("settled tab pill did not restore dimensions: rest=%+v settled=%+v", rest, settled)
	}

	// Segmented control on 我的 shares the same elastic stretch & ~15% height squash.
	tapPhone(t, tt, "我的")
	tt.Advance(time.Second)
	tt.Frame()
	segRest := a.phoneSegPillRect
	if segRest.W <= 0 || segRest.H <= 0 {
		t.Fatalf("expected non-empty segmented pill rect on 我的, got %+v", segRest)
	}
	tapPhone(t, tt, "收藏歌单")
	segMaxW, segMinH := segRest.W, segRest.H
	for range 8 {
		tt.Advance(25 * time.Millisecond)
		tt.Frame()
		cur := a.phoneSegPillRect
		if cur.W > segMaxW {
			segMaxW = cur.W
		}
		if cur.H > 0 && cur.H < segMinH {
			segMinH = cur.H
		}
	}
	if segMaxW < segRest.W*1.15 || 1-segMinH/segRest.H < 0.08 {
		t.Fatalf("segmented pill did not stretch/squash: rest=%+v maxW=%.2f minH=%.2f", segRest, segMaxW, segMinH)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("segmented pill kept requesting frames after settling")
	}

	// ReduceMotion jumps directly to target without stretching.
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tapPhone(t, tt, "推荐")
	tt.Frame()
	if abs32(a.phoneTabPillRect.W-rest.W) > 1.0 || abs32(a.phoneTabPillRect.H-rest.H) > 0.5 {
		t.Fatalf("ReduceMotion did not jump tab pill cleanly: %+v vs %+v", a.phoneTabPillRect, rest)
	}
}
