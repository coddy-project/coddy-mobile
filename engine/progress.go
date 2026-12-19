package main

import (
	"context"
	"sync"

	"github.com/EvilFreelancer/coddy-agent/internal/acp"
	"github.com/EvilFreelancer/coddy-agent/internal/session"
)

func mobileRestriction() *session.TurnRestriction {
	return &session.TurnRestriction{AllowedTools: []string{"read", "print_tree", "glob", "grep", "write", "edit", "mkdir", "question"}, ConfineToWorkspace: true, AskAlways: true, Note: "Mobile turns can only work in the private project."}
}

// Native snapshots contain no session identifiers, paths, prompts or answers.
type progress struct {
	mu       sync.Mutex
	count    int
	revision uint64
	event    string
}

func (p *progress) change(delta int, event string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.count += delta
	p.revision++
	p.event = event
}
func (p *progress) snapshot() endpoint {
	p.mu.Lock()
	defer p.mu.Unlock()
	return endpoint{Active: p.count > 0, Revision: p.revision, Event: p.event}
}

type observingSender struct {
	acp.UpdateSender
	activity *progress
}

func (s observingSender) RequestPermission(ctx context.Context, req acp.PermissionRequestParams) (*acp.PermissionResult, error) {
	s.activity.change(0, "permission")
	defer s.activity.change(0, "running")
	return s.UpdateSender.RequestPermission(ctx, req)
}
func (s observingSender) RequestQuestion(ctx context.Context, req acp.QuestionRequestParams) (*acp.QuestionResult, error) {
	s.activity.change(0, "question")
	defer s.activity.change(0, "running")
	return s.UpdateSender.RequestQuestion(ctx, req)
}
