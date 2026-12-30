package main

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func TestMobileStockAttention(t *testing.T) {
	root := t.TempDir()
	for _, key := range []string{"HOME", "TMPDIR", "CODDY_HOME"} {
		t.Setenv(key, root)
	}
	reply, err := mobileCall(root, `{"op":"start"}`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { mobileProcess.current.stop(); mobileProcess.current = nil }()
	if err := mobileProcess.current.consent.set(true); err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, reply.URL+"coddy/attention", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(&http.Cookie{Name: "coddy_mobile", Value: reply.Token})
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var remote mobileReply
	if err := json.NewDecoder(resp.Body).Decode(&remote); err != nil || resp.StatusCode != 200 {
		t.Fatalf("attention: %d %v", resp.StatusCode, err)
	}
	native, err := mobileCall(root, `{"op":"status"}`)
	if err != nil || native != remote || native.Event != "idle" {
		t.Fatalf("native %+v, HTTP %+v, err %v", native, remote, err)
	}
	mobileProcess.current.status = func() (bool, string, uint64) { return true, "permission", 100 }
	if err := mobileProcess.current.consent.set(false); err != nil {
		t.Fatal(err)
	}
	native, err = mobileCall(root, `{"op":"status"}`)
	if err != nil || native != (mobileReply{Event: "idle"}) {
		t.Fatalf("withdrawal exposed stale turn attention: %+v, %v", native, err)
	}

}
