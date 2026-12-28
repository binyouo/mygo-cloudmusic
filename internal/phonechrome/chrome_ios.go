//go:build ios

package phonechrome

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

// Supported reports whether the platform provides native iOS 26 Liquid Glass chrome.
func Supported() bool { return true }

// Connect attaches the native iOS 26 Liquid Glass dock, top navigation bar,
// native menu presenter, toast host, and 120Hz Now Playing transition host to
// the main and Now Playing surface windows.
func Connect(mainHandle, npHandle, prevHandle uintptr, post func(func()), onEvent func(Event)) *Controller {
	native := mygo.Native("cloudmusic_chrome")
	native.On("event", func(raw []byte) {
		var ev Event
		if err := json.Unmarshal(raw, &ev); err != nil {
			return
		}
		if onEvent == nil {
			return
		}
		if post != nil {
			post(func() { onEvent(ev) })
		} else {
			onEvent(ev)
		}
	})

	type op struct {
		method string
		args   any
		isSync bool
	}
	// Single FIFO queue with adjacent-sync coalescing guarantees strict
	// ordering between sync frames, artwork uploads, and imperative commands
	// (openPlayer, closePlayer, presentMenu, showToast, shareText).
	var (
		mu    sync.Mutex
		queue []op
		wake  = make(chan struct{}, 1)
	)
	enqueue := func(o op) {
		mu.Lock()
		if o.isSync && len(queue) > 0 && queue[len(queue)-1].isSync {
			queue[len(queue)-1] = o
		} else {
			queue = append(queue, o)
		}
		mu.Unlock()
		select {
		case wake <- struct{}{}:
		default:
		}
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		err := native.Call(ctx, "attach", map[string]any{
			"mainWindowId": int(mainHandle),
			"npWindowId":   int(npHandle),
			"prevWindowId": int(prevHandle),
		}, nil)
		cancel()
		if err != nil {
			log.Printf("iOS phonechrome attach: %v", err)
		}

		for range wake {
			for {
				mu.Lock()
				if len(queue) == 0 {
					mu.Unlock()
					break
				}
				o := queue[0]
				copy(queue, queue[1:])
				queue[len(queue)-1] = op{}
				queue = queue[:len(queue)-1]
				mu.Unlock()

				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				if err := native.Call(ctx, o.method, o.args, nil); err != nil {
					log.Printf("iOS phonechrome %s: %v", o.method, err)
				}
				cancel()
			}
		}
	}()

	return &Controller{
		push: func(s Snapshot) {
			enqueue(op{method: "sync", args: s, isSync: true})
		},
		setArtwork: func(key, b64 string) {
			enqueue(op{method: "setArtwork", args: map[string]any{"key": key, "b64": b64}})
		},
		openPlayer: func(animated bool) {
			enqueue(op{method: "openPlayer", args: map[string]any{"animated": animated}})
		},
		closePlayer: func(animated bool) {
			enqueue(op{method: "closePlayer", args: map[string]any{"animated": animated}})
		},
		setInline: func(inline bool) {
			enqueue(op{method: "setInline", args: map[string]any{"inline": inline}})
		},
		presentMenu: func(anchor Rect, menu MenuSpec, dark bool) {
			enqueue(op{method: "presentMenu", args: map[string]any{
				"anchor": anchor,
				"menu":   menu,
				"dark":   dark,
			}})
		},
		showToast: func(text string, dark bool) {
			enqueue(op{method: "showToast", args: map[string]any{
				"text": text,
				"dark": dark,
			}})
		},
		shareText: func(text string, anchor Rect) {
			enqueue(op{method: "shareText", args: map[string]any{
				"text":   text,
				"anchor": anchor,
			}})
		},
		presentTextPrompt: func(id, title, message, placeholder, initial, confirmTitle string, dark bool) {
			enqueue(op{method: "presentTextPrompt", args: map[string]any{
				"id":           id,
				"title":        title,
				"message":      message,
				"placeholder":  placeholder,
				"initial":      initial,
				"confirmTitle": confirmTitle,
				"dark":         dark,
			}})
		},
		presentConfirm: func(id, title, message, confirmTitle string, destructive, dark bool) {
			enqueue(op{method: "presentConfirm", args: map[string]any{
				"id":           id,
				"title":        title,
				"message":      message,
				"confirmTitle": confirmTitle,
				"destructive":  destructive,
				"dark":         dark,
			}})
		},
		presentTextSheet: func(title, subtitle, body string, dark bool) {
			enqueue(op{method: "presentTextSheet", args: map[string]any{
				"title":    title,
				"subtitle": subtitle,
				"body":     body,
				"dark":     dark,
			}})
		},
	}
}
