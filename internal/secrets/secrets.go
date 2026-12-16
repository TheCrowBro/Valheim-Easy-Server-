// Package secrets keeps the app's secrets (the Discord bot token, Discord
// webhook links, the waker's sleep secret, the app's key for the JetKVM)
// out of its plain files: in the macOS Keychain on a Mac, encrypted for
// the Windows user with DPAPI on Windows. Where neither can be used, they
// stay in the files, as before.
//
// The files keep their shape: a field whose secret is in the store is
// simply left empty (Vault.Hide), and filled again when the file is read
// (Vault.Reveal). A value still in a file always wins over the store's, so
// a file written by an older version of the app (or by this one when the
// store failed) is never overruled by a stale copy.
package secrets

import (
	"errors"
	"sync"
)

// ErrNotFound is what Store.Get returns when the store has no such secret.
var ErrNotFound = errors.New("no such secret")

// Store is somewhere outside the app's plain files that keeps secrets by
// name. Names are short and made of a-z, 0-9, '-' and '.'.
type Store interface {
	// Get returns the secret, or ErrNotFound.
	Get(name string) (string, error)
	// Set keeps the secret, replacing any earlier one.
	Set(name, value string) error
	// Delete forgets the secret; forgetting one that isn't there is fine.
	Delete(name string) error
	// Where names the store for the log: "the macOS Keychain".
	Where() string
}

// Vault moves secrets between the app's files and a Store, never losing
// one: a secret leaves a file only once the store has given it back
// unchanged, and one the store couldn't be read for is never deleted from
// it. Its methods are safe to call from several goroutines.
type Vault struct {
	store Store
	note  func(string) // the one line for the log when the store can't be used

	mu         sync.Mutex
	known      map[string]string // what the store holds, as last written or read
	absent     map[string]bool   // the store is known not to hold these
	unreadable map[string]bool   // the store failed to read these: never delete them
	noted      bool
	keepPlain  bool // Hide also leaves the secrets in the files
}

// NewVault keeps secrets in store; with a nil store they stay in the
// files. note is told, once, when a secret has to stay in a file.
func NewVault(store Store, note func(string)) *Vault {
	if note == nil {
		note = func(string) {}
	}
	return &Vault{store: store, note: note, known: map[string]string{}, absent: map[string]bool{}, unreadable: map[string]bool{}}
}

// KeepPlain sets whether Hide also leaves each secret in the file (while
// the store already gets it), so an older version of the app, which only
// reads the files, still finds it.
func (v *Vault) KeepPlain(keep bool) {
	if v == nil {
		return
	}
	v.mu.Lock()
	v.keepPlain = keep
	v.mu.Unlock()
}

// Stored reports whether the vault has a store at all.
func (v *Vault) Stored() bool { return v != nil && v.store != nil }

// Unreadable reports whether the store failed to read the secret, so it
// may be there but can't be had now (the Keychain is locked, say).
func (v *Vault) Unreadable(name string) bool {
	if !v.Stored() {
		return false
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.unreadable[name]
}

// Reveal is the secret a file read in, given what the file itself has:
// the file's value when it has one, otherwise the store's ("" when there
// is none, or the store can't be read).
func (v *Vault) Reveal(name, inFile string) string {
	if inFile != "" || !v.Stored() {
		return inFile
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if s, ok := v.known[name]; ok {
		return s
	}
	if v.absent[name] {
		return ""
	}
	s, err := v.store.Get(name)
	switch {
	case err == nil:
		v.known[name] = s
		return s
	case errors.Is(err, ErrNotFound):
		v.absent[name] = true
		return ""
	}
	v.unreadable[name] = true
	v.noteLocked("couldn't read a saved secret (" + name + ") from " + v.store.Where() + ": " + err.Error())
	return ""
}

// Hide is what a file should hold for the secret value about to be
// written: "" when the store now holds it (it was written and read back
// unchanged) and it isn't kept in the files as well (KeepPlain), else
// value itself, so it stays in the file as before. An empty value
// forgets the stored one, unless the store couldn't be read for it, which
// may only mean it is locked for now.
func (v *Vault) Hide(name, value string) string {
	if !v.Stored() {
		if value != "" && v != nil {
			v.mu.Lock()
			v.noteLocked("secrets are kept in the app's own files: this system has no secret store the app can use")
			v.mu.Unlock()
		}
		return value
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if inFile := v.hideLocked(name, value); inFile != "" || !v.keepPlain {
		return inFile
	}
	return value
}

func (v *Vault) hideLocked(name, value string) string {
	if value == "" {
		if v.absent[name] || v.unreadable[name] {
			return ""
		}
		if err := v.store.Delete(name); err != nil {
			v.noteLocked("couldn't remove a secret (" + name + ") from " + v.store.Where() + ": " + err.Error())
			return ""
		}
		delete(v.known, name)
		v.absent[name] = true
		return ""
	}
	if s, ok := v.known[name]; ok && s == value {
		return ""
	}
	err := v.store.Set(name, value)
	if err == nil {
		var back string
		if back, err = v.store.Get(name); err == nil && back != value {
			err = errors.New("it read back differently")
		}
	}
	if err != nil {
		delete(v.known, name)
		v.noteLocked("couldn't keep a secret (" + name + ") in " + v.store.Where() + ", so it stays in the app's file: " + err.Error())
		return value
	}
	v.known[name] = value
	delete(v.absent, name)
	delete(v.unreadable, name)
	return ""
}

func (v *Vault) noteLocked(line string) {
	if v.noted {
		return
	}
	v.noted = true
	v.note(line)
}

// Memory is a Store in memory, for tests. Fail, when set, is returned by
// every call; BadReadBack makes Get return something else than was Set.
type Memory struct {
	mu          sync.Mutex
	m           map[string]string
	Fail        error
	BadReadBack bool
	Sets        int // how many times Set was called
}

// NewMemory returns an empty Memory store.
func NewMemory() *Memory { return &Memory{m: map[string]string{}} }

func (s *Memory) Get(name string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Fail != nil {
		return "", s.Fail
	}
	v, ok := s.m[name]
	if !ok {
		return "", ErrNotFound
	}
	if s.BadReadBack {
		return v + "?", nil
	}
	return v, nil
}

func (s *Memory) Set(name, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Sets++
	if s.Fail != nil {
		return s.Fail
	}
	s.m[name] = value
	return nil
}

func (s *Memory) Delete(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Fail != nil {
		return s.Fail
	}
	delete(s.m, name)
	return nil
}

func (s *Memory) Where() string { return "the test store" }

// Has reports whether the store holds name (whatever Fail says).
func (s *Memory) Has(name string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.m[name]
	return v, ok
}
