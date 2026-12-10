package phonechrome

import "testing"

// ScrollMinimizer collapses the dock inline on sustained downward scroll,
// restores it on upward scroll or near top, and resets on route change or
// non-scrollable pages.
func TestScrollMinimizerTransitions(t *testing.T) {
	var m ScrollMinimizer
	if m.Update("home", 0, 800, true) {
		t.Fatal("started inline at top")
	}
	if m.Update("home", 20, 800, true) {
		t.Fatal("collapsed before passing minimum offset")
	}
	if m.Update("home", 40, 800, true) {
		t.Fatal("collapsed before passing minimum offset 44pt")
	}
	// Reset at y=50 on a fresh route and verify small downward nudge (<28pt) does not collapse yet.
	if m.Update("fresh", 50, 800, true) {
		t.Fatal("started inline on fresh route")
	}
	if m.Update("fresh", 66, 800, true) {
		t.Fatal("collapsed before sustained 28pt downward delta")
	}
	if !m.Update("fresh", 90, 800, true) {
		t.Fatal("expected inline collapse after sustained downward scroll")
	}
	// Tiny jitter up must not bounce out of inline mode.
	if !m.Update("fresh", 84, 800, true) {
		t.Fatal("bounced out of inline on tiny upward jitter")
	}
	// Sustained upward scroll restores regular dock.
	if m.Update("fresh", 60, 800, true) {
		t.Fatal("expected regular dock after upward scroll")
	}
	// Collapse again, then switch routes — must reset to regular.
	m.Update("fresh", 90, 800, true)
	m.Update("fresh", 130, 800, true)
	if !m.Inline() {
		t.Fatal("expected inline before route change")
	}
	if m.Update("playlist:1", 200, 800, true) {
		t.Fatal("expected route switch to restore regular dock")
	}
	// Short pages never collapse.
	m.SetInline(true)
	if m.Update("playlist:1", 60, 80, true) {
		t.Fatal("short page stayed inline")
	}
	// Ineligible states (no track or sorting) restore regular dock.
	m.SetInline(true)
	if m.Update("home", 200, 800, false) {
		t.Fatal("ineligible state stayed inline")
	}
}
