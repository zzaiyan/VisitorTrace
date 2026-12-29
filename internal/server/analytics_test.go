package server

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestRangeAndWidgetResponses(t *testing.T) {
	app, _, site := testServer(t)
	get := func(path, encoding, etag string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("Accept-Encoding", encoding)
		req.Header.Set("If-None-Match", etag)
		rec := httptest.NewRecorder()
		app.Handler().ServeHTTP(rec, req)
		return rec
	}
	path := "/public/" + site.ID + "/analytics"
	for _, query := range []string{"", "&start=2026-01-01", "&start=2026-04-31&end=2026-05-01", "&start=2026-11-15&end=2026-10-17"} {
		if got := get(path+"?range=custom"+query, "", "").Code; got != http.StatusBadRequest {
			t.Errorf("invalid range %s returned %d", query, got)
		}
	}
	for _, lang := range []string{"en", "zh-CN", "ja", "en"} {
		r := get(path+"?range=7d&lang="+lang, "", "")
		if r.Code != 200 || !strings.Contains(r.Body.String(), `<html lang="`+lang+`">`) || strings.Count(r.Body.String(), `class="trend-bar"`) != 7 {
			t.Fatalf("range or language incorrect for %s", lang)
		}
	}
	path = "/embed/widget?site_id=" + site.ID
	raw := get(path, "gzip;q=0", "")
	compressed := get(path, "gzip", "")
	if raw.Code != 200 || raw.Header().Get("Content-Encoding") != "" || compressed.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("encoding: %v %v", raw.Header(), compressed.Header())
	}
	reader, err := gzip.NewReader(compressed.Body)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	body, err := io.ReadAll(reader)
	if err != nil || !bytes.Equal(raw.Body.Bytes(), body) {
		t.Fatal("compressed content mismatch")
	}
	etag := compressed.Header().Get("ETag")
	if etag == "" || etag == raw.Header().Get("ETag") || get(path, "gzip", etag).Code != 304 || get(path, "", etag).Code != 200 {
		t.Fatal("conditional request used the wrong representation")
	}
}

func TestRelativeRangeMatchesExportAndPagination(t *testing.T) {
	filters, values, err := parseRecordFilters(url.Values{"q": {"Tokyo"}, "period": {"24h"}}, "en")
	if err != nil {
		t.Fatal(err)
	}
	if filters.Search != "Tokyo" || filters.OccurredTo.Sub(*filters.OccurredFrom) != 24*time.Hour {
		t.Fatal(filters)
	}
	for _, withLimit := range []bool{true, false} {
		next, _, err := parseRecordFilters(recordFilterQuery(values, withLimit), "en")
		if err != nil || recordFilterFingerprint(next, 100) != recordFilterFingerprint(filters, 100) {
			t.Fatalf("unstable filter: %+v %v", next, err)
		}
	}
}

func TestDetailedMapIsOptionalAndCacheable(t *testing.T) {
	app, _, site := testServer(t)
	get := func(path, etag string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("Accept-Encoding", "gzip")
		r.Header.Set("If-None-Match", etag)
		rec := httptest.NewRecorder()
		app.Handler().ServeHTTP(rec, r)
		return rec
	}
	url := "/assets/world-detail.json?v=" + pageAssetRevision
	res := get(url, "")
	tag := res.Header().Get("ETag")
	if res.Code != 200 || res.Header().Get("Content-Encoding") != "gzip" || tag == "" || get(url, tag).Code != 304 {
		t.Fatal("detail caching failed", res.Code, res.Header())
	}
	zr, err := gzip.NewReader(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	body, err := io.ReadAll(zr)
	if err != nil || !bytes.Equal(body, worldDetail) {
		t.Fatal("invalid detail response", err)
	}
	for _, route := range []string{"/public/" + site.ID + "/analytics", "/embed/widget?site_id=" + site.ID} {
		rec := httptest.NewRecorder()
		app.Handler().ServeHTTP(rec, httptest.NewRequest("GET", route, nil))
		if rec.Code != 200 || strings.Contains(rec.Body.String(), "world-detail.json") {
			t.Fatal("unexpected detail request", route, rec.Code)
		}
	}
}
