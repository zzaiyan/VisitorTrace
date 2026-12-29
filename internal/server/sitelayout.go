package server

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/zzaiyan/VisitorTrace/internal/store"
)

type siteSection struct {
	Name  string
	Sites []siteSummary
}

func (s *Server) adminSaveLayout(w http.ResponseWriter, r *http.Request) {
	session, ok := s.requireAdmin(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if !s.validCSRF(r, session) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	var layout store.SiteLayout
	if json.Unmarshal([]byte(r.PostForm.Get("layout")), &layout) != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	err := s.Store.SaveSiteLayout(r.Context(), s.trackingID(s.effectiveSettings()), r.PostForm.Get("revision"), layout)
	switch {
	case errors.Is(err, store.ErrInvalidLayout):
		w.WriteHeader(http.StatusBadRequest)
	case errors.Is(err, store.ErrLayoutChanged):
		w.WriteHeader(http.StatusConflict)
	case err != nil:
		w.WriteHeader(http.StatusInternalServerError)
	default:
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(layout.Revision()))
	}
}
