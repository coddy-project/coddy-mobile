package httpserver

import (
	"encoding/json"
	"testing"

	"github.com/EvilFreelancer/coddy-agent/internal/acp"
	"github.com/EvilFreelancer/coddy-agent/internal/session"
	"golang.org/x/sys/unix"
)

func TestMobileTurnSignals(t *testing.T) {
	var a session.TurnAttention
	s := Sender{attention: &a}
	fd, err := a.WatchMobileStatus()
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	defer a.CloseMobileWatch()
	hint := func(want bool) {
		t.Helper()
		var b [2]byte
		n, err := unix.Read(fd, b[:])
		if want && (n != 1 || err != nil || b[0] != 1) || !want && err != unix.EAGAIN {
			t.Fatalf("want signal %t, got %d %v", want, n, err)
		}
	}
	send := func(status string) {
		t.Helper()
		if err := s.SendSessionUpdate("private", acp.ToolCallStatusUpdate{ToolCallID: "secret", Status: status}); err != nil {
			t.Fatal(err)
		}
	}
	send("completed")
	hint(false)
	a.BeginTurn()
	hint(true)
	start, run, steps := a.MobileSnapshot()
	if run == 0 || steps != 0 || start.Event != "running" {
		t.Fatalf("start %v %d %d", start, run, steps)
	}
	send("in_progress")
	hint(false)
	send("completed")
	hint(true)
	snap, current, steps := a.MobileSnapshot()
	if current != run || steps != 1 || snap != start {
		t.Fatalf("progress altered public snapshot: %v %d %d", snap, current, steps)
	}
	raw, err := json.Marshal(a.Snapshot())
	if err != nil || string(raw) != `{"active":true,"revision":1,"event":"running"}` {
		t.Fatalf("private data escaped: %s %v", raw, err)
	}
	a.BeginTurn()
	hint(true)
	if _, current, _ := a.MobileSnapshot(); current != 0 {
		t.Fatal("parallel turns are not one continuable run")
	}
	a.EndTurn(false)
	hint(true)
	if _, current, _ := a.MobileSnapshot(); current == 0 || current == run {
		t.Fatal("coalesced overlap inherited the original grant")
	}
	resume := a.WaitQuestion()
	hint(true)
	if _, current, _ := a.MobileSnapshot(); current != 0 {
		t.Fatal("waiting for a person is not progress")
	}
	resume()
	hint(true)
	a.EndTurn(false)
	hint(true)
	next, err := a.WatchMobileStatus()
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(next)
	if n, err := unix.Read(fd, make([]byte, 1)); n != 0 || err != nil {
		t.Fatalf("old reader still connected: %d %v", n, err)
	}
	a.BeginTurn()
	for i := 0; i < 100000; i++ {
		a.MobileStep()
	}
	if _, _, steps := a.MobileSnapshot(); steps != 100000 {
		t.Fatal("undrained pipe blocked or lost engine progress")
	}
	a.EndTurn(true)
}
