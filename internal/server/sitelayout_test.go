package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/zzaiyan/VisitorTrace/internal/store"
)

func TestConsoleTrackingScopeAndPaths(t *testing.T) {
	app, db, site := testAdminServer(t)
	ctx := t.Context()
	if err := app.PrepareSelfTracking(ctx); err != nil {
		t.Fatal(err)
	}
	cookie, _ := loginAdmin(t, app)
	self := app.defaultTrackingID
	path := "/public/" + site.ID + "/analytics"
	for _, item := range []struct{ id, path string }{{site.ID, path}, {self, path}, {self, "/public/" + site.ID}, {self, "/other"}} {
		_, err := db.RecordPageview(ctx, store.PageviewObservation{SiteID: item.id, Hostname: "example.org", Path: item.path, VisitorDigest: bytes.Repeat([]byte{1}, 32), OriginalIP: "192.0.2.4"})
		if err != nil {
			t.Fatal(err)
		}
	}
	get := func(route string) string {
		t.Helper()
		req := httptest.NewRequest("GET", route, nil)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		app.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatal(route, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	dashboard := get("/admin?lang=en")
	if !strings.Contains(dashboard, `<strong>1 / 1</strong>`) || !strings.Contains(dashboard, "3 PV · 1 UV") || !strings.Contains(dashboard, `data-pv="1"`) {
		t.Fatal("self-tracking mixed with dashboard totals")
	}
	sites := get("/admin/sites")
	if strings.Contains(sites, `data-site="`+self+`"`) || !strings.Contains(sites, `class="self-summary"`) {
		t.Fatal("tracking site in editable board")
	}
	if body := get("/admin/records"); strings.Contains(body, "/other") || !strings.Contains(body, "<code>"+path+"</code>") {
		t.Fatal("incorrect default record scope or ordinary site path")
	}
	if csv := get("/admin/records.csv"); strings.Contains(csv, self) || !strings.Contains(csv, path) {
		t.Fatal("incorrect default CSV scope")
	}
	if csv := get("/admin/records.csv?site_id=" + self + "&q=admin+site"); !strings.Contains(csv, path) || strings.Count(csv, "\n") != 3 || strings.Contains(csv, "/other") {
		t.Fatal("search or raw paths lost in export")
	}
	if html := get("/admin/records?site_id=" + self + "&path=" + url.QueryEscape(path)); !strings.Contains(html, `data-filter-label="Admin Site"`) || !strings.Contains(html, ">Admin Site</span>") {
		t.Fatal("missing record name")
	}
	admin := "/admin/sites/" + self
	if html := get(admin); !strings.Contains(html, ">Admin Site</span>") {
		t.Fatal("recent records missing page names")
	}
	for _, lang := range []string{"zh-CN", "en", "ja"} {
		html := get(admin + "/analytics?lang=" + lang)
		if !strings.Contains(html, ">Admin Site</a>") || !strings.Contains(html, "path="+url.QueryEscape(path)) || !strings.Contains(html, ">/other</a>") {
			t.Fatal("missing page name, raw drill-down link or fallback", lang)
		}
		if strings.Index(html, `id="geo-chart"`) > strings.Index(html, `id="trend-chart-interactive"`) {
			t.Fatal("map appears below trend")
		}
	}
	app.basePath = "/vt"
	names := app.overviewNames([]store.Site{site}, self)
	if names.Label("/vt"+path) != site.Name || names.Label(path+"/other") != path+"/other" {
		t.Fatal("expected exact overview paths only")
	}
}

func TestAdminLayoutAuthorizationAndConflict(t *testing.T) {
	app, db, site := testAdminServer(t)
	cookie, csrf := loginAdmin(t, app)
	layout, err := db.SiteLayout(t.Context(), []store.Site{site}, "")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(store.SiteLayout{{IDs: []string{}}, {Name: "<demo>", IDs: []string{site.ID}}})
	post := func(auth bool, csrf string) int {
		values := url.Values{"csrf": {csrf}, "revision": {layout.Revision()}, "layout": {string(data)}}
		req := httptest.NewRequest("POST", "/admin/sites/layout", strings.NewReader(values.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if auth {
			req.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		app.Handler().ServeHTTP(rec, req)
		return rec.Code
	}
	if post(false, csrf) != 303 || post(true, "") != 403 || post(true, csrf) != 200 || post(true, csrf) != 409 {
		t.Fatal("layout authorization or stale revision check failed")
	}
}
