package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Layout is console metadata, never an input to collection or aggregation.
// The first group is the default group and may be empty.
type SiteGroup struct {
	Name string   `json:"name"`
	IDs  []string `json:"ids"`
}
type SiteLayout []SiteGroup

var (
	ErrLayoutChanged = errors.New("site layout changed")
	ErrInvalidLayout = errors.New("invalid site layout")
)

func (layout SiteLayout) Revision() string {
	data, _ := json.Marshal(layout)
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

// Ignore removed sites and append new ones in creation order. A site can
// become the tracking destination (or stop being one) without a layout edit.
func (s *Store) SiteLayout(ctx context.Context, sites []Site, self string) (SiteLayout, error) {
	var raw string
	err := s.DB.QueryRowContext(ctx, `SELECT value FROM service_meta WHERE key='site_layout'`).Scan(&raw)
	if err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	var saved SiteLayout
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &saved); err != nil {
			return nil, err
		}
	}
	available := make(map[string]bool, len(sites))
	for _, site := range sites {
		if site.ID != self {
			available[site.ID] = true
		}
	}
	layout := SiteLayout{{IDs: []string{}}}
	for _, group := range saved {
		var ids []string
		for _, id := range group.IDs {
			if available[id] {
				ids = append(ids, id)
				delete(available, id)
			}
		}
		if len(ids) == 0 {
			continue
		}
		if group.Name == "" {
			layout[0].IDs = ids
		} else {
			layout = append(layout, SiteGroup{Name: group.Name, IDs: ids})
		}
	}
	for _, site := range sites {
		if available[site.ID] {
			layout[0].IDs = append(layout[0].IDs, site.ID)
		}
	}
	return layout, nil
}

// Save only a complete permutation of the regular sites, serialized with
// site creation/deletion and other edits from this instance.
func (s *Store) SaveSiteLayout(ctx context.Context, self, revision string, layout SiteLayout) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	sites, err := s.ListSites(ctx)
	if err != nil {
		return err
	}
	current, err := s.SiteLayout(ctx, sites, self)
	if err != nil {
		return err
	}
	if current.Revision() != revision {
		return ErrLayoutChanged
	}
	remaining := make(map[string]bool, len(sites))
	for _, group := range current {
		for _, id := range group.IDs {
			remaining[id] = true
		}
	}
	if len(layout) == 0 {
		return ErrInvalidLayout
	}
	names := make(map[string]bool)
	for i, g := range layout {
		name := strings.ToLower(g.Name)
		if (i == 0) != (name == "") || (i > 0 && len(g.IDs) == 0) || g.IDs == nil || names[name] ||
			strings.TrimSpace(g.Name) != g.Name || utf8.RuneCountInString(g.Name) > 40 || strings.IndexFunc(g.Name, unicode.IsControl) >= 0 {
			return ErrInvalidLayout
		}
		names[name] = true
		for _, id := range g.IDs {
			if !remaining[id] {
				return ErrInvalidLayout
			}
			delete(remaining, id)
		}
	}
	if len(remaining) != 0 {
		return ErrInvalidLayout
	}
	data, err := json.Marshal(layout)
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO service_meta(key,value) VALUES('site_layout',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, string(data))
	return err
}
