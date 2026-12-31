//go:build http

package httpserver

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/EvilFreelancer/coddy-agent/internal/config"
	"github.com/EvilFreelancer/coddy-agent/internal/configapi"
	"github.com/EvilFreelancer/coddy-agent/internal/mobilevault"
)

type mobileRemoteRecord struct {
	Name  string `json:"name"`
	URL   string `json:"url"`
	Route string `json:"token_route"`
	Token string `json:"token"`
}
type mobileRemoteState struct {
	mu         sync.Mutex
	session    []mobileRemoteRecord
	active     mobileRemoteRecord
	configured bool
}

func mobileRemotePath() (string, error) {
	home := os.Getenv("CODDY_HOME")
	if home == "" {
		return "", errors.New("CODDY_HOME is unset")
	}
	return filepath.Join(home, "mobile-remotes.enc"), nil
}
func readMobileRemotes() ([]mobileRemoteRecord, error) {
	p, err := mobileRemotePath()
	if err != nil {
		return nil, err
	}
	data, err := mobilevault.Read(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var records []mobileRemoteRecord
	if err = json.Unmarshal(data, &records); err != nil {
		return nil, fmt.Errorf("invalid remote registry: %w", err)
	}
	return records, nil
}
func writeMobileRemotes(records []mobileRemoteRecord) error {
	p, err := mobileRemotePath()
	if err != nil {
		return err
	}
	if len(records) == 0 {
		return mobilevault.Remove(p)
	}
	data, err := json.Marshal(records)
	if err != nil {
		return err
	}
	return mobilevault.Write(p, data)
}

var mobileRemoteSave = writeMobileRemotes

func mobileRemoteRegistryWritable() error {
	if mobilevault.Persistent() {
		return nil
	}
	p, err := mobileRemotePath()
	if err != nil {
		return err
	}
	if _, err := os.Stat(p); err == nil {
		return errors.New("encrypted remote registry unavailable in session mode")
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func validMobileOrigin(origin string) bool {
	u, err := (config.HTTPRemote{URL: origin}).ManagedURL()
	return err == nil && u.String() == origin && u.Path == "" && u.RawPath == "" && !strings.ContainsAny(origin, "\r\n\t ")
}
func (s *Server) configuredMobileRemote(origin, route string) (mobileRemoteRecord, bool) {
	cfg := s.activeCfg()
	if cfg == nil {
		return mobileRemoteRecord{}, false
	}
	for _, r := range cfg.HTTPServer.Remotes {
		if (r.URL != origin && r.URL != origin+"/") || r.TokenRoute() == "" || r.TokenRoute() != route {
			continue
		}
		if _, err := r.ManagedURL(); err != nil {
			return mobileRemoteRecord{}, false
		}
		token, err := r.EffectiveToken()
		if err != nil || strings.TrimSpace(token) == "" {
			return mobileRemoteRecord{}, false
		}
		return mobileRemoteRecord{Name: r.Name, URL: origin, Route: route, Token: token}, true
	}
	return mobileRemoteRecord{}, false
}
func (s *Server) activeMobileRemote(route string) (mobileRemoteRecord, bool) {
	st := &s.mobileRemotes
	st.mu.Lock()
	defer st.mu.Unlock()
	if route == "" || st.active.Route != route {
		return mobileRemoteRecord{}, false
	}
	if st.configured {
		return s.configuredMobileRemote(st.active.URL, route)
	}
	return st.active, true
}

// MobileRemote is called only by the authenticated native host, never by HTTP.
func (s *Server) MobileRemote(op, origin, name, token, route string, remember bool) (string, error) {
	st := &s.mobileRemotes
	st.mu.Lock()
	defer st.mu.Unlock()
	if op != "list" && op != "disconnect" && !validMobileOrigin(origin) {
		return "", errors.New("invalid remote origin")
	}
	switch op {
	case "disconnect":
		st.active = mobileRemoteRecord{}
		st.configured = false
		return "", nil
	case "attention":
		if st.active.URL != origin || st.active.Route == "" || st.active.Route != route {
			return "", errors.New("remote not approved")
		}
		if st.configured {
			r, ok := s.configuredMobileRemote(origin, route)
			if !ok {
				return "", errors.New("remote no longer configured")
			}
			return r.Token, nil
		}
		return st.active.Token, nil
	case "list":
		if err := configapi.RetryMobileCleanup(s.activeCfg); err != nil {
			return "", err
		}
		records, err := readMobileRemotes()
		if err != nil {
			return "", err
		}
		records = append(records, st.session...)
		type item struct {
			Name            string `json:"name"`
			URL             string `json:"url"`
			Route           string `json:"token_route"`
			TokenConfigured bool   `json:"token_configured"`
		}
		result := make([]item, 0, len(records))
		for _, r := range records {
			result = append(result, item{r.Name, r.URL, r.Route, true})
		}
		data, err := json.Marshal(result)
		return string(data), err
	case "connect":
		if route != "" {
			if r, ok := s.configuredMobileRemote(origin, route); ok {
				r.Token = ""
				st.active = r
				st.configured = true
				return route, nil
			}
			records, err := readMobileRemotes()
			if err != nil {
				return "", err
			}
			records = append(records, st.session...)
			for _, r := range records {
				if r.URL == origin && r.Route == route {
					st.active = r
					st.configured = false
					return route, nil
				}
			}
			return "", errors.New("remote route does not match origin")
		}
		if strings.ContainsAny(token, "\r\n") {
			return "", errors.New("invalid remote token")
		}
		// Without the persistent key we cannot remove superseded entries from
		// an existing encrypted registry. Refuse rather than resurrect them.
		if err := mobileRemoteRegistryWritable(); err != nil {
			return "", err
		}
		var id [32]byte
		if _, err := rand.Read(id[:]); err != nil {
			return "", err
		}
		r := mobileRemoteRecord{Name: name, URL: origin, Route: "/coddy/remotes/" + hex.EncodeToString(id[:]), Token: token}
		records, err := readMobileRemotes()
		if err != nil {
			return "", err
		}
		kept := make([]mobileRemoteRecord, 0, len(records)+1)
		for _, old := range records {
			if old.URL != origin {
				kept = append(kept, old)
			}
		}
		changed := len(kept) != len(records)
		if remember {
			kept = append(kept, r)
			changed = true
		}
		if changed {
			if err := mobileRemoteSave(kept); err != nil {
				return "", err
			}
		}
		keptSession := make([]mobileRemoteRecord, 0, len(st.session)+1)
		for _, old := range st.session {
			if old.URL != origin {
				keptSession = append(keptSession, old)
			}
		}
		if !remember {
			keptSession = append(keptSession, r)
		}
		st.session = keptSession
		st.active = r
		st.configured = false
		return r.Route, nil
	case "forget":
		// Revoke first, including when a later persistent update fails.
		if st.active.URL == origin {
			st.active = mobileRemoteRecord{}
			st.configured = false
		}
		if err := mobileRemoteRegistryWritable(); err != nil {
			return "", err
		}
		records, err := readMobileRemotes()
		if err != nil {
			return "", err
		}
		kept := records[:0]
		for _, r := range records {
			if r.URL != origin {
				kept = append(kept, r)
			}
		}
		if len(kept) != len(records) {
			if err := writeMobileRemotes(kept); err != nil {
				return "", err
			}
		}
		keptSession := st.session[:0]
		for _, r := range st.session {
			if r.URL != origin {
				keptSession = append(keptSession, r)
			}
		}
		st.session = keptSession
		if s.configForgetRemote == nil {
			return "", errors.New("config update unavailable")
		}
		if err := s.configForgetRemote(origin); err != nil {
			return "", err
		}
		return "", nil
	default:
		return "", errors.New("unknown remote operation")
	}
}

func mobileRemoteTarget(r mobileRemoteRecord) (*url.URL, error) {
	return (config.HTTPRemote{URL: r.URL}).ManagedURL()
}
