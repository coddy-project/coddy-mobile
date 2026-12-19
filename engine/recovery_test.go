package main

import (
	"context"
	"testing"

	"github.com/EvilFreelancer/coddy-agent/internal/llm"
)

func TestReadOnlyUsesFixedPath(t *testing.T) {
	p := script{text: "/read ../../history.json"}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	reply, err := p.Stream(ctx, nil, nil, func(c llm.StreamChunk) { t.Fatalf("unexpected output: %v", c) })
	if err != context.Canceled || reply != nil {
		t.Fatal(reply, err)
	}
	p.text = "/read"
	r, err := p.Complete(context.Background(), nil, nil)
	if err != nil || len(r.ToolCalls) != 1 || r.ToolCalls[0].Name != "read" || r.ToolCalls[0].InputJSON != `{"path":"README.md"}` {
		t.Fatal(r, err)
	}
}
