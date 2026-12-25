package httpserver

import (
	"sync"

	"github.com/EvilFreelancer/coddy-agent/internal/serve"
)

// Only staged for agent revisions with process-wide callbacks. Install them
// once before any subsystem can run and reset only the guarded counters.
var legacy struct {
	sync.Mutex
	turns    int
	revision uint64
	event    string
}

func init() { serve.MobileTurn = MobilePrompt }

func MobilePrompt(delta int, next string) {
	legacy.Lock()
	defer legacy.Unlock()
	legacy.turns += delta
	legacy.revision++
	legacy.event = next
	if legacy.turns > 0 && delta < 0 {
		legacy.event = "running"
	}
}

func prepareMobileStatus() {
	legacy.Lock()
	defer legacy.Unlock()
	legacy.turns, legacy.event, legacy.revision = 0, "idle", 0
}

func (s *Server) mobileStatus() MobileStatus {
	return func() (bool, string, uint64) {
		legacy.Lock()
		defer legacy.Unlock()
		return legacy.turns > 0, legacy.event, legacy.revision
	}
}
