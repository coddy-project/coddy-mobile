// Package mobilevault protects the Android host's credential records. The
// Java host unwraps a data key once, before the stock server reads config.
package mobilevault

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/EvilFreelancer/coddy-agent/credentials"
)

var state struct {
	sync.Mutex
	aead    cipher.AEAD
	session map[string][]byte
}

// Init is called once per server start. Only an explicit nil requests memory.
func Init(key []byte) error {
	state.Lock()
	defer state.Unlock()
	state.session, state.aead = nil, nil
	if key == nil {
		state.session = make(map[string][]byte)
		return nil
	}
	if len(key) != 32 {
		return credentials.ErrUnavailable
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return credentials.ErrUnavailable
	}
	state.aead, err = cipher.NewGCMWithRandomNonce(block)
	return err
}

func Reset() {
	state.Lock()
	defer state.Unlock()
	state.aead, state.session = nil, nil
}

func Active() bool {
	state.Lock()
	defer state.Unlock()
	return state.aead != nil || state.session != nil
}

func Persistent() bool {
	state.Lock()
	defer state.Unlock()
	return state.aead != nil
}

// The full destination path authenticates the record's purpose and identity.
// A copied record is not a login for a different account or provider.
func Read(path string) ([]byte, error) {
	state.Lock()
	defer state.Unlock()
	if state.session != nil {
		v, ok := state.session[path]
		if !ok {
			return nil, fs.ErrNotExist
		}
		return bytes.Clone(v), nil
	}
	if state.aead == nil {
		return nil, credentials.ErrUnavailable
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	value, err := state.aead.Open(nil, nil, data, []byte(path))
	if err != nil {
		return nil, credentials.ErrUnavailable
	}
	return value, nil
}

func Write(path string, data []byte) error {
	state.Lock()
	defer state.Unlock()
	return writeLocked(path, data)
}

func writeLocked(path string, data []byte) error {
	if state.session != nil {
		state.session[path] = bytes.Clone(data)
		return nil
	}
	if state.aead == nil {
		return credentials.ErrUnavailable
	}
	encrypted := state.aead.Seal(nil, nil, data, []byte(path))
	f, err := os.CreateTemp(filepath.Dir(path), ".vault-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(encrypted); err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return err
	}
	return syncParent(path)
}

func Remove(path string) error {
	state.Lock()
	defer state.Unlock()
	if state.session != nil {
		if _, ok := state.session[path]; !ok {
			return fs.ErrNotExist
		}
		delete(state.session, path)
		return nil
	}
	if state.aead == nil {
		return credentials.ErrUnavailable
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	return syncParent(path)
}

func syncParent(path string) error {
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}

// Store implements credentials.Store for one private installation. No field
// from config can supply a filename or look up a different generation.
type Store string

func (s Store) path(k credentials.Key) string {
	data, _ := json.Marshal(k) // Key is a fixed tuple of strings.
	id := sha256.Sum256(data)
	return filepath.Join(string(s), hex.EncodeToString(id[:]))
}
func (s Store) Put(k credentials.Key, value string) error {
	state.Lock()
	defer state.Unlock()
	path := s.path(k)
	if state.aead == nil {
		return credentials.ErrUnavailable
	}
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		return credentials.ErrUnavailable
	}
	return writeLocked(path, []byte(value))
}
func (s Store) Get(k credentials.Key) (string, error) {
	data, err := Read(s.path(k))
	return string(data), err
}
func (s Store) Delete(k credentials.Key) error {
	err := Remove(s.path(k))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
