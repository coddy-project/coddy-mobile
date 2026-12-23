package llm

import (
	"errors"
	"net/http"
	"sync/atomic"
)

// The native host owns one runtime. Keep this check inside every provider
// round trip, including retries and side calls made by an existing client.
var MobileProviderConsent atomic.Bool

type mobileTransport struct{ *httpTraceTransport }

func (t mobileTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if !MobileProviderConsent.Load() {
		if req.Body != nil {
			req.Body.Close()
		}
		return nil, errors.New("provider consent required")
	}
	return t.httpTraceTransport.RoundTrip(req)
}
