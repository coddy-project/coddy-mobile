package httpserver

import (
	"context"
	"net/http"
)

type mobileHostKey struct{}
type MobileStatus func() (active bool, event string, revision uint64)
type MobileRemote func(op, origin, name, token, route string, remember bool) (string, error)
type mobileHost func(string, http.Handler, MobileStatus, MobileRemote) http.Handler

// WithMobileHost binds the native session cookie to the actual ephemeral port.
func WithMobileHost(ctx context.Context, wrap func(string, http.Handler, MobileStatus, MobileRemote) http.Handler) context.Context {
	prepareMobileStatus()
	return context.WithValue(ctx, mobileHostKey{}, mobileHost(wrap))
}
