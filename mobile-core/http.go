package httpserver

import (
	"context"
	"net/http"
)

type mobileHostKey struct{}
type mobileHost func(string, http.Handler) http.Handler

// WithMobileHost binds the native session cookie to the actual ephemeral port.
func WithMobileHost(ctx context.Context, wrap func(string, http.Handler) http.Handler) context.Context {
	return context.WithValue(ctx, mobileHostKey{}, mobileHost(wrap))
}

var MobilePrompt func(int, string)
