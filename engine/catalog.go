package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"

	"github.com/EvilFreelancer/coddy-agent/internal/config"
)

// The desktop listing endpoint accepts commands. Never forward the original
// body or let a posted endpoint inherit credentials for another service.
func (s *settings) catalog(next http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var p config.ProviderJSON
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
		d.DisallowUnknownFields()
		if s.demo || d.Decode(&p) != nil || d.Decode(&struct{}{}) != io.EOF || p.ACP != nil || p.APIKeyCommand != "" {
			writeSettingsResult(w, 400, "Unsupported provider")
			return
		}
		if p.APIKey == "" {
			p.APIKey = config.RedactedValue
		}
		old, _ := s.snapshot()
		doc := settingsDocument{Providers: []config.ProviderJSON{p}}
		if err := doc.validate(s.paths, old); err != nil {
			writeSettingsResult(w, 400, err.Error())
			return
		}
		p = doc.Providers[0]
		b, err := json.Marshal(config.ProviderJSON{Name: p.Name, Type: p.Type, APIBase: p.APIBase, APIKey: p.APIKey, Proxy: "none"})
		if err != nil {
			writeSettingsResult(w, 500, "Cannot prepare listing")
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(b))
		r.ContentLength = int64(len(b))
		next.ServeHTTP(w, r)
	}
}
