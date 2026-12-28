//go:build !ios

package phonechrome

// Supported reports whether the platform provides native iOS 26 Liquid Glass chrome.
func Supported() bool { return false }

// Connect returns nil outside iOS so callers fall back to Go rendering.
func Connect(_, _, _ uintptr, _ func(func()), _ func(Event)) *Controller { return nil }
