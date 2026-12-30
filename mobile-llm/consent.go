package llm

import (
	"context"
	"errors"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
)

// The native host owns one runtime. Keep this check inside every provider
// round trip, including retries and side calls made by an existing client.
var MobileProviderConsent atomic.Bool

type mobileProviderRequest struct{ cancel context.CancelFunc }

var mobileConsentRequests = struct {
	sync.Mutex
	active map[*mobileProviderRequest]struct{}
}{active: make(map[*mobileProviderRequest]struct{})}

// Cancel admitted request contexts without waiting for any HTTP work to finish.
func SetMobileProviderConsent(allowed bool) {
	mobileConsentRequests.Lock()
	defer mobileConsentRequests.Unlock()
	MobileProviderConsent.Store(allowed)
	if !allowed {
		for req := range mobileConsentRequests.active {
			req.cancel()
		}
		clear(mobileConsentRequests.active)
	}
}

type mobileTransport struct{ *httpTraceTransport }

func (t mobileTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx, cancel := context.WithCancel(req.Context())
	active := &mobileProviderRequest{cancel: cancel}
	mobileConsentRequests.Lock()
	if !MobileProviderConsent.Load() {
		mobileConsentRequests.Unlock()
		cancel()
		if req.Body != nil {
			req.Body.Close()
		}
		return nil, errors.New("provider consent required")
	}
	mobileConsentRequests.active[active] = struct{}{}
	mobileConsentRequests.Unlock()
	done := func() {
		cancel()
		mobileConsentRequests.Lock()
		delete(mobileConsentRequests.active, active)
		mobileConsentRequests.Unlock()
	}
	if err := ctx.Err(); err != nil {
		done()
		if req.Body != nil {
			req.Body.Close()
		}
		return nil, err
	}
	resp, err := t.httpTraceTransport.RoundTrip(req.WithContext(ctx))
	if err != nil || resp == nil || resp.Body == nil {
		done()
		return resp, err
	}
	resp.Body = mobileConsentBody{resp.Body, done}
	return resp, nil
}

type mobileConsentBody struct {
	io.ReadCloser
	done func()
}

func (b mobileConsentBody) Close() error {
	b.done()
	return b.ReadCloser.Close()
}
