package main

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	archiveChunkLimit = 256 << 10
	archiveSaveLimit  = 256 << 20
	archiveStageTTL   = 5 * time.Minute
)

// archiveStage accepts one transfer at a time. Native code claims only a
// completed transfer, by atomically moving its ready file out of this slot.
type archiveStage struct {
	mu         sync.Mutex
	dir        string
	id         string
	size       int64
	ready      bool
	stopExpiry func()
	generation uint64
	schedule   func(time.Duration, func()) func()
}

func newArchiveStage(root string) *archiveStage {
	stage := &archiveStage{
		dir: filepath.Join(root, "archive-transfer"),
		schedule: func(delay time.Duration, expire func()) func() {
			timer := time.AfterFunc(delay, expire)
			return func() { timer.Stop() }
		},
	}
	// The previous process cannot resume a native picker after termination.
	// Only remove files with the transfer service's private naming scheme.
	entries, _ := os.ReadDir(stage.dir)
	for _, entry := range entries {
		name := entry.Name()
		id, suffix, found := strings.Cut(name, ".")
		if !found || !validArchiveID(id) {
			continue
		}
		switch suffix {
		case "part", "ready", "drop", "saving":
			_ = os.RemoveAll(filepath.Join(stage.dir, name))
		}
	}
	return stage
}

func validArchiveID(id string) bool {
	if len(id) != 32 {
		return false
	}
	for _, c := range id {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// The caller holds mu. Stopping a timer cannot retract a queued callback.
func (s *archiveStage) invalidateExpiry() {
	s.generation++
	if s.stopExpiry != nil {
		s.stopExpiry()
		s.stopExpiry = nil
	}
}

func (s *archiveStage) refreshExpiry() {
	s.invalidateExpiry()
	generation := s.generation
	s.stopExpiry = s.schedule(archiveStageTTL, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.generation == generation {
			s.cleanup()
		}
	})
}

func (s *archiveStage) cleanup() {
	s.invalidateExpiry()
	if s.id != "" {
		_ = os.Remove(filepath.Join(s.dir, s.id+".part"))
		_ = os.Remove(filepath.Join(s.dir, s.id+".ready"))
	}
	s.id, s.size, s.ready = "", 0, false
}

func (s *archiveStage) serve(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		s.serveDrop(w, r)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id := r.URL.Query().Get("id")
	if !validArchiveID(id) {
		http.Error(w, "Invalid archive transfer ID", http.StatusBadRequest)
		return
	}
	if r.Method == http.MethodPost {
		if s.ready {
			if _, err := os.Stat(filepath.Join(s.dir, s.id+".ready")); os.IsNotExist(err) {
				s.cleanup()
			}
		}
		if s.id != "" {
			http.Error(w, "Archive transfer already active", http.StatusConflict)
			return
		}
		if err := os.MkdirAll(s.dir, 0700); err != nil {
			http.Error(w, "Cannot prepare archive transfer", 507)
			return
		}
		file, err := os.OpenFile(filepath.Join(s.dir, id+".part"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			http.Error(w, "Cannot prepare archive transfer", 507)
			return
		}
		s.id = id
		if err := file.Close(); err != nil {
			s.cleanup()
			http.Error(w, "Cannot prepare archive transfer", 507)
			return
		}
		s.refreshExpiry()
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if id != s.id || (s.ready && r.Method != http.MethodDelete) {
		http.NotFound(w, r)
		return
	}
	part := filepath.Join(s.dir, id+".part")
	switch r.Method {
	case http.MethodPut:
		body, err := io.ReadAll(io.LimitReader(r.Body, archiveChunkLimit+1))
		if err != nil || len(body) == 0 {
			s.cleanup()
			http.Error(w, "Invalid archive chunk", 400)
			return
		}
		if len(body) > archiveChunkLimit || s.size+int64(len(body)) > archiveSaveLimit {
			s.cleanup()
			http.Error(w, "Archive exceeds transfer limit", 413)
			return
		}
		if s.size == 0 && !bytes.HasPrefix(body, []byte("PK\x03\x04")) && !bytes.HasPrefix(body, []byte("PK\x05\x06")) {
			s.cleanup()
			http.Error(w, "Expected a ZIP archive", 415)
			return
		}
		f, err := os.OpenFile(part, os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			s.cleanup()
			http.Error(w, "Cannot store archive", 507)
			return
		}
		_, writeErr := f.Write(body)
		closeErr := f.Close()
		if writeErr != nil || closeErr != nil {
			s.cleanup()
			http.Error(w, "Cannot store archive", 507)
			return
		}
		s.size += int64(len(body))
		s.refreshExpiry()
	case http.MethodPatch:
		archive, err := zip.OpenReader(part)
		if err != nil {
			s.cleanup()
			http.Error(w, "Invalid ZIP archive", 415)
			return
		}
		_ = archive.Close()
		if err := os.Rename(part, filepath.Join(s.dir, id+".ready")); err != nil {
			s.cleanup()
			http.Error(w, "Cannot publish archive", 507)
			return
		}
		s.ready = true
		s.refreshExpiry()
	case http.MethodDelete:
		s.cleanup()
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// A native drop is private, origin authenticated, and consumable once.
func (s *archiveStage) serveDrop(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("drop")
	if !validArchiveID(id) {
		http.NotFound(w, r)
		return
	}
	path := filepath.Join(s.dir, id+".drop")
	s.mu.Lock()
	file, err := os.Open(path)
	if err == nil {
		err = os.Remove(path)
	}
	s.mu.Unlock()
	if file != nil {
		defer file.Close()
	}
	if err != nil {
		http.NotFound(w, r)
		return
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 20<<20 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	_, _ = io.Copy(w, file)
}
