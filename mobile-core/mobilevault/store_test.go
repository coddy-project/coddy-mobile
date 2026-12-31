package mobilevault

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/EvilFreelancer/coddy-agent/credentials"
)

func TestMobileVaultScopeAndFailure(t *testing.T) {
	s := Store(t.TempDir())
	k := credentials.Key{Owner: "one", Target: "work", Purpose: "provider", Ref: "generation"}
	key := bytes.Repeat([]byte{7}, 32)
	t.Cleanup(Reset)
	if err := Init(key); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(k, "fixture"); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(k, "collision"); err == nil {
		t.Fatal("overwrote a generation")
	}
	data, err := os.ReadFile(s.path(k))
	if err != nil || bytes.Contains(data, []byte("fixture")) {
		t.Fatal("unsafe record", err)
	}
	for i := range 4 {
		wrong := k
		fields := []*string{&wrong.Owner, &wrong.Target, &wrong.Purpose, &wrong.Ref}
		*fields[i] += "-other"
		if err := os.WriteFile(s.path(wrong), data, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Get(wrong); !errors.Is(err, credentials.ErrUnavailable) {
			t.Fatal("record transplant accepted")
		}
		if err := s.Delete(wrong); err != nil {
			t.Fatal(err)
		}
	}
	if err := Write(filepath.Join(s.path(k), "unwritable"), []byte("fixture")); err == nil {
		t.Fatal("missing write failure")
	}
	Reset()
	if _, err := s.Get(k); !errors.Is(err, credentials.ErrUnavailable) {
		t.Fatal("uninitialized store accepted a read")
	}
	if err := Init(key); err != nil {
		t.Fatal(err)
	}
	if v, err := s.Get(k); err != nil || v != "fixture" {
		t.Fatal("lost the working generation", err)
	}
	for range 2 {
		if err := s.Delete(k); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Get(k); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("deleted credential available")
	}
}
