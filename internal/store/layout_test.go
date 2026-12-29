package store

import (
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSiteLayoutPersistenceAndValidation(t *testing.T) {
	ctx := t.Context()
	db, err := Initialize(ctx, filepath.Join(t.TempDir(), "layout.db"), "test")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	create := func(name string) string {
		site, err := db.CreateSite(ctx, CreateSiteParams{Name: name, AllowedOrigins: []string{"https://example.org"}})
		if err != nil {
			t.Fatal(err)
		}
		return site.ID
	}
	a, b, c, self := create("A"), create("B"), create("C"), create("D")
	read := func(self string) SiteLayout {
		sites, err := db.ListSites(ctx)
		if err != nil {
			t.Fatal(err)
		}
		layout, err := db.SiteLayout(ctx, sites, self)
		if err != nil {
			t.Fatal(err)
		}
		return layout
	}
	original := read(self)
	if !reflect.DeepEqual(original, SiteLayout{{"", []string{a, b, c}}}) {
		t.Fatal(original)
	}
	for _, bad := range []SiteLayout{
		nil, {{"", []string{a, b}}}, {{"", []string{a, b, c, self}}}, {{"", []string{a, b, c, c}}},
		{{"", []string{a, b, c}}, {"empty", []string{}}},
		{{"", []string{a}}, {"Blog", []string{b}}, {"blog", []string{c}}},
		{{"", []string{a, b}}, {" ", []string{c}}},
		{{"", []string{a, b}}, {strings.Repeat("组", 41), []string{c}}},
	} {
		if err := db.SaveSiteLayout(ctx, self, original.Revision(), bad); !errors.Is(err, ErrInvalidLayout) {
			t.Errorf("accepted invalid layout %v: %v", bad, err)
		}
	}
	next := SiteLayout{{"", []string{}}, {"作品", []string{c, b}}, {"Notes", []string{a}}}
	if err := db.SaveSiteLayout(ctx, self, original.Revision(), next); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveSiteLayout(ctx, self, original.Revision(), original); !errors.Is(err, ErrLayoutChanged) {
		t.Fatalf("stale save: %v", err)
	}
	if got := read(self); !reflect.DeepEqual(got, next) {
		t.Fatal(got)
	}
	if err := db.DeleteSite(ctx, a); err != nil {
		t.Fatal(err)
	}
	d := create("D")
	if got := read(b); !reflect.DeepEqual(got, SiteLayout{{"", []string{self, d}}, {"作品", []string{c}}}) {
		t.Fatal(got)
	}
}
