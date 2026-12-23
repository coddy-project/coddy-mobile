package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"time"
	"unicode/utf8"
)

const reportEndpoint = "https://coddy.dev/api/response-reports"

var reportID = regexp.MustCompile(`^[0-9a-f]{32}$`)

// Build a new request to a fixed endpoint. Never forward cookies, credentials,
// the local origin or server-selected session data along with a report.
func reportHandler(transport http.RoundTripper) http.HandlerFunc {
	client := &http.Client{Transport: transport, Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return func(w http.ResponseWriter, r *http.Request) {
		var report struct {
			Reason  string `json:"reason"`
			Excerpt string `json:"excerpt,omitempty"`
		}
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
		d.DisallowUnknownFields()
		if r.Header.Get("Content-Type") != "application/json" || d.Decode(&report) != nil || d.Decode(new(any)) != io.EOF || utf8.RuneCountInString(report.Excerpt) > 2000 {
			writeSettingsResult(w, 400, "Invalid report")
			return
		}
		switch report.Reason {
		case "unsafe", "sexual", "hate", "privacy", "misleading", "other":
		default:
			writeSettingsResult(w, 400, "Invalid reason")
			return
		}
		body, err := json.Marshal(report)
		if err != nil {
			writeSettingsResult(w, 400, "Invalid report")
			return
		}
		req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, reportEndpoint, bytes.NewReader(body))
		if err != nil {
			writeSettingsResult(w, 500, "Cannot create report")
			return
		}
		req.Header.Set("Content-Type", "application/json")
		res, err := client.Do(req)
		if err != nil {
			writeSettingsResult(w, 502, "Report delivery not confirmed")
			return
		}
		defer res.Body.Close()
		var receipt struct {
			ID string `json:"id"`
		}
		raw, err := io.ReadAll(io.LimitReader(res.Body, 1025))
		if err != nil || len(raw) > 1024 || res.StatusCode != 201 || json.Unmarshal(raw, &receipt) != nil || !reportID.MatchString(receipt.ID) {
			writeSettingsResult(w, 502, "Report delivery not confirmed")
			return
		}
		writeSettingsJSON(w, 201, receipt)
	}
}
