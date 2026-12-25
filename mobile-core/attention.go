package httpserver

func prepareMobileStatus() {}

// The native bridge and GET /coddy/attention read the same manager. Native
// polling needs neither a loopback request nor the WebView's session cookie.
func (s *Server) mobileStatus() MobileStatus {
	return func() (bool, string, uint64) {
		snapshot := s.mgr.Attention.Snapshot()
		return snapshot.Active, snapshot.Event, snapshot.Revision
	}
}
