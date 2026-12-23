package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/EvilFreelancer/coddy-agent/internal/llm"
)

func TestWithdrawalStopsExistingProviderClient(t *testing.T) {
	dir := t.TempDir()
	c, err := loadConsent(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	client, err := llm.HTTPClientForProviderProxy("none")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	defer server.Close()
	for _, accepted := range []bool{false, true, false} {
		if err := c.set(accepted); err != nil {
			t.Fatal(err)
		}
		res, err := client.Get(server.URL)
		if res != nil {
			res.Body.Close()
		}
		if (err == nil) != accepted {
			t.Fatalf("provider permission %t, err %v", accepted, err)
		}
	}
	c, err = loadConsent(dir, false)
	if err != nil || c.allowed() {
		t.Fatal("revoked consent restored")
	}
	w := httptest.NewRecorder()
	c.serve(w, httptest.NewRequest("GET", "/", nil))
	if !json.Valid(w.Body.Bytes()) {
		t.Fatal("invalid status")
	}
}
