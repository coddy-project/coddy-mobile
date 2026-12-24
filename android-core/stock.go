package main

import "C"
import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/EvilFreelancer/coddy-agent/external/httpserver"
	"github.com/EvilFreelancer/coddy-agent/internal/serve"
)

// The JNI bridge keeps the same protocol as the native widget and ZIP importer.
type androidReply struct {
	URL      string `json:"url,omitempty"`
	Token    string `json:"token,omitempty"`
	Error    string `json:"error,omitempty"`
	Folder   string `json:"folder,omitempty"`
	Active   bool   `json:"active"`
	Event    string `json:"event"`
	Revision uint64 `json:"revision"`
}

type androidRuntime struct {
	androidReply
	root    string
	consent *providerConsent
	cancel  context.CancelFunc
	done    chan struct{}
	mu      sync.Mutex
	turns   int
	status  androidReply
}

var androidProcess struct {
	sync.Mutex
	current *androidRuntime
}

//export CoddyCall
func CoddyCall(root, request *C.char) *C.char {
	reply, err := androidCall(C.GoString(root), C.GoString(request))
	if err != nil {
		slog.Error("Android host", "error", err)
		reply = androidReply{Error: "Coddy could not complete the request"}
	}
	data, err := json.Marshal(reply)
	if err != nil {
		return C.CString(`{"error":"Invalid response"}`)
	}
	return C.CString(string(data))
}

func androidCall(root, request string) (androidReply, error) {
	var req struct {
		Op, Key string
		Demo    bool
	}
	if err := json.Unmarshal([]byte(request), &req); err != nil {
		return androidReply{}, err
	}
	androidProcess.Lock()
	defer androidProcess.Unlock()
	srv := androidProcess.current
	if srv != nil {
		if srv.root != root {
			return androidReply{}, errors.New("app directory changed")
		}
		select {
		case <-srv.done:
			androidProcess.current = nil
			srv = nil
		default:
		}
	}
	if srv != nil {
		switch req.Op {
		case "status":
			srv.mu.Lock()
			defer srv.mu.Unlock()
			return srv.status, nil
		case "import":
			folder, err := importProject(root)
			return androidReply{Folder: folder}, err
		case "start":
			return srv.androidReply, nil
		}
	}
	key, err := hex.DecodeString(req.Key)
	defer clear(key)
	if req.Op != "start" || req.Demo || err != nil || len(key) != 32 || !filepath.IsAbs(root) {
		return androidReply{}, errors.New("invalid startup request")
	}
	// Android does not set a writable home or temporary directory for JNI.
	for name, value := range map[string]string{"HOME": root, "TMPDIR": filepath.Join(root, "tmp"), "CODDY_HOME": filepath.Join(root, "coddy")} {
		if err := os.MkdirAll(value, 0700); err != nil {
			return androidReply{}, err
		}
		if err := os.Setenv(name, value); err != nil {
			return androidReply{}, err
		}
	}
	if len(os.Args) == 0 {
		os.Args = []string{"coddy"}
	}
	srv, err = launchAndroid(root, key)
	if err != nil {
		return androidReply{}, err
	}
	androidProcess.current = srv
	return srv.androidReply, nil
}

func launchAndroid(root string, key []byte) (*androidRuntime, error) {
	home, project := filepath.Join(root, "coddy"), filepath.Join(root, "project")
	for _, dir := range []string{home, project} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, err
		}
	}
	if err := migrateMobileSettings(home, project, key); err != nil {
		return nil, err
	}
	consent, err := loadConsent(home, false)
	if err != nil {
		return nil, err
	}
	var secret [32]byte
	rand.Read(secret[:])
	srv := &androidRuntime{root: root, consent: consent, done: make(chan struct{}), androidReply: androidReply{Token: hex.EncodeToString(secret[:])}}
	ctx, cancel := context.WithCancel(context.Background())
	srv.cancel = cancel
	serve.AndroidTurn = srv.turn
	httpserver.AndroidPrompt = srv.turn
	bound := make(chan string, 1)
	ctx = httpserver.WithAndroidHost(ctx, func(addr string, next http.Handler) http.Handler {
		select {
		case bound <- addr:
		default:
		}
		return srv.guard(addr, next)
	})
	ready := make(chan struct{}, 1)
	var failure error
	go func() {
		defer close(srv.done)
		failure = runServeContext(ctx, []string{"--home", home, "--cwd", project, "--host", "127.0.0.1", "--port", "0", "--http"}, func() {
			select {
			case ready <- struct{}{}:
			default:
			}
		})
		if failure != nil {
			slog.Error("Android serve stopped", "error", failure)
		}
	}()
	timer := time.NewTimer(45 * time.Second)
	defer timer.Stop()
	waiting, address := ready, bound
	for waiting != nil || address != nil {
		select {
		case addr := <-address:
			srv.URL = "http://" + addr + "/"
			address = nil
		case <-waiting:
			waiting = nil
		case <-srv.done:
			cancel()
			return nil, errors.Join(errors.New("serve failed during startup"), failure)
		case <-timer.C:
			cancel()
			<-srv.done
			return nil, errors.New("serve startup timed out")
		}
	}
	return srv, nil
}
func (s *androidRuntime) stop() { s.cancel(); <-s.done }

func (s *androidRuntime) turn(delta int, event string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.turns += delta
	s.status.Revision++
	s.status.Active = s.turns > 0
	if s.status.Active && delta < 0 {
		s.status.Event = "running"
	} else {
		s.status.Event = event
	}
}

func (s *androidRuntime) guard(addr string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("coddy_mobile")
		origin := r.Header.Get("Origin")
		if err != nil || subtle.ConstantTimeCompare([]byte(c.Value), []byte(s.Token)) != 1 || r.Host != addr || origin != "" && origin != "http://"+addr || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(w, "Forbidden", 403)
			return
		}
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		if r.URL.Path == "/coddy/mobile/consent" && (r.Method == "GET" || r.Method == "PUT") {
			s.consent.serve(w, r)
			return
		}
		if !s.consent.allowed() && (strings.HasPrefix(r.URL.Path, "/coddy/") || strings.HasPrefix(r.URL.Path, "/v1/")) {
			http.Error(w, "Provider consent required", 403)
			return
		}
		next.ServeHTTP(w, r)
	})
}
func writeSettingsResult(w http.ResponseWriter, status int, message string) {
	writeSettingsJSON(w, status, struct {
		OK    bool   `json:"ok"`
		Error string `json:"error,omitempty"`
	}{status == http.StatusOK, message})
}

func writeSettingsJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		slog.Warn("writing mobile settings response", "error", err)
	}
}
