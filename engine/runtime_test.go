package main

import (
	"github.com/EvilFreelancer/coddy-agent/internal/session"
	"path/filepath"
	"testing"
)

func TestNativeContract(t *testing.T) {
	root := t.TempDir()
	for _, msg := range []string{`{"op":"start"}`, `{"op":"start","key":"deadbeef"}`, `{"op":"status"}`, `{"op":"import"}`} {
		if start(root, msg).Error == "" {
			t.Fatal(msg)
		}
	}
	var activity progress
	activity.change(1, "running")
	activity.change(1, "running")
	activity.change(-1, "done")
	if s := activity.snapshot(); !s.Active || s.Revision != 3 {
		t.Fatal(s)
	}
	activity.change(-1, "error")
	if s := activity.snapshot(); s.Active || s.Event != "error" || s.Revision != 4 {
		t.Fatal(s)
	}
}

func TestMobileFence(t *testing.T) {
	project := filepath.Join(t.TempDir(), "project")
	r := mobileRestriction()
	if !r.ConfineToWorkspace || !r.AskAlways || !r.Allows("edit") || r.Allows("run_command") || r.Allows("config_get") || r.Allows("http_request") || r.Allows("spawn_agent") || session.PathInWorkspace("../coddy/config.yaml", project, "", nil) {
		t.Fatal(r)
	}
}
