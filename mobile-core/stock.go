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

	"github.com/EvilFreelancer/coddy-agent/credentials"
	"github.com/EvilFreelancer/coddy-agent/external/httpserver"
)

// The native bridge keeps the same protocol as the native widget and ZIP importer.
type mobileReply struct {
	StorageError bool   `json:"storageError,omitempty"`
	Result       string `json:"result,omitempty"`
	URL          string `json:"url,omitempty"`
	Token        string `json:"token,omitempty"`
	Error        string `json:"error,omitempty"`
	Folder       string `json:"folder,omitempty"`
	Active       bool   `json:"active"`
	Event        string `json:"event"`
	Revision     uint64 `json:"revision"`
	FD           int    `json:"fd,omitempty"`
	Run          uint64 `json:"run,omitempty"`
	Steps        int64  `json:"steps,omitempty"`
}

type mobileRuntime struct {
	mobileReply
	root           string
	consent        *providerConsent
	archives       *archiveStage
	cancel         context.CancelFunc
	done           chan struct{}
	status         httpserver.MobileStatus
	host           *credentials.Host
	remote         httpserver.MobileRemote
	storage, owner string
}

var mobileProcess struct {
	sync.Mutex
	current *mobileRuntime
}

//export CoddyCall
func CoddyCall(root, request *C.char) *C.char {
	reply, err := mobileCall(C.GoString(root), C.GoString(request))
	if err != nil {
		reply = mobileReply{Error: "Coddy could not complete the request", StorageError: errors.Is(err, credentials.ErrUnavailable)}
	}
	data, err := json.Marshal(reply)
	if err != nil {
		return C.CString(`{"error":"Invalid response"}`)
	}
	return C.CString(string(data))
}

func mobileCall(root, request string) (mobileReply, error) {
	var req struct {
		Op                                 string
		Demo                               bool
		Storage, Key, Owner                string
		Reset, Remember                    bool
		Action, Origin, Name, Token, Route string
	}
	if err := json.Unmarshal([]byte(request), &req); err != nil {
		return mobileReply{}, err
	}
	mobileProcess.Lock()
	defer mobileProcess.Unlock()
	srv := mobileProcess.current
	if srv != nil {
		if srv.root != root {
			return mobileReply{}, errors.New("app directory changed")
		}
		select {
		case <-srv.done:
			mobileProcess.current = nil
			srv = nil
		default:
		}
	}
	if srv != nil {
		switch req.Op {
		case "detach":
			if req.Owner != "" && req.Owner == srv.owner {
				srv.owner = ""
				_, err := srv.remote("disconnect", "", "", "", "", false)
				return mobileReply{}, err
			}
			return mobileReply{}, nil
		case "remote":
			if req.Action != "attention" && (req.Owner == "" || req.Owner != srv.owner) {
				return mobileReply{}, credentials.ErrUnavailable
			}
			if srv.host == nil || srv.remote == nil {
				return mobileReply{}, credentials.ErrUnavailable
			}
			value, err := srv.remote(req.Action, req.Origin, req.Name, req.Token, req.Route, req.Remember)
			if err != nil {
				return mobileReply{}, credentials.ErrUnavailable
			}
			return mobileReply{Result: value}, nil
		case "watchStatus":
			fd, err := srv.status.WatchMobileStatus()
			return mobileReply{FD: fd}, err
		case "status":
			if !srv.consent.allowed() {
				return mobileReply{Event: "idle"}, nil
			}
			snapshot, run, steps := srv.status.MobileSnapshot()
			return mobileReply{Active: snapshot.Active, Event: snapshot.Event, Revision: snapshot.Revision, Run: run, Steps: steps}, nil
		case "import":
			folder, err := importProject(root)
			return mobileReply{Folder: folder}, err
		case "start":
			if req.Storage != srv.storage || req.Reset {
				return mobileReply{}, errors.New("storage mode already selected")
			}
			if srv.host != nil && srv.owner != req.Owner {
				if _, err := srv.remote("disconnect", "", "", "", "", false); err != nil {
					return mobileReply{}, err
				}
				srv.owner = req.Owner
			}
			return srv.mobileReply, nil
		}
	}
	if req.Op != "start" || req.Demo || !filepath.IsAbs(root) {
		return mobileReply{}, errors.New("invalid startup request")
	}
	// Confine the embedded server's home and temporary files to the app directory.
	for name, value := range map[string]string{"HOME": root, "TMPDIR": filepath.Join(root, "tmp"), "CODDY_HOME": filepath.Join(root, "coddy")} {
		if err := os.MkdirAll(value, 0700); err != nil {
			return mobileReply{}, err
		}
		if err := os.Setenv(name, value); err != nil {
			return mobileReply{}, err
		}
	}
	if len(os.Args) == 0 {
		os.Args = []string{"coddy"}
	}
	host, err := openMobileVault(filepath.Join(root, "coddy"), req.Storage, req.Key, req.Reset)
	if err != nil {
		return mobileReply{}, credentials.ErrUnavailable
	}
	srv, err = launchMobileHost(root, host)
	if err != nil {
		return mobileReply{}, err
	}
	srv.storage, srv.owner = req.Storage, req.Owner
	mobileProcess.current = srv
	return srv.mobileReply, nil
}

func launchMobile(root string) (*mobileRuntime, error) { return launchMobileHost(root, nil) }

func launchMobileHost(root string, host *credentials.Host) (*mobileRuntime, error) {
	home, project := filepath.Join(root, "coddy"), filepath.Join(root, "project")
	for _, dir := range []string{home, project} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, err
		}
	}
	consent, err := loadConsent(home, false)
	if err != nil {
		return nil, err
	}
	var secret [32]byte
	rand.Read(secret[:])
	srv := &mobileRuntime{root: root, host: host, consent: consent, archives: newArchiveStage(root), done: make(chan struct{}), mobileReply: mobileReply{Token: hex.EncodeToString(secret[:])}}
	ctx, cancel := context.WithCancel(context.Background())
	srv.cancel = cancel
	if host != nil {
		ctx = credentials.WithHost(ctx, host)
	}
	bound := make(chan string, 1)
	ctx = httpserver.WithMobileHost(ctx, func(addr string, next http.Handler, status httpserver.MobileStatus, remote httpserver.MobileRemote) http.Handler {
		srv.remote = remote
		srv.status = status
		srv.consent.onChange = status.MobileConsentChanged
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
			slog.Error("Mobile serve stopped", "error", failure)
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
func (s *mobileRuntime) stop() { s.cancel(); <-s.done }

func (s *mobileRuntime) guard(addr string, next http.Handler) http.Handler {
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
		if r.URL.Path == "/coddy/mobile/archive" && s.archives != nil {
			s.archives.serve(w, r)
			return
		}
		if !s.consent.allowed() && (strings.HasPrefix(r.URL.Path, "/coddy/") || strings.HasPrefix(r.URL.Path, "/v1/")) {
			http.Error(w, "Provider consent required", 403)
			return
		}
		if s.host != nil && (r.URL.Path == "/coddy/info" || strings.HasPrefix(r.URL.Path, "/coddy/remotes/") || mobileProjectCopyPath(r.URL.Path)) {
			r = httpserver.AuthenticatedHostRequest(r, s.host)
		}
		next.ServeHTTP(w, r)
	})
}

func mobileProjectCopyPath(path string) bool {
	const prefix = "/coddy/projects/"
	if !strings.HasPrefix(path, prefix) {
		return false
	}
	id, suffix, found := strings.Cut(strings.TrimPrefix(path, prefix), "/")
	return found && id != "" && suffix == "copy"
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
