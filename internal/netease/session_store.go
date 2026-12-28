//go:build !darwin || !mygo_local_keychain

package netease

import (
	"errors"

	"github.com/egoist/mygo"
)

// legacyIdentifier was the app's identifier up to 0.1.27. The system keeps
// secrets under the identifier, so a login made by those versions is there.
const legacyIdentifier = "dev.egoist.cloudmusic"

type secretStore interface {
	Get(key string) ([]byte, error)
	Set(key string, value []byte) error
	Delete(key string) error
}

func getStoredSession() ([]byte, error) {
	return movedSession(mygo.Secrets, mygo.Secrets.Service(legacyIdentifier))
}

func setStoredSession(b []byte) error { return mygo.Secrets.Set(sessionSecret, b) }

func deleteStoredSession() error {
	return deleteSessions(mygo.Secrets, mygo.Secrets.Service(legacyIdentifier))
}

// movedSession returns the session in current, first moving it there from
// legacy when current has none. A legacy one that can't be read, as when the
// user refuses the keychain's question, counts as none: they sign in again.
func movedSession(current, legacy secretStore) ([]byte, error) {
	b, err := current.Get(sessionSecret)
	if !errors.Is(err, mygo.ErrSecretNotFound) {
		return b, err
	}
	old, legacyErr := legacy.Get(sessionSecret)
	if legacyErr != nil {
		return nil, err
	}
	// The old copy goes only once the new one is saved.
	if current.Set(sessionSecret, old) == nil {
		_ = legacy.Delete(sessionSecret)
	}
	return old, nil
}

// deleteSessions deletes the legacy session too: left behind, it would sign
// the listener in again at the next start.
func deleteSessions(current, legacy secretStore) error {
	return errors.Join(legacy.Delete(sessionSecret), current.Delete(sessionSecret))
}
