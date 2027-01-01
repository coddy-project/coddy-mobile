//go:build mobileandroidpolicytest

package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/EvilFreelancer/coddy-agent/internal/version"
	"github.com/EvilFreelancer/coddy-agent/sdk/providertransport"
)

func TestMobileStockProviderTransport(t *testing.T) {
	// Use a fresh process for the provider client's transport cache and trust roots.
	const child = "CODDY_MOBILE_PROVIDER_FIXTURE_CHILD"
	if os.Getenv(child) != "1" {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestMobileStockProviderTransport$", "-test.v")
		cmd.Env = append(os.Environ(), child+"=1")
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("stock host fixture: %v\n%s", err, output)
		}
		// The non-streaming endpoint deliberately hides internal failures.
		// Check the reason in the host, not just the generic 500 response.
		if !strings.Contains(string(output), "no LLM configured: "+providertransport.ErrDestination.Error()) {
			t.Fatal("stock chat did not report an unsafe provider destination")
		}
		return
	}
	// The default dev version skips the standalone updater's startup request.
	version.Version = "1.5.73"
	// Skip Linux package ownership probes that can outlive this short host test.
	t.Setenv("container", "mobile-test")
	root := t.TempDir()
	for _, key := range []string{"HOME", "TMPDIR", "CODDY_HOME"} {
		t.Setenv(key, root)
	}
	const key = "synthetic-mobile-provider-marker"
	const catalog = `{"object":"list","data":[{"id":"fixture-model","object":"model"}]}`
	var plaintext, authorized, direct, transfers, redirects, signins, tunnels atomic.Int32
	secure, roots := mobileProviderTLSFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/models":
			fmt.Fprint(w, catalog)
		case "/redirect/models":
			redirects.Add(1)
			http.Redirect(w, r, "http://off-device.invalid/v1/models", http.StatusTemporaryRedirect)
		case "/v1/chat/completions":
			body, err := io.ReadAll(r.Body)
			if err != nil || !strings.Contains(string(body), "synthetic-mobile-prompt") || r.Header.Get("Authorization") != "Bearer "+key {
				t.Error("verified fixture did not receive the synthetic prompt and authorization")
			}
			if transfers.Add(1) == 1 {
				http.Error(w, "fixture retry", http.StatusServiceUnavailable)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: {\"id\":\"fixture\",\"object\":\"chat.completion.chunk\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"fixture response\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
		case "/api/accounts/deviceauth/usercode":
			signins.Add(1)
			fmt.Fprint(w, `{"device_auth_id":"fake","user_code":"FIXTURE","interval":60}`)
		case "/api/accounts/deviceauth/token":
			w.WriteHeader(http.StatusForbidden)
		case "/v1/limits":
			http.NotFound(w, r)
		default:
			t.Errorf("unexpected verified fixture route %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	secureAddress := secure.Listener.Addr().String()
	sink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodConnect && r.Host == "provider.invalid:443" {
			upstream, err := net.Dial("tcp", secureAddress)
			if err != nil {
				t.Error("cannot connect fixture proxy to TLS server")
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			defer upstream.Close()
			client, tunnel, err := http.NewResponseController(w).Hijack()
			if err != nil {
				t.Error("cannot open fixture TLS tunnel")
				return
			}
			defer client.Close()
			if _, err := tunnel.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil || tunnel.Flush() != nil {
				t.Error("cannot start fixture TLS tunnel")
				return
			}
			tunnels.Add(1)
			done := make(chan struct{})
			go func() { _, _ = io.Copy(upstream, tunnel); upstream.Close(); close(done) }()
			_, _ = io.Copy(client, upstream)
			client.Close()
			<-done
			return
		}
		if r.Host == r.Context().Value(http.LocalAddrContextKey).(net.Addr).String() && !r.URL.IsAbs() {
			direct.Add(1)
		} else {
			plaintext.Add(1)
			if r.Header.Get("Authorization") == "Bearer "+key {
				authorized.Add(1)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, catalog)
	}))
	defer sink.Close()
	untrusted := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("request reached an untrusted HTTPS fixture")
		http.NotFound(w, r)
	}))
	defer untrusted.Close()
	original := http.DefaultTransport
	fixture := original.(*http.Transport).Clone()
	fixture.Proxy = nil // Keep ambient proxies out of the outbound dial check.
	fixture.TLSClientConfig = &tls.Config{RootCAs: roots}
	fixture.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		var local string
		switch addr {
		case "off-device.invalid:80", sink.Listener.Addr().String():
			local = sink.Listener.Addr().String()
		case "provider.invalid:443", "auth.openai.com:443":
			local = secure.Listener.Addr().String()
		case "untrusted.invalid:443":
			local = untrusted.Listener.Addr().String()
		case "api.github.com:443":
			t.Error("embedded release attempted a GitHub API connection without a report")
			return nil, fmt.Errorf("blocked GitHub API dial")
		default:
			return nil, fmt.Errorf("unexpected provider dial to %s", addr)
		}
		return (&net.Dialer{}).DialContext(ctx, network, local)
	}
	http.DefaultTransport = fixture
	defer func() {
		fixture.CloseIdleConnections()
		http.DefaultTransport = original
	}()

	home := filepath.Join(root, "coddy")
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	config := fmt.Sprintf(`providers:
  - name: unsafe
    type: openai
    api_base: http://off-device.invalid/v1
    api_key: %s
    proxy: none
  - name: secure
    type: openai
    api_base: https://provider.invalid/v1
    api_key: %s
    proxy: none
  - name: redirect
    type: openai
    api_base: https://provider.invalid/redirect
    api_key: %s
    proxy: none
  - name: badcert
    type: openai
    api_base: https://untrusted.invalid/v1
    api_key: %s
    proxy: none
  - name: direct
    type: openai
    api_base: %q
    api_key: %s
    proxy: none
  - name: proxied
    type: openai
    api_base: %q
    api_key: %s
    proxy: %q
  - name: secure-proxy
    type: openai
    api_base: https://provider.invalid/v1
    api_key: %s
    proxy: %q
models:
  - model: secure/fixture-model
    stream: true
    max_tokens: 128
  - model: unsafe/fixture-model
    stream: true
    max_tokens: 128
agent:
  model: secure/fixture-model
  prompt_suggestions: false
  llm_retry_max: 1
  llm_retry_base_ms: 10
`, key, key, key, key, sink.URL+"/v1", key, sink.URL+"/v1", key, sink.URL, key, sink.URL)
	if err := os.WriteFile(filepath.Join(home, "config.yaml"), []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := mobileCall(root, `{"op":"start","storage":"session"}`); err != nil {
		t.Fatalf("old settings must not prevent startup: %v", err)
	}
	srv := mobileProcess.current
	defer srv.stop()
	client := &http.Client{Timeout: 10 * time.Second, Transport: original}
	call := func(method, path, body string) (int, string) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, srv.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: "coddy_mobile", Value: srv.Token})
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		return res.StatusCode, string(data)
	}
	if status, _ := call("PUT", "coddy/mobile/consent", `{"accepted":true,"version":4}`); status != 200 {
		t.Fatalf("accept fixture consent: HTTP %d", status)
	}
	for _, test := range []struct {
		provider string
		wantErr  string
	}{
		{"unsafe", providertransport.ErrDestination.Error()},
		{"secure", ""}, {"direct", ""}, {"secure-proxy", ""},
		{"redirect", providertransport.ErrRedirect.Error()},
		{"badcert", "x509:"},
		{"proxied", providertransport.ErrLocalProxy.Error()},
	} {
		status, body := call("GET", "coddy/providers/"+test.provider+"/models", "")
		var result struct {
			OK    *bool
			Error string
		}
		if status != 200 || json.Unmarshal([]byte(body), &result) != nil || result.OK == nil || strings.Contains(body, key) {
			t.Fatalf("stock catalog %s: invalid response or exposed marker, HTTP %d", test.provider, status)
		}
		if test.wantErr == "" {
			if !*result.OK || !strings.Contains(body, "fixture-model") {
				t.Errorf("stock catalog %s: expected the fixture model", test.provider)
			}
		} else if *result.OK || !strings.Contains(result.Error, test.wantErr) {
			t.Errorf("stock catalog %s: expected %s", test.provider, test.wantErr)
		}
	}
	if redirects.Load() != 1 || direct.Load() != 1 {
		t.Errorf("want one verified redirect source request and one direct loopback request, got %d and %d", redirects.Load(), direct.Load())
	}
	if tunnels.Load() != 1 {
		t.Errorf("want one loopback CONNECT tunnel carrying verified provider HTTPS, got %d", tunnels.Load())
	}
	status, body := call("POST", "v1/responses", `{"model":"agent","metadata":{"model":"unsafe/fixture-model"},"input":"synthetic-blocked-prompt"}`)
	if status != 500 || !strings.Contains(body, "Internal server error") || transfers.Load() != 0 || strings.Contains(body, key) {
		t.Errorf("unsafe stock chat was not blocked: HTTP %d, verified transfers %d", status, transfers.Load())
	}
	const auth = "coddy/providers/codex/codex-auth/device"
	status, body = call("POST", auth, `{"proxy":"http://off-device.invalid"}`)
	if status != 400 || !strings.Contains(body, providertransport.ErrProxy.Error()) || signins.Load() != 0 || strings.Contains(body, key) {
		t.Errorf("stock sign-in with unsafe proxy: HTTP %d, sign-in requests %d", status, signins.Load())
	}
	status, body = call("POST", auth, `{"proxy":"none"}`)
	if status != 200 || !strings.Contains(body, `"user_code":"FIXTURE"`) || signins.Load() != 1 || strings.Contains(body, key) {
		t.Errorf("stock sign-in must return a device code over verified HTTPS: HTTP %d, sign-in requests %d", status, signins.Load())
	}
	if plaintext.Load() != 0 {
		t.Errorf("stock agent sent %d forbidden plaintext requests (%d with synthetic authorization)", plaintext.Load(), authorized.Load())
	}
	status, body = call("GET", "coddy/config", "")
	var document map[string]json.RawMessage
	if status != 200 || strings.Contains(body, key) || json.Unmarshal([]byte(body), &document) != nil {
		t.Fatalf("legacy config must be readable without revealing its credential: HTTP %d", status)
	}
	if status, reply := call("PUT", "coddy/config", body); status != 400 || !strings.Contains(reply, "HTTPS") || strings.Contains(reply, key) {
		t.Errorf("unchanged unsafe config must be rejected without exposing the marker: HTTP %d", status)
	}
	var providers []map[string]json.RawMessage
	if err := json.Unmarshal(document["providers"], &providers); err != nil {
		t.Fatal(err)
	}
	for _, provider := range providers {
		switch string(provider["name"]) {
		case `"unsafe"`:
			provider["api_base"] = json.RawMessage(`"https://provider.invalid/v1"`)
		case `"proxied"`:
			provider["proxy"] = json.RawMessage(`"none"`)
		case `"secure"`:
			// The Keystore upgrade discards old plaintext keys; re-enter a fixture key.
			provider["api_key"] = json.RawMessage(`"` + key + `"`)
		}
	}
	updatedProviders, err := json.Marshal(providers)
	if err != nil {
		t.Fatal(err)
	}
	document["providers"] = updatedProviders
	fixed, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	if status, reply := call("PUT", "coddy/config", string(fixed)); status != 200 || strings.Contains(reply, key) {
		t.Fatalf("corrected legacy configuration must save without exposing the marker: HTTP %d", status)
	}
	status, body = call("POST", "v1/responses", `{"model":"agent","input":"synthetic-mobile-prompt","stream":true}`)
	if status != 200 || !strings.Contains(body, "fixture response") || transfers.Load() != 2 || strings.Contains(body, key) {
		t.Errorf("stock chat must retry verified HTTPS and deliver its response: HTTP %d, transfers %d", status, transfers.Load())
	}
	if plaintext.Load() != 0 {
		t.Errorf("stock agent sent %d forbidden plaintext requests (%d with synthetic authorization)", plaintext.Load(), authorized.Load())
	}
}

func mobileProviderTLSFixture(t *testing.T, handler http.Handler) (*httptest.Server, *x509.CertPool) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		DNSNames:     []string{"provider.invalid", "auth.openai.com"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, public, private)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(parsed)
	server := httptest.NewUnstartedServer(handler)
	server.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: private}}}
	server.StartTLS()
	t.Cleanup(server.Close)
	return server, roots
}
