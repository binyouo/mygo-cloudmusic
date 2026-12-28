//go:build !darwin || !mygo_local_keychain

package netease

import (
	"errors"
	"testing"

	"github.com/egoist/mygo"
)

type fakeSecrets struct {
	value          []byte
	getErr, setErr error
}

func (s *fakeSecrets) Get(string) ([]byte, error) {
	if s.getErr != nil {
		return nil, s.getErr
	}
	if s.value == nil {
		return nil, mygo.ErrSecretNotFound
	}
	return s.value, nil
}

func (s *fakeSecrets) Set(_ string, b []byte) error {
	if s.setErr == nil {
		s.value = b
	}
	return s.setErr
}

func (s *fakeSecrets) Delete(string) error { s.value = nil; return nil }

// A login saved under the app's former identifier moves to the new one.
func TestLegacySessionMoves(t *testing.T) {
	current, legacy := &fakeSecrets{}, &fakeSecrets{value: []byte("old")}
	b, err := movedSession(current, legacy)
	if err != nil || string(b) != "old" || string(current.value) != "old" || legacy.value != nil {
		t.Fatalf("got %q, %v; current %q, legacy %q", b, err, current.value, legacy.value)
	}
}

// A login that can't be saved anew still signs in, and keeps its old copy.
func TestLegacySessionKeptWhenSavingFails(t *testing.T) {
	current, legacy := &fakeSecrets{setErr: errors.New("locked")}, &fakeSecrets{value: []byte("old")}
	b, err := movedSession(current, legacy)
	if err != nil || string(b) != "old" || string(legacy.value) != "old" {
		t.Fatalf("got %q, %v; legacy %q", b, err, legacy.value)
	}
}

// An old login never replaces a newer one, nor one that failed to read.
func TestLegacySessionDoesNotReplaceCurrent(t *testing.T) {
	legacy := &fakeSecrets{value: []byte("old")}
	if b, err := movedSession(&fakeSecrets{value: []byte("new")}, legacy); err != nil || string(b) != "new" {
		t.Fatalf("got %q, %v", b, err)
	}
	locked := errors.New("locked")
	if b, err := movedSession(&fakeSecrets{getErr: locked}, legacy); !errors.Is(err, locked) || b != nil {
		t.Fatalf("got %q, %v", b, err)
	}
}

// An old login the system won't hand over leaves the listener signed out.
func TestUnreadableLegacySessionIsNone(t *testing.T) {
	_, err := movedSession(&fakeSecrets{}, &fakeSecrets{getErr: errors.New("denied")})
	if !errors.Is(err, mygo.ErrSecretNotFound) {
		t.Fatal(err)
	}
}

// Signing out leaves no old login to sign in with at the next start.
func TestSignOutDeletesLegacySession(t *testing.T) {
	current, legacy := &fakeSecrets{value: []byte("new")}, &fakeSecrets{value: []byte("old")}
	if err := deleteSessions(current, legacy); err != nil {
		t.Fatal(err)
	}
	if _, err := movedSession(current, legacy); !errors.Is(err, mygo.ErrSecretNotFound) {
		t.Fatal("still signed in")
	}
}
