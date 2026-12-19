package main

import (
	"context"
	"fmt"
	"github.com/EvilFreelancer/coddy-agent/internal/llm"
	"runtime"
	"strings"
	"time"
)

type script struct {
	text string
	read bool
}

func (p *script) Complete(ctx context.Context, m []llm.Message, t []llm.ToolDefinition) (*llm.Response, error) {
	return p.Stream(ctx, m, t, func(llm.StreamChunk) {})
}
func (p *script) Stream(ctx context.Context, m []llm.Message, _ []llm.ToolDefinition, emit func(llm.StreamChunk)) (*llm.Response, error) {
	answer := "Получено на устройстве\n\n" + p.text + "\n\nЭто проверка потока. Для свободного диалога нужна языковая модель."
	switch strings.ToLower(strings.TrimSpace(p.text)) {
	case "/read", "read readme.md", "прочитай readme.md":
		if !p.read {
			p.read = true
			tc := llm.ToolCall{ID: "demo_read", Name: "read", InputJSON: `{"path":"README.md"}`}
			emit(llm.StreamChunk{ToolCall: &tc})
			return &llm.Response{ToolCalls: []llm.ToolCall{tc}, StopReason: "tool_use"}, nil
		}
		answer = "Не удалось прочитать файл."
		for _, msg := range m {
			if msg.Role == llm.RoleTool && msg.ToolCallID == "demo_read" {
				answer = msg.Content
			}
		}
	case "/info", "info":
		answer = fmt.Sprintf("Coddy Mobile\n%s / %s\n%s\n\nАгент работает внутри приложения. Вместо языковой модели подключён тестовый провайдер.", runtime.GOOS, runtime.GOARCH, runtime.Version())
	}
	chars := []rune(answer)
	step := 1 + len(chars)/48
	for i := 0; i < len(chars); i += step {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(45 * time.Millisecond):
			emit(llm.StreamChunk{TextDelta: string(chars[i:min(i+step, len(chars))])})
		}
	}
	return &llm.Response{Content: answer, StopReason: "end_turn"}, nil
}
