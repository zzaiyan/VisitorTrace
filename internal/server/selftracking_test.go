package server

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/zzaiyan/VisitorTrace/internal/store"
)

func TestTrackingDestination(t *testing.T) {
	s, db, site := testAdminServer(t)
	cookie, csrf := loginAdmin(t, s)
	ctx := t.Context()
	submit := func(id string) string {
		t.Helper()
		values := url.Values{"password": {"correct horse"}, "csrf": {csrf}, "self_tracking_site_id": {id}}
		req := httptest.NewRequest("POST", "/admin/settings/service", strings.NewReader(values.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Host = "127.0.0.1:8790"
		req.AddCookie(cookie)
		res := httptest.NewRecorder()
		s.Handler().ServeHTTP(res, req)
		if res.Code != 303 {
			t.Fatal(res.Code, res.Body.String())
		}
		return res.Header().Get("Location")
	}
	get := func(path, host string) string {
		t.Helper()
		req := httptest.NewRequest("GET", path, nil)
		req.Host = host
		res := httptest.NewRecorder()
		s.Handler().ServeHTTP(res, req)
		if res.Code != 200 {
			t.Fatal(path, res.Code)
		}
		return res.Body.String()
	}
	path := "/public/" + site.ID + "/analytics"
	const host = "127.0.0.1:8790"
	if err := s.PrepareSelfTracking(ctx); err != nil {
		t.Fatal(err)
	}
	auto := s.defaultTrackingID
	if auto == "" || !strings.Contains(get(path, host), "/embed/tracker.js?site_id="+auto) {
		t.Fatal("default auto tracking unavailable")
	}
	if err := s.PrepareSelfTracking(ctx); err != nil || s.defaultTrackingID != auto {
		t.Fatal("duplicate default site", err)
	}
	submit("")
	saved, err := s.savedSettings()
	if err != nil || saved.SelfTrackingSiteID != "" {
		t.Fatal("disabled setting did not persist", err)
	}
	restarted := New(saved, db)
	if err := restarted.PrepareSelfTracking(ctx); err != nil || restarted.defaultTrackingID != "" {
		t.Fatal("tracking re-enabled on restart", err)
	}
	if strings.Contains(get(path, host), "data-public-tracker") {
		t.Fatal("tracking still active")
	}
	if !strings.Contains(submit(site.ID), "error=") {
		t.Fatal("accepted public site")
	}
	if !strings.Contains(submit("new"), "saved=service") {
		t.Fatal("new site not created")
	}
	cfg, err := s.savedSettings()
	if err != nil {
		t.Fatal(err)
	}
	id := cfg.SelfTrackingSiteID
	dest, err := db.GetSite(ctx, id)
	if err != nil || dest.PublishPublic || !dest.AcceptPageviews || !dest.AllowsOrigin("http://"+host) {
		t.Fatalf("invalid destination %s: %v", id, err)
	}
	if !strings.Contains(get(path, host), "/embed/tracker.js?site_id="+id) {
		t.Fatal("inactive target")
	}
	if strings.Contains(get(path, "unrelated.example"), "data-public-tracker") {
		t.Fatal("unapproved origin")
	}
	if strings.Contains(get("/embed/widget?site_id="+site.ID, host), "data-public-tracker") {
		t.Fatal("tracked widget")
	}
	submit("")
	if strings.Contains(get(path, host), "data-public-tracker") {
		t.Fatal("failed to disable")
	}
	submit(id)
	if err := db.ResetSiteData(ctx, id); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(get(path, host), "data-public-tracker") {
		t.Fatal("tracked a paused site")
	}
	if err := db.DeleteSite(ctx, id); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(get(path, host), "data-public-tracker") {
		t.Fatal("tracked a deleted site")
	}
}

func TestOverviewDestinationAndPrivacy(t *testing.T) {
	s, db, site := testServer(t)
	params := store.UpdateSiteParams{Name: site.Name, Timezone: site.Timezone, AllowedOrigins: []string{"https://blog.example.org", "https://private.example.org"}, AcceptPageviews: true, PublishPublic: true, DedupWindowDays: 1, RetentionDays: 30, PublicLanguage: "en"}
	for _, link := range []string{"javascript:bad", "https://other.example.org", "https://blog.example.org/?token=value"} {
		params.PublicHomeURL = link
		if _, err := db.UpdateSite(t.Context(), site.ID, params); err == nil {
			t.Fatalf("invalid public link %s", link)
		}
	}
	params.PublicHomeURL = "https://blog.example.org/blog/"
	if _, err := db.UpdateSite(t.Context(), site.ID, params); err != nil {
		t.Fatal(err)
	}
	path := "/public/" + site.ID + "/analytics"
	for _, test := range []struct {
		suffix string
		status int
	}{{"", 200}, {"?range=custom&start=2026-01-02&end=2026-01-03", 400}, {"-map.svg?start=2026-01-02&end=2026-01-03", 400}} {
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path+test.suffix, nil))
		if rec.Code != test.status {
			t.Fatalf("%s %d", test.suffix, rec.Code)
		}
		if test.suffix == "" {
			body := rec.Body.String()
			if !strings.Contains(body, params.PublicHomeURL) || strings.Contains(body, "private.example.org") || !strings.Contains(body, `href="?range=all" aria-current="page"`) {
				t.Error("unexpected overview settings")
			}
		}
	}
}

func TestComparisonAndDrilldown(t *testing.T) {
	a := store.PublicAnalyticsData{SiteID: "demo", StartDate: "2026-05-01", EndDate: "2026-05-02", Daily: []store.DailyMetric{{Pageviews: 4, UniqueVisitors: 3}, {}}, Previous: []store.DailyMetric{{Pageviews: 2}, {}}}
	m := trafficMetrics(a, "en")
	if m[0].Delta != "+100.0%" || m[1].Delta != "New" || m[2].Value != "2.0" || m[3].Value != "1" {
		t.Fatalf("%+v", m)
	}
	link, err := url.Parse(recordLink(a, "path", "/中文/a+b&c"))
	if err != nil {
		t.Fatal(err)
	}
	filters, v, err := parseRecordFilters(link.Query(), "en")
	if err != nil || filters.Path != "/%E4%B8%AD%E6%96%87/a+b&c" || filters.LocalStart != a.StartDate || filters.LocalEnd != a.EndDate {
		t.Fatalf("link %s: %v", link, err)
	}
	for _, limit := range []bool{true, false} {
		f, _, err := parseRecordFilters(recordFilterQuery(v, limit), "en")
		if err != nil || recordFilterFingerprint(f, 100) != recordFilterFingerprint(filters, 100) {
			t.Fatal("lost date range on export or pagination")
		}
	}
}
