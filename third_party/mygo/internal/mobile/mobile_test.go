package mobile

import (
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/mobile/wire"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/wait"
)

// fakeHost stands for the Swift or Kotlin host: its UI thread is a
// goroutine that runs what is posted to it, in turn.
type fakeHost struct {
	t  *testing.T
	ui chan func()

	mu    sync.Mutex
	calls []uint64
	// answer, when set, answers waited calls by number.
	answer func(op uint64, r *wire.Reader) []byte
	b      *Backend
}

func newFakeHost(t *testing.T) *fakeHost {
	h := &fakeHost{t: t, ui: make(chan func(), 64)}
	go func() {
		for f := range h.ui {
			f()
		}
	}()
	t.Cleanup(func() { close(h.ui) })
	return h
}

func (h *fakeHost) call(msg []byte) []byte {
	r := wire.Reader{Buf: msg}
	op := r.Uvarint()
	h.mu.Lock()
	h.calls = append(h.calls, op)
	answer := h.answer
	h.mu.Unlock()
	if answer != nil {
		if b := answer(op, &r); b != nil {
			return b
		}
	}
	return []byte{}
}

func (h *fakeHost) post() { h.ui <- func() { h.b.t.drain() } }

// onUI runs f on the host's UI thread and waits for it.
func (h *fakeHost) onUI(f func()) {
	done := make(chan struct{})
	h.ui <- func() { f(); close(done) }
	<-done
}

func (h *fakeHost) called(op uint64) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, c := range h.calls {
		if c == op {
			return true
		}
	}
	return false
}

// app is an AppHandler that records what it heard.
type app struct {
	b     *Backend
	ready chan struct{}
	mu    sync.Mutex
	posts []func()
}

func (a *app) Ready() { close(a.ready) }
func (a *app) Dispatch() {
	a.mu.Lock()
	posts := a.posts
	a.posts = nil
	a.mu.Unlock()
	for _, f := range posts {
		f()
	}
}
func (a *app) QuitRequested() bool                               { return true }
func (a *app) Terminating()                                      {}
func (a *app) HotkeyBound(int, string)                           {}
func (a *app) Activated(bool)                                    {}
func (a *app) DidBecomeActive()                                  {}
func (a *app) DidResignActive()                                  {}
func (a *app) OpenURLs([]string)                                 {}
func (a *app) OpenFiles([]string)                                {}
func (a *app) MenuItemClicked(int)                               {}
func (a *app) ThemeChanged()                                     {}
func (a *app) DisplaysChanged()                                  {}
func (a *app) LocaleChanged()                                    {}
func (a *app) PowerEvent(string)                                 {}
func (a *app) NetworkChanged(platform.NetworkStatus)             {}
func (a *app) HotkeyPressed(int)                                 {}
func (a *app) NotificationClicked(string)                        {}
func (a *app) MediaCommand(platform.MediaCommand, time.Duration) {}
func (a *app) MemoryWarning()                                    {}

// startBackend runs a backend with a fake host, its loop on a goroutine of its
// own, the main thread, and returns them once the app is ready.
func startBackend(t *testing.T) (*Backend, *fakeHost) {
	h := newFakeHost(t)
	theHost = h
	t.Cleanup(func() { theHost = nil })
	b := New()
	h.b = b
	a := &app{b: b, ready: make(chan struct{})}
	inited := make(chan error, 1)
	go func() {
		if err := b.Init(a, platform.AppOptions{}); err != nil {
			inited <- err
			return
		}
		inited <- nil
		b.Run()
	}()
	if err := <-inited; err != nil {
		t.Fatal(err)
	}
	wait.For(t, "the app to be ready", a.ready)
	t.Cleanup(b.Quit)
	return b, h
}

// onMain runs f on the backend's main thread and waits for it.
func onMain(b *Backend, f func()) {
	a := b.h.(*app)
	done := make(chan struct{})
	a.mu.Lock()
	a.posts = append(a.posts, func() { f(); close(done) })
	a.mu.Unlock()
	b.Signal()
	<-done
}

// winHandler hears of a window; what a test does not set panics.
type winHandler struct {
	platform.WindowHandler
	willNavigate func(platform.Navigation) bool
	scheme       func(*platform.SchemeRequest)
}

func (w *winHandler) WillNavigate(n platform.Navigation) bool { return w.willNavigate(n) }
func (w *winHandler) SchemeRequest(r *platform.SchemeRequest) { w.scheme(r) }

func encodeEvent(f func(w *wire.Writer)) []byte {
	var w wire.Writer
	f(&w)
	return w.Buf
}

// A handler of an event the UI thread waits for may make calls of the
// host, which the UI thread runs while it waits.
func TestCallWhileHostWaits(t *testing.T) {
	b, h := startBackend(t)
	h.answer = func(op uint64, r *wire.Reader) []byte {
		switch op {
		case wire.CallUserAgent:
			var w wire.Writer
			w.String("Agent/1")
			return w.Buf
		}
		return nil
	}
	var ua string
	wh := &winHandler{willNavigate: func(n platform.Navigation) bool {
		ua = b.windows[1].UserAgent()
		return n.URL == "https://allowed.example/"
	}}
	onMain(b, func() {
		if _, err := b.NewWindow(&platform.WindowOptions{}, wh); err != nil {
			t.Error(err)
		}
	})
	for _, c := range []struct {
		url   string
		allow bool
	}{{"https://allowed.example/", true}, {"https://other.example/", false}} {
		var reply []byte
		h.onUI(func() {
			reply = deliver(encodeEvent(func(w *wire.Writer) {
				w.Uvarint(wire.EventWillNavigate)
				w.Int(1)
				w.String(c.url)
				w.Bool(true)
				w.Bool(true)
				w.Bool(false)
				w.Bool(false)
			}), true)
		})
		if got := (&wire.Reader{Buf: reply}).Bool(); got != c.allow {
			t.Errorf("WillNavigate(%s) = %v, want %v", c.url, got, c.allow)
		}
	}
	if ua != "Agent/1" {
		t.Errorf("UserAgent = %q, want the host's", ua)
	}
}

// A request of the app's scheme is answered with calls of the host, in
// order.
func TestSchemeRequest(t *testing.T) {
	b, h := startBackend(t)
	wh := &winHandler{scheme: func(r *platform.SchemeRequest) {
		if r.URL != "mygo://localhost/index.html" || r.Header["Accept"][0] != "text/html" {
			t.Errorf("request %s %v", r.URL, r.Header)
		}
		r.Responder.Respond(200, map[string][]string{"Content-Type": {"text/html"}})
		r.Responder.Write([]byte("<p>hi"))
		r.Responder.Finish()
	}}
	onMain(b, func() { b.NewWindow(&platform.WindowOptions{}, wh) })
	h.onUI(func() {
		deliver(encodeEvent(func(w *wire.Writer) {
			w.Uvarint(wire.EventSchemeRequest)
			w.Int(1)
			w.Int(7)
			w.String("GET")
			w.String("mygo://localhost/index.html")
			w.Strings([]string{"Accept", "text/html"})
			w.Bytes(nil)
			w.Bool(false)
		}), true)
	})
	wait.Until(t, "the response to finish", func() bool { return h.called(wire.CallSchemeFinish) })
	for _, op := range []uint64{wire.CallSchemeRespond, wire.CallSchemeData} {
		if !h.called(op) {
			t.Errorf("no call %d", op)
		}
	}
}

// A message box answers once the host tells which button was chosen.
func TestMessageBox(t *testing.T) {
	b, h := startBackend(t)
	got := make(chan int, 1)
	onMain(b, func() {
		b.Dialogs().ShowMessageBox(nil, &platform.MessageBoxOptions{Message: "Sure?", Buttons: []string{"Yes", "No"}},
			func(r platform.MessageBoxResult, err error) { got <- r.Response })
	})
	wait.Until(t, "the message box", func() bool { return h.called(wire.CallMessageBox) })
	h.onUI(func() {
		deliver(encodeEvent(func(w *wire.Writer) {
			w.Uvarint(wire.EventMessageBoxResult)
			w.Int(1) // the request
			w.Int(1) // No
		}), true)
	})
	if r := wait.For(t, "the answer", got); r != 1 {
		t.Errorf("Response = %d, want 1", r)
	}
}

// Consecutive queued touch moves for the same finger coalesce to the latest
// position, while down/up transitions and other fingers stay in order.
func TestTouchMoveCoalescing(t *testing.T) {
	touchMsg := func(winID, ptr int, phase string, x, y float64) []byte {
		return encodeEvent(func(w *wire.Writer) {
			w.Uvarint(wire.EventTouch)
			w.Int(winID)
			w.Int(ptr)
			w.String(phase)
			w.String("touch")
			w.Float(x)
			w.Float(y)
			w.Float(1)
			w.Int(1)
			w.Float(0.01)
		})
	}
	b := New()
	b.h = &app{b: b, ready: make(chan struct{})}
	var got []platform.SurfaceEvent
	w := &window{b: b, id: 1, h: &surfaceEventRecorder{on: func(ev platform.SurfaceEvent) {
		got = append(got, ev)
	}}}
	w.s = newSurface(w)
	b.windows[1] = w
	prev := current.Swap(b)
	defer current.Store(prev)

	deliver(touchMsg(1, 1, "down", 10, 10), false)
	deliver(touchMsg(1, 1, "move", 20, 20), false)
	deliver(touchMsg(1, 1, "move", 30, 30), false)
	deliver(touchMsg(1, 1, "move", 40, 40), false)
	deliver(touchMsg(1, 1, "up", 40, 40), false)

	// Queue another burst directly to verify handleAll coalescing too.
	b.mu.Lock()
	b.events = append(b.events,
		event{msg: touchMsg(1, 2, "down", 5, 5)},
		event{msg: touchMsg(1, 2, "move", 15, 15)},
		event{msg: touchMsg(1, 2, "move", 25, 25)},
		event{msg: touchMsg(1, 2, "up", 25, 25)},
	)
	b.mu.Unlock()

	b.handleAll()

	var moves []float64
	var downs, ups int
	for _, ev := range got {
		switch ev.Kind {
		case platform.PointerDown:
			downs++
		case platform.PointerUp:
			ups++
		case platform.PointerMove:
			moves = append(moves, ev.X)
		}
	}
	if downs != 2 || ups != 2 {
		t.Fatalf("downs=%d ups=%d, want 2 and 2", downs, ups)
	}
	// Each down emits a PointerMove at the down point, plus one coalesced move.
	wantMoves := []float64{10, 40, 5, 25}
	if len(moves) != len(wantMoves) {
		t.Fatalf("moves = %v, want %v", moves, wantMoves)
	}
	for i := range wantMoves {
		if moves[i] != wantMoves[i] {
			t.Fatalf("moves[%d] = %v, want %v (all=%v)", i, moves[i], wantMoves[i], moves)
		}
	}
}

type surfaceEventRecorder struct {
	platform.WindowHandler
	on func(platform.SurfaceEvent)
}

func (r *surfaceEventRecorder) SurfaceEvent(ev platform.SurfaceEvent) bool {
	r.on(ev)
	return true
}
