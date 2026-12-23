package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const endpoint = "/api/response-reports"
const maxBody = 16384

var reasons = map[string]bool{"unsafe": true, "sexual": true, "hate": true, "privacy": true, "misleading": true, "other": true}
var repoPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

type relay struct {
	client      *http.Client
	repo, token string
	slots       chan struct{}
}

func (s *relay) api(ctx context.Context, method, suffix string, body []byte) (*http.Response, error) {
	req, e := http.NewRequestWithContext(ctx, method, "https://api.github.com/repos/"+s.repo+suffix, bytes.NewReader(body))
	if e != nil {
		return nil, e
	}
	req.Header.Set("Authorization", "Bearer "+s.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return s.client.Do(req)
}
func (s *relay) submit(ctx context.Context, reason, excerpt string) (string, error) {
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		return "", errors.New("busy")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	resp, e := s.api(ctx, "GET", "", nil)
	if e != nil {
		return "", e
	}
	var metadata struct {
		Private *bool `json:"private"`
	}
	e = json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(&metadata)
	resp.Body.Close()
	if e != nil || resp.StatusCode != 200 || metadata.Private == nil || !*metadata.Private {
		return "", errors.New("repository unavailable or not private")
	}
	var random [16]byte
	if _, e = rand.Read(random[:]); e != nil {
		return "", e
	}
	id := hex.EncodeToString(random[:])
	payload, e := json.Marshal(struct {
		Title string `json:"title"`
		Body  string `json:"body"`
	}{"Response report " + id, "Reason: " + reason + "\nExcerpt UTF-8 hex: " + hex.EncodeToString([]byte(excerpt))})
	if e != nil {
		return "", e
	}
	resp, e = s.api(ctx, "POST", "/issues", payload)
	if e != nil {
		return "", e
	}
	defer resp.Body.Close()
	if resp.StatusCode != 201 {
		return "", errors.New("issue creation failed")
	}
	return id, nil
}
func handler(s *relay) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Cache-Control", "no-store")
		if r.URL.Path != endpoint {
			http.NotFound(w, r)
			return
		}
		if r.Method == http.MethodOptions {
			w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			w.WriteHeader(204)
			return
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST, OPTIONS")
			http.Error(w, "method not allowed", 405)
			return
		}
		if !strings.EqualFold(strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]), "application/json") {
			http.Error(w, "unsupported content type", 415)
			return
		}
		b, e := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
		if e != nil {
			http.Error(w, "request too large", 413)
			return
		}
		if !utf8.Valid(b) {
			http.Error(w, "invalid request", 400)
			return
		}
		d := json.NewDecoder(bytes.NewReader(b))
		tok, e := d.Token()
		if e != nil || tok != json.Delim('{') {
			http.Error(w, "invalid request", 400)
			return
		}
		seen := map[string]bool{}
		reason, excerpt := "", ""
		valid := true
		for d.More() {
			t, e := d.Token()
			if e != nil {
				valid = false
				break
			}
			key, ok := t.(string)
			if !ok || seen[key] || (key != "reason" && key != "excerpt") {
				valid = false
				break
			}
			seen[key] = true
			var raw json.RawMessage
			if d.Decode(&raw) != nil || len(raw) == 0 || raw[0] != '"' {
				valid = false
				break
			}
			var value string
			if json.Unmarshal(raw, &value) != nil {
				valid = false
				break
			}
			if key == "reason" {
				reason = value
			} else {
				excerpt = value
			}
		}
		if valid {
			_, e = d.Token()
			if e != nil {
				valid = false
			}
			var extra any
			if d.Decode(&extra) != io.EOF {
				valid = false
			}
		}
		if !valid || !reasons[reason] || utf8.RuneCountInString(excerpt) > 2000 {
			http.Error(w, "invalid request", 400)
			return
		}
		id, e := s.submit(r.Context(), reason, excerpt)
		if e != nil {
			http.Error(w, "temporarily unavailable", 503)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(201)
		fmt.Fprintf(w, "{\"id\":\"%s\"}\n", id)
	})
}
func main() {
	repo := flag.String("repo", "", "fixed owner/private-repo")
	tokenFile := flag.String("token-file", "", "protected token file")
	listen := flag.String("listen", "127.0.0.1:8098", "loopback IP and port")
	flag.Parse()
	if flag.NArg() != 0 || !repoPattern.MatchString(*repo) || *tokenFile == "" {
		log.Fatal("valid -repo and -token-file required")
	}
	parts := strings.Split(*repo, "/")
	if parts[0] == "." || parts[0] == ".." || parts[1] == "." || parts[1] == ".." {
		log.Fatal("invalid repository")
	}
	host, _, e := net.SplitHostPort(*listen)
	if e != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
		log.Fatal("listen address must be a loopback IP and port")
	}
	info, e := os.Stat(*tokenFile)
	if e != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		log.Fatal("token file must be a private regular file")
	}
	b, e := os.ReadFile(*tokenFile)
	if e != nil {
		log.Fatal("cannot read token file")
	}
	token := strings.TrimSpace(string(b))
	if token == "" || len(token) > 4096 || strings.ContainsAny(token, "\r\n") {
		log.Fatal("invalid token file")
	}
	s := &relay{client: &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, repo: *repo, token: token, slots: make(chan struct{}, 8)}
	server := &http.Server{Addr: *listen, Handler: handler(s), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	log.Fatal(server.ListenAndServe())
}
