package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zzaiyan/VisitorTrace/internal/store"
)

func TestMapFreshnessAfterPageviews(t *testing.T) {
	app, st, site := testServer(t)
	other, err := st.CreateSite(t.Context(), store.CreateSiteParams{Name: "Other", AllowedOrigins: []string{"https://other.example"}})
	if err != nil {
		t.Fatal(err)
	}
	handler := app.Handler()
	request := func(method, path, tag, agent string, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(`{"path":"/","visitor_id":"00112233445566778899aabbccddeeff"}`))
		req.Header.Set("Origin", "https://example.com")
		req.Header.Set("Referer", "https://example.com/")
		req.Header.Set("User-Agent", agent)
		req.Header.Set("If-None-Match", tag)
		req.Header.Set("Content-Type", "text/plain")
		req.RemoteAddr = "127.0.0.1:7777"
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != status {
			t.Fatalf("%s %s: got %d, want %d", method, path, res.Code, status)
		}
		return res
	}
	const ua = "Mozilla/5.0 Firefox/128.0"
	check := func(path, tag string, pv, uv int) string {
		t.Helper()
		res := request(http.MethodGet, path, tag, ua, 200)
		stats := fmt.Sprintf("Total Pageviews: %d  ·  Unique Visitors: %d", pv, uv)
		if !strings.Contains(res.Body.String(), stats) || res.Header().Get("Cache-Control") != "public, no-cache, must-revalidate" {
			t.Fatalf("%s: expected %s and mandatory revalidation", path, stats)
		}
		fresh := res.Header().Get("ETag")
		if fresh == "" || fresh == tag {
			t.Fatalf("missing or stale ETag for %s", path)
		}
		request(http.MethodGet, path, fresh, ua, 304)
		return fresh
	}
	widget := "/embed/widget?site_id=" + site.ID + "&w=480&h=246"
	api := "/api/v1/sites/" + site.ID
	variants := []string{
		widget, widget + "&metric=uv&lang=ja",
		api + "/map.svg?h=246&w=480", api + "/map.svg?w=320&h=180",
		"/public/" + site.ID + "/analytics-map.svg?range=30d",
	}
	tags := make(map[string]string)
	for _, path := range variants {
		tags[path] = check(path, "", 0, 0)
	}
	otherPath := "/embed/widget?site_id=" + other.ID + "&w=480&h=246"
	otherTag := check(otherPath, "", 0, 0)
	if app.mapCache.sites[site.ID].entries != 4 {
		t.Fatal("equivalent SVG and widget variants did not share an entry")
	}
	request(http.MethodPost, api+"/pageviews", "", "testbot", 204)
	if _, err := st.DB.Exec("UPDATE sites SET accept_pageviews = 0 WHERE id = ?", site.ID); err != nil {
		t.Fatal(err)
	}
	request(http.MethodPost, api+"/pageviews", "", ua, 204)
	if app.mapCache.sites[site.ID].version != 0 {
		t.Fatal("filtered requests invalidated cached maps")
	}
	if _, err := st.DB.Exec("UPDATE sites SET accept_pageviews = 1 WHERE id = ?", site.ID); err != nil {
		t.Fatal(err)
	}
	for range 7 {
		request(http.MethodPost, api+"/pageviews", "", ua, 204)
	}
	for _, path := range variants {
		tags[path] = check(path, tags[path], 7, 1)
	}
	check("/embed/widget?site_id="+site.ID+"&w=481&h=246", "", 7, 1)
	request(http.MethodGet, otherPath, otherTag, ua, 304)
	if app.mapCache.sites[other.ID].version != 0 {
		t.Fatal("another site was marked dirty")
	}

	image := "/embed/widget.svg?site_id=" + site.ID + "&w=480&h=246"
	request(http.MethodHead, image, "", ua, 200)
	res := request(http.MethodGet, image, "", ua, 200)
	if !strings.Contains(res.Body.String(), "Total Pageviews: 8") || res.Header().Get("ETag") != "" || res.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("expected a single uncached image collection")
	}
	check(widget, tags[widget], 8, 2)
	overview, err := st.SiteOverview(t.Context(), site.ID)
	if err != nil || overview.PageviewRecords != 8 {
		t.Fatalf("records: %+v, %v", overview, err)
	}
	if _, err := st.DB.Exec("UPDATE sites SET publish_public=0 WHERE id=?", site.ID); err != nil {
		t.Fatal(err)
	}
	for _, path := range append(variants, image) {
		request(http.MethodGet, path, tags[path], ua, 404)
	}
}
