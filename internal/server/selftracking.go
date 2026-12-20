package server

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"

	"github.com/zzaiyan/VisitorTrace/internal/config"
	"github.com/zzaiyan/VisitorTrace/internal/store"
)

// PrepareSelfTracking runs before the HTTP listener starts. A request Host
// header must never decide which origins the automatic destination accepts.
func (s *Server) PrepareSelfTracking(ctx context.Context) error {
	if s.Config.SelfTrackingSiteID != config.AutoTracking {
		return nil
	}
	var origins []string
	if s.Config.BaseURL != "" {
		u, err := url.Parse(s.Config.BaseURL)
		if err != nil {
			return err
		}
		origins = []string{u.Scheme + "://" + u.Host}
	} else {
		host, port, err := net.SplitHostPort(s.Config.Listen)
		if err != nil {
			return err
		}
		if host == "" || net.ParseIP(host).IsUnspecified() {
			host = "127.0.0.1"
		}
		origins = []string{"http://" + net.JoinHostPort(host, port)}
		if net.ParseIP(host).IsLoopback() {
			origins = append(origins, "http://localhost:"+port)
		}
	}
	id, err := s.Store.DefaultTrackingSite(ctx, origins)
	if err != nil {
		return err
	}
	s.defaultTrackingID = id
	return nil
}

func (s *Server) trackingID(cfg config.Config) string {
	if cfg.SelfTrackingSiteID == config.AutoTracking {
		return s.defaultTrackingID
	}
	return cfg.SelfTrackingSiteID
}

func (s *Server) trackingOrigin(r *http.Request, base string) string {
	if base != "" {
		if u, err := url.Parse(base); err == nil {
			return u.Scheme + "://" + u.Host
		}
	}
	return s.requestOrigin(r)
}

func trackingAllowed(target store.Site, origin string) bool {
	return target.AcceptPageviews && !target.PublishPublic && target.AllowsOrigin(origin)
}

func (s *Server) chooseTrackingSite(r *http.Request, base string) (string, error) {
	id := r.PostForm.Get("self_tracking_site_id")
	if id == "" {
		return "", nil
	}
	origin := s.trackingOrigin(r, base)
	if id == "new" {
		site, err := s.Store.CreateSite(r.Context(), store.CreateSiteParams{Name: "VisitorTrace", AllowedOrigins: []string{origin}, Private: true})
		if err != nil {
			return "", err
		}
		return site.ID, nil
	}
	site, err := s.Store.GetSite(r.Context(), id)
	if err != nil || !trackingAllowed(site, origin) {
		return "", errors.New(translate(adminLanguage(r), "track_invalid"))
	}
	return id, nil
}

// Re-check the target at render time: it may have been paused, published,
// reset or deleted since the administrator selected it.
func (s *Server) publicTracker(r *http.Request, source string) string {
	id := s.trackingID(s.effectiveSettings())
	if id == "" || id == source {
		return ""
	}
	target, err := s.Store.GetSite(r.Context(), id)
	if err != nil || !trackingAllowed(target, s.requestOrigin(r)) {
		return ""
	}
	return s.appPath("/embed/tracker.js?site_id=" + url.QueryEscape(id))
}
