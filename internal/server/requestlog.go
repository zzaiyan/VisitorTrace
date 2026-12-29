package server

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"
)

type requestFailures struct {
	mu   sync.Mutex
	last map[string]failure
}
type failure struct {
	site, message string
	since         time.Time
	repeats       int
}

// Bound state by the fixed set of handler events, never by visitor input.
// Different sites or causes remain immediately visible, even during an outage.
func (f *requestFailures) admit(event, site, message string, now time.Time) (bool, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.last == nil {
		f.last = make(map[string]failure)
	}
	prev, ok := f.last[event]
	same := ok && prev.site == site && prev.message == message
	if same && now.Sub(prev.since) < time.Minute {
		prev.repeats++
		f.last[event] = prev
		return false, 0
	}
	f.last[event] = failure{site: site, message: message, since: now}
	if same {
		return true, prev.repeats
	}
	return true, 0
}

func (s *Server) logRequestError(r *http.Request, event, site string, err error) {
	if errors.Is(err, context.Canceled) && r.Context().Err() != nil {
		return
	}
	log, repeats := s.failures.admit(event, site, err.Error(), time.Now())
	if !log {
		return
	}
	attrs := []any{"error", err}
	if site != "" {
		attrs = append(attrs, "site_id", site)
	}
	if repeats > 0 {
		attrs = append(attrs, "suppressed", repeats)
	}
	s.logger.ErrorContext(r.Context(), event, attrs...)
}
