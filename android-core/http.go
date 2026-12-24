package httpserver

import (
	"context"
	"net/http"
)

type androidHostKey struct{}
type androidHost func(string, http.Handler) http.Handler

// WithAndroidHost binds the native session cookie to the actual ephemeral port.
func WithAndroidHost(ctx context.Context, wrap func(string, http.Handler) http.Handler) context.Context {
	return context.WithValue(ctx, androidHostKey{}, androidHost(wrap))
}

var AndroidPrompt func(int, string)
