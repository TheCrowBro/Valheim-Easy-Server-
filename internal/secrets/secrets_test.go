package secrets

import (
	"errors"
	"testing"
)

func TestVault(t *testing.T) {
	s := NewMemory()
	var notes []string
	v := NewVault(s, func(l string) { notes = append(notes, l) })

	// A file's own value wins; an empty one is filled from the store.
	if got := v.Reveal("a", "from-file"); got != "from-file" {
		t.Fatalf("Reveal = %q", got)
	}
	if got := v.Reveal("a", ""); got != "" {
		t.Fatalf("Reveal of nothing = %q", got)
	}
	if got := v.Hide("a", "x"); got != "" {
		t.Fatalf("Hide = %q, want it left out of the file", got)
	}
	if got, _ := s.Has("a"); got != "x" {
		t.Fatalf("store = %q", got)
	}
	if got := NewVault(s, nil).Reveal("a", ""); got != "x" {
		t.Fatalf("Reveal from the store = %q", got)
	}
	// Hiding the same value again doesn't touch the store.
	n := s.Sets
	v.Hide("a", "x")
	if s.Sets != n {
		t.Fatal("the same value was written again")
	}
	// Clearing it forgets it.
	if v.Hide("a", "") != "" {
		t.Fatal("cleared value kept")
	}
	if _, ok := s.Has("a"); ok {
		t.Fatal("cleared value still stored")
	}
	if len(notes) != 0 {
		t.Fatalf("notes: %q", notes)
	}

	// A bad read-back keeps the value in the file, with one note.
	s.BadReadBack = true
	if got := v.Hide("b", "y"); got != "y" {
		t.Fatalf("Hide after a bad read-back = %q", got)
	}
	v.Hide("c", "z")
	if len(notes) != 1 {
		t.Fatalf("notes: %q", notes)
	}
}

func TestVaultUnreadableNeverDeleted(t *testing.T) {
	s := NewMemory()
	s.Set("k", "kept")
	s.Fail = errors.New("locked")
	v := NewVault(s, nil)
	if got := v.Reveal("k", ""); got != "" || !v.Unreadable("k") {
		t.Fatalf("Reveal = %q, unreadable %v", got, v.Unreadable("k"))
	}
	s.Fail = nil
	v.Hide("k", "")
	if got, ok := s.Has("k"); !ok || got != "kept" {
		t.Fatal("a secret the store couldn't read was deleted")
	}
}

func TestNoStore(t *testing.T) {
	var notes []string
	v := NewVault(nil, func(l string) { notes = append(notes, l) })
	if v.Hide("a", "x") != "x" || v.Reveal("a", "x") != "x" || v.Hide("b", "y") != "y" {
		t.Fatal("without a store, secrets must stay in the files")
	}
	if len(notes) != 1 {
		t.Fatalf("notes: %q", notes)
	}
}

func TestVaultKeepPlain(t *testing.T) {
	s := NewMemory()
	v := NewVault(s, nil)
	v.KeepPlain(true)
	if got := v.Hide("a", "x"); got != "x" {
		t.Fatalf("Hide while keeping plain = %q", got)
	}
	if got, _ := s.Has("a"); got != "x" {
		t.Fatalf("store = %q", got)
	}
	if got := v.Hide("a", "x"); got != "x" {
		t.Fatalf("Hide again while keeping plain = %q", got)
	}
	v.KeepPlain(false)
	if got := v.Hide("a", "x"); got != "" {
		t.Fatalf("Hide after = %q", got)
	}
}
