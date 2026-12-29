package server

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/zzaiyan/VisitorTrace/internal/config"
	"github.com/zzaiyan/VisitorTrace/internal/geoip"
	"github.com/zzaiyan/VisitorTrace/internal/maprender"
	"github.com/zzaiyan/VisitorTrace/internal/password"
	"github.com/zzaiyan/VisitorTrace/internal/selfupdate"
	"github.com/zzaiyan/VisitorTrace/internal/store"
)

type blockingGeoIPLookup struct {
	entered chan struct{}
	release chan struct{}
}

func (b blockingGeoIPLookup) Lookup(ctx context.Context, _ netip.Addr) (geoip.Location, error) {
	select {
	case b.entered <- struct{}{}:
	default:
	}
	select {
	case <-b.release:
		return geoip.Location{CountryCode: "CN", City: "香港特别行政区"}, nil
	case <-ctx.Done():
		return geoip.Location{}, ctx.Err()
	}
}

func TestHealthEndpoints(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default(dir)
	if err := os.WriteFile(cfg.GeoIPPath, []byte("placeholder"), 0o600); err != nil {
		t.Fatalf("write GeoIP fixture: %v", err)
	}
	st, err := store.Initialize(context.Background(), filepath.Join(dir, "visitortrace.sqlite3"), "test-hash")
	if err != nil {
		t.Fatalf("Initialize() error = %v", err)
	}
	defer st.Close()
	app := New(cfg, st)

	live := httptest.NewRecorder()
	app.Handler().ServeHTTP(live, httptest.NewRequest(http.MethodGet, "/health/live", nil))
	if live.Code != http.StatusOK {
		t.Fatalf("live status = %d, want %d", live.Code, http.StatusOK)
	}

	ready := httptest.NewRecorder()
	app.Handler().ServeHTTP(ready, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
	if ready.Code != http.StatusServiceUnavailable {
		t.Fatalf("ready status = %d, want %d", ready.Code, http.StatusServiceUnavailable)
	}
}

func TestPageviewCollection(t *testing.T) {
	app, st, site := testServer(t)
	handler := app.Handler()
	body := `{"path":"/about/","visitor_id":"00112233445566778899aabbccddeeff","hostname":"example.com"}`
	request := httptest.NewRequest(http.MethodPost, "/api/v1/sites/"+site.ID+"/pageviews", strings.NewReader(body))
	request.Header.Set("Origin", "https://example.com")
	request.Header.Set("Content-Type", "text/plain;charset=UTF-8")
	request.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) Firefox/128.0")
	request.RemoteAddr = "192.0.2.10:1234"
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("collection status = %d, body = %q", response.Code, response.Body.String())
	}
	var count int
	if err := st.DB.QueryRow(`SELECT COUNT(*) FROM pageviews WHERE site_id = ? AND path = '/about/'`, site.ID).Scan(&count); err != nil {
		t.Fatalf("count Pageview Records: %v", err)
	}
	if count != 1 {
		t.Fatalf("Pageview Record count = %d, want 1", count)
	}
	var hostname, method string
	if err := st.DB.QueryRow(`SELECT hostname, collection_method FROM pageviews WHERE site_id = ?`, site.ID).Scan(&hostname, &method); err != nil {
		t.Fatalf("read Pageview hostname: %v", err)
	}
	if hostname != "example.com" || method != store.CollectionMethodJS {
		t.Fatalf("Pageview hostname/method = %q/%q, want example.com/%s", hostname, method, store.CollectionMethodJS)
	}
}

func TestPageviewCollectionRejectsDisallowedOrigin(t *testing.T) {
	app, st, site := testServer(t)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/sites/"+site.ID+"/pageviews", strings.NewReader(`{"path":"/"}`))
	request.Header.Set("Origin", "https://evil.example")
	request.Header.Set("Content-Type", "text/plain")
	request.Header.Set("User-Agent", "Mozilla/5.0 Firefox/128.0")
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("collection status = %d, want %d", response.Code, http.StatusForbidden)
	}
	var count int
	if err := st.DB.QueryRow(`SELECT COUNT(*) FROM pageviews`).Scan(&count); err != nil {
		t.Fatalf("count Pageview Records: %v", err)
	}
	if count != 0 {
		t.Fatalf("disallowed request created %d records", count)
	}
}

func TestPageviewCollectionRejectsMismatchedHostname(t *testing.T) {
	app, st, site := testServer(t)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/sites/"+site.ID+"/pageviews", strings.NewReader(`{"path":"/","hostname":"other.example"}`))
	request.Header.Set("Origin", "https://example.com")
	request.Header.Set("Content-Type", "text/plain")
	request.Header.Set("User-Agent", "Mozilla/5.0 Firefox/128.0")
	request.RemoteAddr = "192.0.2.11:1234"
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("collection status = %d, want %d", response.Code, http.StatusBadRequest)
	}
	var count int
	if err := st.DB.QueryRow(`SELECT COUNT(*) FROM pageviews`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("mismatched hostname created %d records", count)
	}
}

func TestTrackerScript(t *testing.T) {
	app, _, site := testServer(t)
	request := httptest.NewRequest(http.MethodGet, "/embed/tracker.js?site_id="+site.ID, nil)
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("tracker status = %d, body = %q", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), "window.VisitorTrace.track") || !strings.Contains(response.Body.String(), "hostname: hostname") {
		t.Fatal("tracker response does not expose the explicit track API")
	}
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	if _, err := io.Copy(writer, bytes.NewReader(response.Body.Bytes())); err != nil {
		t.Fatalf("compress tracker: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close tracker compressor: %v", err)
	}
	if compressed.Len() > 2*1024 {
		t.Fatalf("tracker gzip size = %d bytes, want <= 2048", compressed.Len())
	}
}

func TestIntegratedWidgetScript(t *testing.T) {
	app, _, site := testServer(t)
	request := httptest.NewRequest(http.MethodGet, "/embed/widget.js?site_id="+site.ID+"&w=640", nil)
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("widget status = %d, body = %q", response.Code, response.Body.String())
	}
	body := response.Body.String()
	for _, want := range []string{"visitortrace-widget", `new URL("embed/widget", appURL)`, `document.createElement("iframe")`, `allow-scripts allow-popups allow-popups-to-escape-sandbox`, `frame.style.aspectRatio`, `event.source !== frame.contentWindow`, `visitortrace:resize`} {
		if !strings.Contains(body, want) {
			t.Fatalf("widget response is missing %q", want)
		}
	}
}

func TestSeparatedMapScript(t *testing.T) {
	app, _, site := testServer(t)
	request := httptest.NewRequest(http.MethodGet, "/embed/map.js?site_id="+site.ID+"&w=640", nil)
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("separated map status = %d, body = %q", response.Code, response.Body.String())
	}
	body := response.Body.String()
	if strings.Contains(body, "pageviews") || strings.Contains(body, "sendBeacon") {
		t.Fatal("separated map response includes tracking code")
	}
	for _, want := range []string{`new URL("embed/widget", appURL)`, `document.createElement("iframe")`, `frame.loading = "lazy"`, `visitortrace:resize`} {
		if !strings.Contains(body, want) {
			t.Fatalf("separated map response is missing %q", want)
		}
	}
}

func TestInteractiveWidgetFrameRendersAndDoesNotCollect(t *testing.T) {
	app, st, site := testServer(t)
	latitude := 30.5928
	longitude := 114.3055
	_, err := st.RecordPageview(context.Background(), store.PageviewObservation{
		SiteID: site.ID, Hostname: "example.com", Path: "/existing", CountryCode: "CN", RegionCode: "HB", City: "Wuhan",
		Latitude: &latitude, Longitude: &longitude, VisitorDigest: bytes.Repeat([]byte{1}, 32), OriginalIP: "192.0.2.1", OperatingSystem: "Linux", Browser: "Firefox",
	})
	if err != nil {
		t.Fatalf("RecordPageview() error = %v", err)
	}
	request := httptest.NewRequest(http.MethodGet, "/embed/widget?site_id="+site.ID+"&w=320&h=180&lang=en", nil)
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("interactive widget status = %d, body = %q", response.Code, response.Body.String())
	}
	body := response.Body.String()
	for _, want := range []string{
		`<!doctype html>`, `<html lang="en">`, `width="320" height="180"`, `data-width="320" data-height="180"`, `data-city="Wuhan"`, `id="widget-tooltip"`,
		`href="/public/` + site.ID + `/analytics"`, `draggable="false"`, `data-attribution="IP geolocation by DB-IP"`, `dragstart`, `pointerover`, `(hover: none)`, `window.parent.postMessage`, `visitortrace:resize`, `.visitortrace-marker > title`,
		`visitortrace-map-content`, `visitortrace-marker-layer`, `root.addEventListener("click"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("interactive widget body is missing %q", want)
		}
	}
	japaneseRequest := httptest.NewRequest(http.MethodGet, "/embed/widget?site_id="+site.ID+"&lang=ja", nil)
	japaneseResponse := httptest.NewRecorder()
	app.Handler().ServeHTTP(japaneseResponse, japaneseRequest)
	if japaneseResponse.Code != http.StatusOK || !strings.Contains(japaneseResponse.Body.String(), `<html lang="ja">`) || !strings.Contains(japaneseResponse.Body.String(), "訪問者") {
		t.Fatalf("Japanese interactive widget = %d, body = %q", japaneseResponse.Code, japaneseResponse.Body.String())
	}
	if strings.Contains(body, svgXMLDeclaration) {
		t.Fatal("interactive widget retained the standalone SVG XML declaration")
	}
	for _, unwanted := range []string{`id="widget-map-controls"`, `addEventListener("wheel"`, `setPointerCapture`, `VisitorTraceMapControls`, `resetView`, `touch-action: none`, `cursor: grab`} {
		if strings.Contains(body, unwanted) {
			t.Fatalf("interactive widget retained advanced map interaction %q", unwanted)
		}
	}
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	if _, err := writer.Write(response.Body.Bytes()); err != nil {
		t.Fatalf("compress interactive widget: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close interactive widget compressor: %v", err)
	}
	// Preserve the detailed community basemap, including small islands and dashes.
	if compressed.Len() > 128*1024 {
		t.Fatalf("interactive widget gzip size = %d bytes, want <= 128 KiB", compressed.Len())
	}
	if response.Header().Get("Cache-Control") != "public, no-cache, must-revalidate" || !strings.HasPrefix(response.Header().Get("Content-Type"), "text/html") || response.Header().Get("Cross-Origin-Resource-Policy") != "cross-origin" || !strings.Contains(response.Header().Get("Content-Security-Policy"), "frame-ancestors *") {
		t.Fatalf("interactive widget headers = %#v", response.Header())
	}
	etag := response.Header().Get("ETag")
	if etag == "" {
		t.Fatal("interactive widget is missing ETag")
	}
	conditional := httptest.NewRequest(http.MethodGet, "/embed/widget?site_id="+site.ID+"&w=320&h=180&lang=en", nil)
	conditional.Header.Set("If-None-Match", etag)
	conditionalResponse := httptest.NewRecorder()
	app.Handler().ServeHTTP(conditionalResponse, conditional)
	if conditionalResponse.Code != http.StatusNotModified {
		t.Fatalf("conditional interactive widget status = %d, want %d", conditionalResponse.Code, http.StatusNotModified)
	}
	var count int
	if err := st.DB.QueryRow(`SELECT COUNT(*) FROM pageviews`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("interactive widget frame created Pageview records: count = %d", count)
	}
}

func TestGeoIPAttributionSharesPrefixAcrossActiveSources(t *testing.T) {
	app, _, site := testAdminServer(t)
	app.Config.GeoIPPreset = "precise"
	app.Config.GeoIPDomesticOffline = "dbip"
	app.Config.GeoIPDomesticOnline = "ipinfo"
	app.Config.GeoIPForeignOffline = "tencent"
	app.Config.GeoIPForeignOnline = "amap"
	app.Config.GeoIPBackups = []string{"ip2region"}
	attrs := app.geoIPAttributions()
	if len(attrs) != 4 || attrs[0].Label != "DB-IP" || attrs[1].Label != "IPinfo" || attrs[2].Label != "Tencent Maps" || attrs[3].Label != "Amap" {
		t.Fatalf("active attribution sources = %#v", attrs)
	}
	handler := app.Handler()
	public := httptest.NewRecorder()
	handler.ServeHTTP(public, httptest.NewRequest(http.MethodGet, "/public/"+site.ID+"/analytics?range=all", nil))
	publicBody := public.Body.String()
	if public.Code != http.StatusOK || strings.Count(publicBody, "IP geolocation by") != 1 ||
		!strings.Contains(publicBody, `>DB-IP</a>`) || !strings.Contains(publicBody, `>IPinfo</a>`) || !strings.Contains(publicBody, `>Tencent Maps</a>`) || !strings.Contains(publicBody, `>Amap</a>`) ||
		strings.Contains(publicBody, `>MaxMind</a>`) || strings.Contains(publicBody, `>ip2region</a>`) {
		t.Fatalf("public attribution = %d %s", public.Code, publicBody)
	}
	widget := httptest.NewRecorder()
	handler.ServeHTTP(widget, httptest.NewRequest(http.MethodGet, "/embed/widget?site_id="+site.ID, nil))
	if widget.Code != http.StatusOK || !strings.Contains(widget.Body.String(), `data-attribution="IP geolocation by DB-IP · IPinfo · Tencent Maps · Amap"`) {
		t.Fatalf("widget attribution = %d %s", widget.Code, widget.Body.String())
	}
	cookie, _ := loginAdmin(t, app)
	adminRequest := httptest.NewRequest(http.MethodGet, "/admin/sites/"+site.ID, nil)
	adminRequest.AddCookie(cookie)
	admin := httptest.NewRecorder()
	handler.ServeHTTP(admin, adminRequest)
	if admin.Code != http.StatusOK || strings.Count(admin.Body.String(), "IP geolocation by") != 2 {
		t.Fatalf("Admin map attribution = %d, prefix count %d", admin.Code, strings.Count(admin.Body.String(), "IP geolocation by"))
	}
	app.Config.GeoIPPreset = "recommended"
	app.Config.GeoIPForeignOffline = "ipinfo"
	attrs = app.geoIPAttributions()
	if len(attrs) != 2 || attrs[0].Label != "DB-IP" || attrs[1].Label != "IPinfo" {
		t.Fatalf("non-primary services should be omitted: %#v", attrs)
	}
}

func TestInteractiveWidgetFrameValidatesPublicInput(t *testing.T) {
	app, st, site := testServer(t)
	invalid := httptest.NewRecorder()
	app.Handler().ServeHTTP(invalid, httptest.NewRequest(http.MethodGet, "/embed/widget?site_id="+site.ID+"&lang=invalid", nil))
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("invalid interactive widget language status = %d", invalid.Code)
	}
	if _, err := st.DB.Exec(`UPDATE sites SET publish_public = 0 WHERE id = ?`, site.ID); err != nil {
		t.Fatal(err)
	}
	private := httptest.NewRecorder()
	app.Handler().ServeHTTP(private, httptest.NewRequest(http.MethodGet, "/embed/widget?site_id="+site.ID, nil))
	if private.Code != http.StatusNotFound {
		t.Fatalf("private interactive widget status = %d", private.Code)
	}
}

func TestIntegratedImageWidgetRecordsAndRenders(t *testing.T) {
	app, st, site := testServer(t)
	handler := app.Handler()
	request := httptest.NewRequest(http.MethodGet, "/embed/widget.svg?site_id="+site.ID+"&path=%2Fexplicit&w=320&h=180", nil)
	request.Header.Set("Referer", "https://example.com/from-referer?ignored=1")
	request.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) Firefox/128.0")
	request.RemoteAddr = "192.0.2.20:1234"
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `<svg`) || !strings.Contains(response.Body.String(), `width="320" height="180"`) {
		t.Fatalf("image widget = status %d body %q", response.Code, response.Body.String())
	}
	if response.Header().Get("Cache-Control") != "private, no-store" || !strings.HasPrefix(response.Header().Get("Content-Type"), "image/svg+xml") || response.Header().Get("ETag") != "" {
		t.Fatalf("image widget headers = cache %q content-type %q etag %q", response.Header().Get("Cache-Control"), response.Header().Get("Content-Type"), response.Header().Get("ETag"))
	}

	request = httptest.NewRequest(http.MethodGet, "/embed/widget.svg?site_id="+site.ID, nil)
	request.Header.Set("Referer", "https://example.com/from-referer?ignored=1")
	request.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) Firefox/128.0")
	request.RemoteAddr = "192.0.2.20:1234"
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("image widget Referer-path status = %d", response.Code)
	}
	rows, err := st.DB.Query(`SELECT hostname, path, collection_method, original_ip, operating_system, browser FROM pageviews ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	wantPaths := []string{"/explicit", "/from-referer"}
	index := 0
	for rows.Next() {
		var hostname, path, method, originalIP, operatingSystem, browser string
		if err := rows.Scan(&hostname, &path, &method, &originalIP, &operatingSystem, &browser); err != nil {
			t.Fatal(err)
		}
		if index >= len(wantPaths) || hostname != "example.com" || path != wantPaths[index] || method != store.CollectionMethodImage || originalIP != "192.0.2.20" || operatingSystem != "Linux" || browser != "Firefox" {
			t.Fatalf("image Pageview %d = host %q path %q method %q ip %q os %q browser %q", index, hostname, path, method, originalIP, operatingSystem, browser)
		}
		index++
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if index != len(wantPaths) {
		t.Fatalf("image Pageview count = %d, want %d", index, len(wantPaths))
	}
}

func TestIntegratedImageWidgetDegradesToReadOnly(t *testing.T) {
	tests := []struct {
		name      string
		referer   string
		userAgent string
	}{
		{name: "missing Referer", userAgent: "Mozilla/5.0 Firefox/128.0"},
		{name: "disallowed Referer", referer: "https://evil.example/page", userAgent: "Mozilla/5.0 Firefox/128.0"},
		{name: "bot", referer: "https://example.com/page", userAgent: "ExampleBot/1.0"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			app, st, site := testServer(t)
			request := httptest.NewRequest(http.MethodGet, "/embed/widget.svg?site_id="+site.ID, nil)
			request.Header.Set("Referer", test.referer)
			request.Header.Set("User-Agent", test.userAgent)
			request.RemoteAddr = "192.0.2.21:1234"
			response := httptest.NewRecorder()
			app.Handler().ServeHTTP(response, request)
			if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `<svg`) {
				t.Fatalf("image widget = status %d body %q", response.Code, response.Body.String())
			}
			var count int
			if err := st.DB.QueryRow(`SELECT COUNT(*) FROM pageviews`).Scan(&count); err != nil {
				t.Fatal(err)
			}
			if count != 0 {
				t.Fatalf("read-only image request created %d Pageviews", count)
			}
		})
	}
}

func TestIntegratedImageWidgetValidatesBeforeRecording(t *testing.T) {
	app, st, site := testServer(t)
	request := httptest.NewRequest(http.MethodGet, "/embed/widget.svg?site_id="+site.ID+"&unknown=value", nil)
	request.Header.Set("Referer", "https://example.com/page")
	request.Header.Set("User-Agent", "Mozilla/5.0 Firefox/128.0")
	request.RemoteAddr = "192.0.2.22:1234"
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("invalid image widget status = %d, want %d", response.Code, http.StatusBadRequest)
	}
	var count int
	if err := st.DB.QueryRow(`SELECT COUNT(*) FROM pageviews`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("invalid image request created %d Pageviews", count)
	}
}

func TestSubpathRoutesAndConfiguredBaseURL(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default(dir)
	cfg.BaseURL = "https://stats.example.com/visitortrace"
	configPath := filepath.Join(dir, "config.json")
	if err := config.Save(configPath, cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}
	passwordHash, err := password.Hash([]byte("correct horse"))
	if err != nil {
		t.Fatalf("Hash() error = %v", err)
	}
	st, err := store.Initialize(context.Background(), cfg.DatabasePath, passwordHash)
	if err != nil {
		t.Fatalf("Initialize() error = %v", err)
	}
	defer st.Close()
	site, err := st.CreateSite(context.Background(), store.CreateSiteParams{Name: "Subpath Site", AllowedOrigins: []string{"https://example.com"}})
	if err != nil {
		t.Fatalf("CreateSite() error = %v", err)
	}
	app := New(cfg, st)
	app.ConfigPath = configPath
	handler := app.Handler()

	outside := httptest.NewRecorder()
	handler.ServeHTTP(outside, httptest.NewRequest(http.MethodGet, "/health/live", nil))
	if outside.Code != http.StatusNotFound {
		t.Fatalf("unprefixed health status = %d, want %d", outside.Code, http.StatusNotFound)
	}
	live := httptest.NewRecorder()
	handler.ServeHTTP(live, httptest.NewRequest(http.MethodGet, "/visitortrace/health/live", nil))
	if live.Code != http.StatusOK {
		t.Fatalf("prefixed health status = %d, body = %q", live.Code, live.Body.String())
	}

	login := httptest.NewRequest(http.MethodPost, "/visitortrace/admin/login", strings.NewReader(url.Values{"password": {"correct horse"}}.Encode()))
	login.Host = "stats.example.com"
	login.TLS = &tls.ConnectionState{}
	login.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	loggedIn := httptest.NewRecorder()
	handler.ServeHTTP(loggedIn, login)
	if loggedIn.Code != http.StatusSeeOther || loggedIn.Header().Get("Location") != "/visitortrace/admin" {
		t.Fatalf("subpath login = status %d location %q", loggedIn.Code, loggedIn.Header().Get("Location"))
	}
	cookies := loggedIn.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Path != "/visitortrace/" {
		t.Fatalf("subpath login cookie = %#v", cookies)
	}

	dashboard := httptest.NewRequest(http.MethodGet, "/visitortrace/admin", nil)
	dashboard.Host = "stats.example.com"
	dashboard.TLS = &tls.ConnectionState{}
	dashboard.AddCookie(cookies[0])
	dashboardResponse := httptest.NewRecorder()
	handler.ServeHTTP(dashboardResponse, dashboard)
	body := dashboardResponse.Body.String()
	if dashboardResponse.Code != http.StatusOK || !strings.Contains(body, `href="/visitortrace/admin/assets/style.css?v=`) || !strings.Contains(body, `href="/visitortrace/admin/sites"`) || !strings.Contains(body, `action="/visitortrace/admin/logout"`) {
		t.Fatalf("subpath dashboard = status %d, body = %q", dashboardResponse.Code, body)
	}
	csrfMatch := regexp.MustCompile(`name="csrf" value="([a-f0-9]{64})"`).FindStringSubmatch(body)
	if len(csrfMatch) != 2 {
		t.Fatal("subpath dashboard did not render CSRF")
	}

	sitePage := httptest.NewRequest(http.MethodGet, "/visitortrace/admin/sites/"+site.ID, nil)
	sitePage.Host = "stats.example.com"
	sitePage.TLS = &tls.ConnectionState{}
	sitePage.AddCookie(cookies[0])
	siteResponse := httptest.NewRecorder()
	handler.ServeHTTP(siteResponse, sitePage)
	siteBody := siteResponse.Body.String()
	if siteResponse.Code != http.StatusOK || !strings.Contains(siteBody, "https://stats.example.com/visitortrace/embed/widget.js") || !strings.Contains(siteBody, "https://stats.example.com/visitortrace/embed/widget.svg") || !strings.Contains(siteBody, `data-copy-target="combined-snippet"`) {
		t.Fatalf("subpath Site page = status %d, body = %q", siteResponse.Code, siteBody)
	}

	tracker := httptest.NewRecorder()
	handler.ServeHTTP(tracker, httptest.NewRequest(http.MethodGet, "/visitortrace/embed/tracker.js?site_id="+site.ID, nil))
	trackerBody := tracker.Body.String()
	if tracker.Code != http.StatusOK || !strings.Contains(trackerBody, `new URL("../", scriptURL)`) || strings.Contains(trackerBody, `new URL("/api/v1`) {
		t.Fatalf("subpath tracker = status %d, body = %q", tracker.Code, trackerBody)
	}
	frameRequest := httptest.NewRequest(http.MethodGet, "/visitortrace/embed/widget?site_id="+site.ID+"&lang=en", nil)
	frameResponse := httptest.NewRecorder()
	handler.ServeHTTP(frameResponse, frameRequest)
	if frameResponse.Code != http.StatusOK || !strings.Contains(frameResponse.Body.String(), `href="/visitortrace/public/`+site.ID+`/analytics"`) {
		t.Fatalf("subpath interactive widget = status %d body %q", frameResponse.Code, frameResponse.Body.String())
	}
	imageRequest := httptest.NewRequest(http.MethodGet, "/visitortrace/embed/widget.svg?site_id="+site.ID, nil)
	imageRequest.Header.Set("Referer", "https://example.com/")
	imageRequest.Header.Set("User-Agent", "Mozilla/5.0 Firefox/128.0")
	imageRequest.RemoteAddr = "192.0.2.23:1234"
	imageResponse := httptest.NewRecorder()
	handler.ServeHTTP(imageResponse, imageRequest)
	if imageResponse.Code != http.StatusOK || !strings.Contains(imageResponse.Body.String(), `<svg`) {
		t.Fatalf("subpath image widget = status %d body %q", imageResponse.Code, imageResponse.Body.String())
	}

	baseForm := url.Values{
		"csrf": {csrfMatch[1]}, "password": {"correct horse"}, "base_url": {"https://stats.example.com/visitortrace"},
	}
	baseRequest := httptest.NewRequest(http.MethodPost, "/visitortrace/admin/settings/service", strings.NewReader(baseForm.Encode()))
	baseRequest.Host = "stats.example.com"
	baseRequest.TLS = &tls.ConnectionState{}
	baseRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	baseRequest.AddCookie(cookies[0])
	baseResponse := httptest.NewRecorder()
	handler.ServeHTTP(baseResponse, baseRequest)
	if baseResponse.Code != http.StatusSeeOther || !strings.Contains(baseResponse.Header().Get("Location"), "/admin/settings/service?saved=no-change") {
		t.Fatalf("base URL update = status %d, body = %q", baseResponse.Code, baseResponse.Body.String())
	}
	loaded, err := config.Load(configPath)
	if err != nil || loaded.BaseURL != "https://stats.example.com/visitortrace" {
		t.Fatalf("saved BaseURL = %q, error = %v", loaded.BaseURL, err)
	}
}

func TestPublicMap(t *testing.T) {
	app, st, site := testServer(t)
	latitude := 30.5928
	longitude := 114.3055
	_, err := st.RecordPageview(context.Background(), store.PageviewObservation{
		SiteID:          site.ID,
		OccurredAt:      time.Date(2026, time.July, 21, 0, 0, 0, 0, time.UTC),
		Path:            "/",
		CountryCode:     "CN",
		RegionCode:      "HB",
		City:            "Wuhan",
		Latitude:        &latitude,
		Longitude:       &longitude,
		VisitorDigest:   bytes.Repeat([]byte{1}, 32),
		OriginalIP:      "192.0.2.1",
		OperatingSystem: "Linux",
		Browser:         "Firefox",
	})
	if err != nil {
		t.Fatalf("RecordPageview() error = %v", err)
	}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/sites/"+site.ID+"/map.svg?w=640&h=360&metric=uv", nil)
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("map status = %d, body = %q", response.Code, response.Body.String())
	}
	if response.Header().Get("Content-Type") != "image/svg+xml; charset=utf-8" || !strings.Contains(response.Body.String(), "<svg") || !strings.Contains(response.Body.String(), "Wuhan") {
		t.Fatal("map response is missing SVG content or marker data")
	}
	etag := response.Header().Get("ETag")
	if etag == "" {
		t.Fatal("map response is missing ETag")
	}
	conditional := httptest.NewRequest(http.MethodGet, "/api/v1/sites/"+site.ID+"/map.svg?w=640&h=360&metric=uv", nil)
	conditional.Header.Set("If-None-Match", etag)
	conditionalResponse := httptest.NewRecorder()
	app.Handler().ServeHTTP(conditionalResponse, conditional)
	if conditionalResponse.Code != http.StatusNotModified {
		t.Fatalf("conditional map status = %d, want %d", conditionalResponse.Code, http.StatusNotModified)
	}
}

func TestPublicMapShowsOneMarkerPerCityAcrossRegions(t *testing.T) {
	app, st, site := testServer(t)
	for index, region := range []string{"HB", ""} {
		latitude, longitude := 30.5928+float64(index)*0.01, 114.3055+float64(index)*0.01
		_, err := st.RecordPageview(context.Background(), store.PageviewObservation{
			SiteID: site.ID, OccurredAt: time.Now().UTC(), Hostname: "example.com", Path: "/",
			CountryCode: "CN", RegionCode: region, City: []string{"Wuhan", "武汉市"}[index],
			Latitude: &latitude, Longitude: &longitude,
			VisitorDigest: bytes.Repeat([]byte{1}, 32), OriginalIP: "192.0.2.1",
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/sites/"+site.ID+"/map.svg?w=640&h=360", nil)
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	body := response.Body.String()
	if response.Code != http.StatusOK || strings.Count(body, `data-city="Wuhan"`) != 1 || !strings.Contains(body, `data-pv="2" data-uv="1"`) {
		t.Fatalf("city map merge = status %d, marker count %d, expected city totals present %t", response.Code,
			strings.Count(body, `data-city="Wuhan"`), strings.Contains(body, `data-pv="2" data-uv="2"`))
	}
}

func TestPublicMapRejectsUnknownOption(t *testing.T) {
	app, _, site := testServer(t)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/sites/"+site.ID+"/map.svg?unknown=value", nil)
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("map status = %d, want %d", response.Code, http.StatusBadRequest)
	}
}

func TestAdminLoginAndDashboard(t *testing.T) {
	app, st, site := testAdminServer(t)
	login := httptest.NewRequest(http.MethodPost, "/admin/login", strings.NewReader(url.Values{"password": {"correct horse"}}.Encode()))
	login.Host = "127.0.0.1:8790"
	login.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	loggedIn := httptest.NewRecorder()
	app.Handler().ServeHTTP(loggedIn, login)
	if loggedIn.Code != http.StatusSeeOther {
		t.Fatalf("login status = %d, body = %q", loggedIn.Code, loggedIn.Body.String())
	}
	cookies := loggedIn.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != "visitortrace_admin" {
		t.Fatalf("login cookies = %#v", cookies)
	}
	dashboard := httptest.NewRequest(http.MethodGet, "/admin", nil)
	dashboard.Host = "127.0.0.1:8790"
	dashboard.AddCookie(cookies[0])
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, dashboard)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "管理总览") || !strings.Contains(response.Body.String(), `href="/admin/sites"`) {
		t.Fatalf("dashboard status = %d, body = %q", response.Code, response.Body.String())
	}
	sitesRequest := httptest.NewRequest(http.MethodGet, "/admin/sites", nil)
	sitesRequest.Host = "127.0.0.1:8790"
	sitesRequest.AddCookie(cookies[0])
	sitesResponse := httptest.NewRecorder()
	app.Handler().ServeHTTP(sitesResponse, sitesRequest)
	if sitesResponse.Code != http.StatusOK || !strings.Contains(sitesResponse.Body.String(), site.Name) || !strings.Contains(sitesResponse.Body.String(), `href="/admin/sites/new"`) || !strings.Contains(sitesResponse.Body.String(), `href="/admin/sites" aria-current="page"`) {
		t.Fatalf("Sites page status = %d, body = %q", sitesResponse.Code, sitesResponse.Body.String())
	}
	newSiteRequest := httptest.NewRequest(http.MethodGet, "/admin/sites/new", nil)
	newSiteRequest.Host = "127.0.0.1:8790"
	newSiteRequest.AddCookie(cookies[0])
	newSiteResponse := httptest.NewRecorder()
	app.Handler().ServeHTTP(newSiteResponse, newSiteRequest)
	if newSiteResponse.Code != http.StatusOK || !strings.Contains(newSiteResponse.Body.String(), `name="timezone" value="Asia/Shanghai" list="iana-timezones"`) || !strings.Contains(newSiteResponse.Body.String(), `<datalist id="iana-timezones">`) || !strings.Contains(newSiteResponse.Body.String(), `Intl.supportedValuesOf("timeZone")`) || !strings.Contains(newSiteResponse.Body.String(), `name="retention_mode" value="limited" checked`) || !strings.Contains(newSiteResponse.Body.String(), `data-retention-policy`) {
		t.Fatalf("new Site timezone selector = status %d, body = %q", newSiteResponse.Code, newSiteResponse.Body.String())
	}
	csrfMatch := regexp.MustCompile(`name="csrf" value="([a-f0-9]{64})"`).FindStringSubmatch(response.Body.String())
	if len(csrfMatch) != 2 {
		t.Fatal("dashboard did not render a CSRF token")
	}
	presetForm := url.Values{
		"csrf": {csrfMatch[1]}, "w": {"640"}, "h": {"320"}, "title": {"Preview"},
		"pv_label": {"PV"}, "uv_label": {"UV"}, "fs": {"12"}, "bg_color": {"#f2f3f3"},
		"land": {"#6f808f"}, "border": {"#ffffff"}, "text": {"#54606a"}, "marker": {"#e34949"},
		"metric": {"pv"}, "show_title": {"on"}, "show_pv": {"on"}, "bg_transparent": {"on"},
	}
	initialMap := httptest.NewRecorder()
	app.Handler().ServeHTTP(initialMap, httptest.NewRequest(http.MethodGet, "/api/v1/sites/"+site.ID+"/map.svg", nil))
	if initialMap.Code != http.StatusOK || !strings.Contains(initialMap.Body.String(), `width="300"`) {
		t.Fatalf("initial cached map = status %d body %q", initialMap.Code, initialMap.Body.String())
	}
	presetRequest := httptest.NewRequest(http.MethodPost, "/admin/sites/"+site.ID+"/preset", strings.NewReader(presetForm.Encode()))
	presetRequest.Host = "127.0.0.1:8790"
	presetRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	presetRequest.AddCookie(cookies[0])
	presetResponse := httptest.NewRecorder()
	app.Handler().ServeHTTP(presetResponse, presetRequest)
	if presetResponse.Code != http.StatusSeeOther || presetResponse.Header().Get("Location") != "/admin/sites/"+site.ID+"?saved=preset#preset" {
		t.Fatalf("preset update status = %d, body = %q", presetResponse.Code, presetResponse.Body.String())
	}
	updatedMap := httptest.NewRecorder()
	app.Handler().ServeHTTP(updatedMap, httptest.NewRequest(http.MethodGet, "/api/v1/sites/"+site.ID+"/map.svg", nil))
	if updatedMap.Code != http.StatusOK || !strings.Contains(updatedMap.Body.String(), `width="640"`) {
		t.Fatalf("invalidated map = status %d body %q", updatedMap.Code, updatedMap.Body.String())
	}
	settingsForm := url.Values{
		"csrf": {csrfMatch[1]}, "name": {site.Name}, "timezone": {site.Timezone},
		"origins": {"https://example.com"}, "dedup_window_days": {"1"}, "retention_days": {"30"}, "retention_mode": {"unlimited"},
		"accept_pageviews": {"on"}, "publish_public": {"on"},
	}
	settingsRequest := httptest.NewRequest(http.MethodPost, "/admin/sites/"+site.ID+"/settings", strings.NewReader(settingsForm.Encode()))
	settingsRequest.Host = "127.0.0.1:8790"
	settingsRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	settingsRequest.AddCookie(cookies[0])
	settingsResponse := httptest.NewRecorder()
	app.Handler().ServeHTTP(settingsResponse, settingsRequest)
	if settingsResponse.Code != http.StatusSeeOther || settingsResponse.Header().Get("Location") != "/admin/sites/"+site.ID+"?saved=settings#settings" {
		t.Fatalf("settings update status = %d, body = %q", settingsResponse.Code, settingsResponse.Body.String())
	}
	updatedSite, err := st.GetSite(context.Background(), site.ID)
	if err != nil || !updatedSite.RetentionUnlimited || updatedSite.RetentionDays != 30 {
		t.Fatalf("updated Site retention = %#v, %v", updatedSite, err)
	}
	previewRequest := httptest.NewRequest(http.MethodGet, "/admin/sites/"+site.ID+"/preset-preview.svg", nil)
	previewRequest.Host = "127.0.0.1:8790"
	previewRequest.AddCookie(cookies[0])
	previewResponse := httptest.NewRecorder()
	app.Handler().ServeHTTP(previewResponse, previewRequest)
	if previewResponse.Code != http.StatusOK || !strings.Contains(previewResponse.Body.String(), `width="640" height="320"`) || !strings.Contains(previewResponse.Body.String(), `fill="none"`) {
		t.Fatalf("admin preset preview = status %d body prefix %q", previewResponse.Code, previewResponse.Body.String()[:min(140, len(previewResponse.Body.String()))])
	}
	widgetPreviewRequest := httptest.NewRequest(http.MethodGet, "/admin/sites/"+site.ID+"/preset-preview?w=480&h=240&lang=en", nil)
	widgetPreviewRequest.Host = "127.0.0.1:8790"
	widgetPreviewRequest.AddCookie(cookies[0])
	widgetPreviewResponse := httptest.NewRecorder()
	app.Handler().ServeHTTP(widgetPreviewResponse, widgetPreviewRequest)
	widgetPreviewBody := widgetPreviewResponse.Body.String()
	if widgetPreviewResponse.Code != http.StatusOK || widgetPreviewResponse.Header().Get("Cache-Control") != "no-store" || !strings.Contains(widgetPreviewBody, `width="480" height="240"`) || !strings.Contains(widgetPreviewBody, `href="/public/`+site.ID+`/analytics"`) || strings.Contains(widgetPreviewBody, `href="/admin/sites/`+site.ID+`/analytics"`) || !strings.Contains(widgetPreviewBody, `id="widget-tooltip"`) || !strings.Contains(widgetPreviewBody, `root.addEventListener("pointerover"`) || !strings.Contains(widgetPreviewBody, `root.addEventListener("dragstart"`) || strings.Contains(widgetPreviewBody, `id="widget-map-controls"`) || strings.Contains(widgetPreviewBody, `addEventListener("wheel"`) || strings.Contains(widgetPreviewBody, `setPointerCapture`) {
		t.Fatalf("admin Interactive Widget preview = status %d headers %#v body %q", widgetPreviewResponse.Code, widgetPreviewResponse.Header(), widgetPreviewBody)
	}
	for index := 0; index < 22; index++ {
		if _, err := st.RecordPageview(context.Background(), store.PageviewObservation{
			SiteID: site.ID, OccurredAt: time.Now().UTC().Add(-time.Duration(index) * time.Minute), Path: fmt.Sprintf("/recent/%02d", index), VisitorDigest: bytes.Repeat([]byte{byte(index + 1)}, 32), OriginalIP: "192.0.2.10", OperatingSystem: "Linux", Browser: "Firefox",
		}); err != nil {
			t.Fatalf("seed recent record %d: %v", index, err)
		}
	}
	sitePage := httptest.NewRequest(http.MethodGet, "/admin/sites/"+site.ID, nil)
	sitePage.Host = "127.0.0.1:8790"
	sitePage.AddCookie(cookies[0])
	sitePageResponse := httptest.NewRecorder()
	app.Handler().ServeHTTP(sitePageResponse, sitePage)
	if sitePageResponse.Code != http.StatusOK || !strings.Contains(sitePageResponse.Body.String(), "地图预设") || !strings.Contains(sitePageResponse.Body.String(), "http://127.0.0.1:8790/embed/widget.js") || !strings.Contains(sitePageResponse.Body.String(), "http://127.0.0.1:8790/embed/widget.svg") || !strings.Contains(sitePageResponse.Body.String(), "http://127.0.0.1:8790/embed/map.js") || !strings.Contains(sitePageResponse.Body.String(), `id="image-widget-snippet"`) || !strings.Contains(sitePageResponse.Body.String(), `data-auto-dimension="width"`) || !strings.Contains(sitePageResponse.Body.String(), `data-auto-dimension="height"`) || !strings.Contains(sitePageResponse.Body.String(), `data-map-aspect="2.4"`) || !strings.Contains(sitePageResponse.Body.String(), `name="bg_transparent"`) || !strings.Contains(sitePageResponse.Body.String(), `id="map-control-snippet"`) || !strings.Contains(sitePageResponse.Body.String(), `id="tracker-snippet"`) || !strings.Contains(sitePageResponse.Body.String(), `class="site-settings-group"`) || !strings.Contains(sitePageResponse.Body.String(), `class="settings-jump site-section-nav"`) || !strings.Contains(sitePageResponse.Body.String(), `name="timezone" value="Asia/Shanghai" list="iana-timezones"`) || !strings.Contains(sitePageResponse.Body.String(), `id="preset-widget-preview"`) || !strings.Contains(sitePageResponse.Body.String(), `id="preset-image-preview"`) || !strings.Contains(sitePageResponse.Body.String(), `class="preview-surface is-widget"`) || !strings.Contains(sitePageResponse.Body.String(), `data-preview-mode="widget"`) || !strings.Contains(sitePageResponse.Body.String(), `data-map-controls`) || !strings.Contains(sitePageResponse.Body.String(), "交互式地图 &#43; 采集") || !strings.Contains(sitePageResponse.Body.String(), "图片地图 &#43; 采集") || !strings.Contains(sitePageResponse.Body.String(), "仅采集") || !strings.Contains(sitePageResponse.Body.String(), "仅显示交互式地图") || !strings.Contains(sitePageResponse.Body.String(), `class="table-wrap site-recent-records"`) || !strings.Contains(sitePageResponse.Body.String(), `/admin/records?site_id=`+site.ID) || !strings.Contains(sitePageResponse.Body.String(), `name="retention_mode" value="unlimited" checked`) || !strings.Contains(sitePageResponse.Body.String(), `<strong>无限</strong>`) || !strings.Contains(sitePageResponse.Body.String(), `data-url-override-help`) || !strings.Contains(sitePageResponse.Body.String(), `id="url-override-panel"`) || !strings.Contains(sitePageResponse.Body.String(), "可覆写的地图参数") || !strings.Contains(sitePageResponse.Body.String(), "范围分别为 160–1200 与 90–800") || !strings.Contains(sitePageResponse.Body.String(), "updateOverrideExample") || !strings.Contains(sitePageResponse.Body.String(), `aria-live="polite"`) {
		t.Fatalf("admin Site page = status %d, body = %q", sitePageResponse.Code, sitePageResponse.Body.String())
	}
	if count := strings.Count(sitePageResponse.Body.String(), `class="copy-control copy-button"`); count != 5 {
		t.Fatalf("admin Site page copy controls = %d, want 5", count)
	}
	if !strings.Contains(sitePageResponse.Body.String(), `data-mode="navigation"`) {
		t.Fatal("missing SPA integration snippet")
	}
	if body := sitePageResponse.Body.String(); !strings.Contains(body, `data-reset-preset`) || !strings.Contains(body, "恢复默认") || !strings.Contains(body, `data-default-preset=`) || !strings.Contains(body, "function restoreDefaults()") {
		t.Fatalf("admin Site page lacks unsaved Map Preset reset control: %q", body)
	}
	if count := strings.Count(sitePageResponse.Body.String(), `class="recent-page"`); count != 20 {
		t.Fatalf("admin Site recent records = %d, want 20", count)
	}
	if body := sitePageResponse.Body.String(); !strings.Contains(body, "/recent/00") || !strings.Contains(body, "/recent/19") || strings.Contains(body, "/recent/20") {
		t.Fatal("expected the 20 newest records in the Site preview")
	}
	if body := sitePageResponse.Body.String(); strings.Contains(body, `name="site_id"`) || strings.Contains(body, `class="endpoint-field"`) || strings.Contains(body, "Visitor Digest") || !strings.Contains(body, `id="preset-image-preview" data-preview-base="/admin/sites/`+site.ID+`/preset-preview.svg" width="640" height="320"`) || !strings.Contains(body, `imagePreview.style.width = width + "px"`) {
		t.Fatalf("admin Site page retained Site ID confirmation or lacks fixed-size Image fallback: %q", body)
	}
	if _, err := st.DB.Exec(`UPDATE sites SET first_pageview_at = ? WHERE id = ?`, time.Now().UTC().Format(time.RFC3339Nano), site.ID); err != nil {
		t.Fatalf("lock Site timezone fixture: %v", err)
	}
	lockedSiteRequest := httptest.NewRequest(http.MethodGet, "/admin/sites/"+site.ID, nil)
	lockedSiteRequest.Host = "127.0.0.1:8790"
	lockedSiteRequest.AddCookie(cookies[0])
	lockedSiteResponse := httptest.NewRecorder()
	app.Handler().ServeHTTP(lockedSiteResponse, lockedSiteRequest)
	if lockedSiteResponse.Code != http.StatusOK || !strings.Contains(lockedSiteResponse.Body.String(), `readonly required`) || !strings.Contains(lockedSiteResponse.Body.String(), "统计时区已锁定") {
		t.Fatalf("locked Site timezone selector = status %d, body = %q", lockedSiteResponse.Code, lockedSiteResponse.Body.String())
	}
}

func TestAdminPasswordChangeRevokesSession(t *testing.T) {
	app, st, _ := testAdminServer(t)
	cookie, csrf := loginAdmin(t, app)
	form := url.Values{
		"csrf": {csrf}, "current_password": {"correct horse"},
		"new_password": {"new password"}, "confirm_password": {"new password"},
	}
	request := httptest.NewRequest(http.MethodPost, "/admin/settings/password", strings.NewReader(form.Encode()))
	request.Host = "127.0.0.1:8790"
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/admin/login?changed=1" {
		t.Fatalf("password change = status %d location %q body %q", response.Code, response.Header().Get("Location"), response.Body.String())
	}
	hash, err := st.AdministratorPasswordHash(context.Background())
	if err != nil || !password.Verify([]byte("new password"), hash) {
		t.Fatalf("new password was not stored: %v", err)
	}
	dashboard := httptest.NewRequest(http.MethodGet, "/admin", nil)
	dashboard.Host = "127.0.0.1:8790"
	dashboard.AddCookie(cookie)
	dashboardResponse := httptest.NewRecorder()
	app.Handler().ServeHTTP(dashboardResponse, dashboard)
	if dashboardResponse.Code != http.StatusSeeOther {
		t.Fatalf("revoked session status = %d", dashboardResponse.Code)
	}
}

func TestAdminSiteResetAndDelete(t *testing.T) {
	app, st, site := testAdminServer(t)
	cookie, csrf := loginAdmin(t, app)
	if _, err := st.RecordPageview(context.Background(), store.PageviewObservation{
		SiteID: site.ID, Path: "/", VisitorDigest: bytes.Repeat([]byte{9}, 32), OriginalIP: "192.0.2.9", OperatingSystem: "Linux", Browser: "Firefox",
	}); err != nil {
		t.Fatal(err)
	}
	post := func(path string, extra url.Values) *httptest.ResponseRecorder {
		t.Helper()
		form := url.Values{"csrf": {csrf}, "password": {"correct horse"}}
		for key, values := range extra {
			form[key] = values
		}
		request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
		request.Host = "127.0.0.1:8790"
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		request.AddCookie(cookie)
		response := httptest.NewRecorder()
		app.Handler().ServeHTTP(response, request)
		return response
	}
	reset := post("/admin/sites/"+site.ID+"/reset", url.Values{"confirm_site_name": {site.Name}})
	if reset.Code != http.StatusSeeOther || reset.Header().Get("Location") != "/admin/sites/"+site.ID+"?saved=reset#danger" {
		t.Fatalf("reset = status %d location %q", reset.Code, reset.Header().Get("Location"))
	}
	resetSite, err := st.GetSite(context.Background(), site.ID)
	if err != nil || resetSite.AcceptPageviews || resetSite.PublishPublic {
		t.Fatalf("reset Site = %#v, %v", resetSite, err)
	}
	deleted := post("/admin/sites/"+site.ID+"/delete", url.Values{"confirm_site_name": {site.Name}})
	if deleted.Code != http.StatusSeeOther || deleted.Header().Get("Location") != "/admin/sites?saved=deleted" {
		t.Fatalf("delete = status %d location %q", deleted.Code, deleted.Header().Get("Location"))
	}
	if _, err := st.GetSite(context.Background(), site.ID); err == nil {
		t.Fatal("Site remained after Admin deletion")
	}
}

func TestAdminRecordFilteringAndCSVExports(t *testing.T) {
	app, st, site := testAdminServer(t)
	cookie, _ := loginAdmin(t, app)
	_, err := st.RecordPageview(context.Background(), store.PageviewObservation{
		SiteID: site.ID, OccurredAt: time.Date(2026, time.July, 22, 8, 0, 0, 0, time.UTC), Path: "/records",
		CountryCode: "CN", RegionCode: "HB", City: "Wuhan", VisitorDigest: bytes.Repeat([]byte{6}, 32),
		OriginalIP: "203.0.113.6", OperatingSystem: "Linux", Browser: "Firefox", CollectionMethod: store.CollectionMethodImage,
	})
	if err != nil {
		t.Fatal(err)
	}
	get := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.Host = "127.0.0.1:8790"
		request.AddCookie(cookie)
		response := httptest.NewRecorder()
		app.Handler().ServeHTTP(response, request)
		return response
	}
	page := get("/admin/records?site_id=" + site.ID + "&method=image&ip=203.0.113.6")
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "203.0.113.6") || !strings.Contains(page.Body.String(), "/records") || !strings.Contains(page.Body.String(), "导出当前筛选 CSV") || !strings.Contains(page.Body.String(), `class="method-badge image"`) {
		t.Fatalf("record page = status %d body %q", page.Code, page.Body.String())
	}
	recordCSV := get("/admin/records.csv?site_id=" + site.ID + "&method=image&ip=203.0.113.6")
	if recordCSV.Code != http.StatusOK || recordCSV.Header().Get("Content-Type") != "text/csv; charset=utf-8" || !strings.Contains(recordCSV.Body.String(), "occurred_at_site_time") || !strings.Contains(recordCSV.Body.String(), "collection_method") || !strings.Contains(recordCSV.Body.String(), "203.0.113.6") || !strings.Contains(recordCSV.Body.String(), ",image\n") {
		t.Fatalf("record CSV = status %d body %q", recordCSV.Code, recordCSV.Body.String())
	}
	aggregateCSV := get("/admin/aggregates.csv?site_id=" + site.ID + "&dimension=overall&start=2026-07-22&end=2026-07-22")
	if aggregateCSV.Code != http.StatusOK || !strings.Contains(aggregateCSV.Body.String(), "dimension_kind") || !strings.Contains(aggregateCSV.Body.String(), "overall") {
		t.Fatalf("Aggregate CSV = status %d body %q", aggregateCSV.Code, aggregateCSV.Body.String())
	}
	invalid := get("/admin/records?digest=not-a-digest")
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("invalid filter status = %d", invalid.Code)
	}
	invalidMethod := get("/admin/records?method=pixel")
	if invalidMethod.Code != http.StatusBadRequest {
		t.Fatalf("invalid collection method status = %d", invalidMethod.Code)
	}
}

func TestRecordCursorRejectsChangedFilters(t *testing.T) {
	record := store.PageviewRecord{ID: 12, OccurredAt: time.Date(2026, time.July, 22, 8, 0, 0, 0, time.UTC)}
	first := store.PageviewFilters{SiteID: "one"}
	second := store.PageviewFilters{SiteID: "two"}
	token := encodeRecordCursor(record, recordFilterFingerprint(first, 100))
	if _, err := decodeRecordCursor(token, recordFilterFingerprint(second, 100)); err == nil {
		t.Fatal("cursor was accepted with changed filters")
	}
}

func TestAdminOperationalActions(t *testing.T) {
	app, st, _ := testAdminServer(t)
	cookie, csrf := loginAdmin(t, app)
	post := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		form := url.Values{"csrf": {csrf}}
		request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
		request.Host = "127.0.0.1:8790"
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		request.AddCookie(cookie)
		response := httptest.NewRecorder()
		app.Handler().ServeHTTP(response, request)
		return response
	}
	backupResponse := post("/admin/operations/backup")
	if backupResponse.Code != http.StatusSeeOther || backupResponse.Header().Get("Location") != "/admin?saved=backup" {
		t.Fatalf("backup action = status %d location %q body %q", backupResponse.Code, backupResponse.Header().Get("Location"), backupResponse.Body.String())
	}
	archives, err := filepath.Glob(filepath.Join(app.Config.BackupDir, "*.vtbackup"))
	if err != nil || len(archives) != 1 {
		t.Fatalf("backup archives = %#v, %v", archives, err)
	}
	cleanupResponse := post("/admin/operations/cleanup")
	if cleanupResponse.Code != http.StatusSeeOther || cleanupResponse.Header().Get("Location") != "/admin?saved=cleanup" {
		t.Fatalf("cleanup action = status %d location %q", cleanupResponse.Code, cleanupResponse.Header().Get("Location"))
	}
	statuses, err := st.OperationStatuses(context.Background())
	if err != nil || len(statuses) < 2 {
		t.Fatalf("operation statuses = %#v, %v", statuses, err)
	}
	dashboard := httptest.NewRequest(http.MethodGet, "/admin", nil)
	dashboard.Host = "127.0.0.1:8790"
	dashboard.AddCookie(cookie)
	dashboardResponse := httptest.NewRecorder()
	app.Handler().ServeHTTP(dashboardResponse, dashboard)
	if dashboardResponse.Code != http.StatusOK || !strings.Contains(dashboardResponse.Body.String(), "运行状态") || !strings.Contains(dashboardResponse.Body.String(), "visitortrace-") || strings.Contains(dashboardResponse.Body.String(), `action="/admin/operations/restore"`) {
		t.Fatalf("operations dashboard = status %d body %q", dashboardResponse.Code, dashboardResponse.Body.String())
	}
	settingsRequest := httptest.NewRequest(http.MethodGet, "/admin/settings/maintenance", nil)
	settingsRequest.Host = "127.0.0.1:8790"
	settingsRequest.AddCookie(cookie)
	settingsResponse := httptest.NewRecorder()
	app.Handler().ServeHTTP(settingsResponse, settingsRequest)
	if settingsResponse.Code != http.StatusOK || !strings.Contains(settingsResponse.Body.String(), `id="backup"`) || !strings.Contains(settingsResponse.Body.String(), `action="/admin/operations/restore"`) || !strings.Contains(settingsResponse.Body.String(), "恢复备份") {
		t.Fatalf("settings backup restore section = status %d body %q", settingsResponse.Code, settingsResponse.Body.String())
	}
	restoreForm := url.Values{"csrf": {csrf}, "backup": {filepath.Base(archives[0])}, "confirm_backup": {filepath.Base(archives[0])}, "password": {"correct horse"}}
	restoreRequest := httptest.NewRequest(http.MethodPost, "/admin/operations/restore", strings.NewReader(restoreForm.Encode()))
	restoreRequest.Host = "127.0.0.1:8790"
	restoreRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	restoreRequest.AddCookie(cookie)
	restoreResponse := httptest.NewRecorder()
	app.Handler().ServeHTTP(restoreResponse, restoreRequest)
	if restoreResponse.Code != http.StatusOK || !strings.Contains(restoreResponse.Body.String(), "正在恢复备份") || !strings.Contains(restoreResponse.Body.String(), filepath.Base(archives[0])) {
		t.Fatalf("restore action = status %d body %q", restoreResponse.Code, restoreResponse.Body.String())
	}
	if _, err := os.Stat(filepath.Join(app.Config.DataDir, ".restore-pending.json")); err != nil {
		t.Fatalf("pending restore state: %v", err)
	}
	select {
	case <-app.RestartRequested():
	case <-time.After(2 * time.Second):
		t.Fatal("restore action did not request a restart")
	}
}

func TestAdminSelfUpdateRequiresEmbeddedKey(t *testing.T) {
	app, _, _ := testAdminServer(t)
	cookie, csrf := loginAdmin(t, app)
	settings := httptest.NewRequest(http.MethodGet, "/admin/settings/maintenance", nil)
	settings.Host = "127.0.0.1:8790"
	settings.AddCookie(cookie)
	settingsResponse := httptest.NewRecorder()
	app.Handler().ServeHTTP(settingsResponse, settings)
	if settingsResponse.Code != http.StatusOK || !strings.Contains(settingsResponse.Body.String(), "版本更新") || !strings.Contains(settingsResponse.Body.String(), "本地文件更新") || !strings.Contains(settingsResponse.Body.String(), `action="/admin/settings/update/local"`) || !strings.Contains(settingsResponse.Body.String(), `enctype="multipart/form-data"`) || !strings.Contains(settingsResponse.Body.String(), "未配置") || !strings.Contains(settingsResponse.Body.String(), "disabled") {
		t.Fatalf("settings update section = status %d body %q", settingsResponse.Code, settingsResponse.Body.String())
	}
	form := url.Values{"csrf": {csrf}, "password": {"correct horse"}}
	request := httptest.NewRequest(http.MethodPost, "/admin/settings/update", strings.NewReader(form.Encode()))
	request.Host = "127.0.0.1:8790"
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusSeeOther || !strings.Contains(response.Header().Get("Location"), "error=") {
		t.Fatalf("self-update without key = status %d location %q", response.Code, response.Header().Get("Location"))
	}

	var upload bytes.Buffer
	writer := multipart.NewWriter(&upload)
	if err := writer.WriteField("csrf", csrf); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("password", "correct horse"); err != nil {
		t.Fatal(err)
	}
	manifestPart, err := writer.CreateFormFile("manifest", "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = manifestPart.Write([]byte(`{}`))
	binaryPart, err := writer.CreateFormFile("binary", "visitortrace-test")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = binaryPart.Write([]byte("candidate"))
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	localRequest := httptest.NewRequest(http.MethodPost, "/admin/settings/update/local", &upload)
	localRequest.Host = "127.0.0.1:8790"
	localRequest.Header.Set("Content-Type", writer.FormDataContentType())
	localRequest.AddCookie(cookie)
	localResponse := httptest.NewRecorder()
	app.Handler().ServeHTTP(localResponse, localRequest)
	if localResponse.Code != http.StatusSeeOther || !strings.Contains(localResponse.Header().Get("Location"), "error=") || !strings.Contains(localResponse.Header().Get("Location"), "#self-update") {
		t.Fatalf("local self-update without key = status %d location %q", localResponse.Code, localResponse.Header().Get("Location"))
	}
}

func TestAdminGeoIPSettingsDoNotRenderSavedSecrets(t *testing.T) {
	app, st, _ := testAdminServer(t)
	now := time.Now().UTC()
	if err := st.StartOperation(context.Background(), "geoip_update", now.Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := st.FinishOperation(context.Background(), "geoip_update", now, true, "provider=maxmind updated=1"); err != nil {
		t.Fatal(err)
	}
	app.Config.GeoIPProvider = "maxmind"
	app.Config.GeoIPUpdateURL = ""
	app.Config.MaxMindAccountID = "account-secret"
	app.Config.MaxMindLicenseKey = "license-secret"
	app.Config.IP2LocationToken = "token-secret"
	if err := config.Save(app.ConfigPath, app.Config); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	loaded, err := config.Load(app.ConfigPath)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	app.Config = loaded
	cookie, _ := loginAdmin(t, app)
	request := httptest.NewRequest(http.MethodGet, "/admin/settings/geoip", nil)
	request.Host = "127.0.0.1:8790"
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	body := response.Body.String()
	if response.Code != http.StatusOK || !strings.Contains(body, `action="/admin/settings/geoip/configuration"`) || !strings.Contains(body, `name="geoip_provider"`) || !strings.Contains(body, `value="maxmind"`) || !strings.Contains(body, `data-backup-list`) || !strings.Contains(body, `data-add-backup`) || !strings.Contains(body, `name="geoip_update"`) || !strings.Contains(body, `class="settings-jump"`) || !strings.Contains(body, `class="geoip-dataset-summary"`) || !strings.Contains(body, "provider=maxmind updated=1") || !strings.Contains(body, "保存 GeoIP 设置") || !strings.Contains(body, "</html>") {
		t.Fatalf("GeoIP settings = status %d body %q", response.Code, body)
	}
	for _, secret := range []string{"account-secret", "license-secret", "token-secret"} {
		if strings.Contains(body, secret) {
			t.Fatalf("GeoIP settings rendered saved secret %q", secret)
		}
	}
}

func TestRenderPageDoesNotSendPartialHTMLOnTemplateError(t *testing.T) {
	app, _, _ := testAdminServer(t)
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/admin/settings", nil)
	app.renderPage(response, request, "settings", pageLayout{Lang: "zh-CN"})
	if response.Code != http.StatusInternalServerError || strings.Contains(response.Body.String(), "<html") {
		t.Fatalf("template failure = status %d body %q", response.Code, response.Body.String())
	}
}

func TestAdminSiteGeoIPRefreshRequiresAvailableDatabase(t *testing.T) {
	app, _, site := testAdminServer(t)
	cookie, csrf := loginAdmin(t, app)

	pageRequest := httptest.NewRequest(http.MethodGet, "/admin/sites/"+site.ID, nil)
	pageRequest.Host = "127.0.0.1:8790"
	pageRequest.AddCookie(cookie)
	pageResponse := httptest.NewRecorder()
	app.Handler().ServeHTTP(pageResponse, pageRequest)
	pageBody := pageResponse.Body.String()
	if pageResponse.Code != http.StatusOK || !strings.Contains(pageBody, "/records/geoip") || !strings.Contains(pageBody, "刷新地理信息") || !strings.Contains(pageBody, "disabled") {
		t.Fatalf("Site GeoIP refresh control = status %d body %q", pageResponse.Code, pageBody)
	}

	form := url.Values{"csrf": {csrf}}
	request := httptest.NewRequest(http.MethodPost, "/admin/sites/"+site.ID+"/records/geoip", strings.NewReader(form.Encode()))
	request.Host = "127.0.0.1:8790"
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusSeeOther || !strings.Contains(response.Header().Get("Location"), "error=") || !strings.HasSuffix(response.Header().Get("Location"), "#records") {
		t.Fatalf("unavailable GeoIP refresh = status %d location %q", response.Code, response.Header().Get("Location"))
	}
}

func TestAdminSiteGeoIPRefreshReturnsImmediatelyAndReportsProgress(t *testing.T) {
	app, st, site := testAdminServer(t)
	cookie, csrf := loginAdmin(t, app)
	_, err := st.RecordPageview(context.Background(), store.PageviewObservation{
		SiteID: site.ID, Hostname: "example.com", Path: "/", OriginalIP: "8.8.8.8",
		VisitorDigest: bytes.Repeat([]byte{1}, 32), CountryCode: "US", City: "Old city",
	})
	if err != nil {
		t.Fatal(err)
	}
	lookup := blockingGeoIPLookup{entered: make(chan struct{}, 1), release: make(chan struct{})}
	app.geoSingleOnline = lookup
	form := url.Values{"csrf": {csrf}}
	request := httptest.NewRequest(http.MethodPost, "/admin/sites/"+site.ID+"/records/geoip", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusSeeOther || !strings.HasSuffix(response.Header().Get("Location"), "#records") {
		t.Fatalf("refresh start = %d, %q", response.Code, response.Header().Get("Location"))
	}
	select {
	case <-lookup.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("GeoIP lookup did not start")
	}
	pageRequest := httptest.NewRequest(http.MethodGet, "/admin/sites/"+site.ID, nil)
	pageRequest.AddCookie(cookie)
	pageResponse := httptest.NewRecorder()
	app.Handler().ServeHTTP(pageResponse, pageRequest)
	if pageResponse.Code != http.StatusOK || !strings.Contains(pageResponse.Body.String(), "data-record-geoip-progress") || !strings.Contains(pageResponse.Body.String(), "<progress") {
		t.Fatalf("running refresh page = %d, progress visible = %t", pageResponse.Code, strings.Contains(pageResponse.Body.String(), "data-record-geoip-progress"))
	}
	statusPath := "/admin/sites/" + site.ID + "/records/geoip/status"
	unauthorized := httptest.NewRecorder()
	app.Handler().ServeHTTP(unauthorized, httptest.NewRequest(http.MethodGet, statusPath, nil))
	if unauthorized.Code != http.StatusSeeOther {
		t.Fatalf("unauthorized refresh status = %d", unauthorized.Code)
	}
	readStatus := func() recordGeoIPTask {
		t.Helper()
		statusRequest := httptest.NewRequest(http.MethodGet, statusPath, nil)
		statusRequest.AddCookie(cookie)
		statusResponse := httptest.NewRecorder()
		app.Handler().ServeHTTP(statusResponse, statusRequest)
		if statusResponse.Code != http.StatusOK {
			t.Fatalf("refresh status = %d", statusResponse.Code)
		}
		var task recordGeoIPTask
		if err := json.Unmarshal(statusResponse.Body.Bytes(), &task); err != nil {
			t.Fatal(err)
		}
		return task
	}
	if status := readStatus(); status.State != "running" || status.Progress.Stage != "locating" || status.Progress.Total != 1 {
		t.Fatalf("running refresh = %#v", status)
	}
	close(lookup.release)
	deadline := time.After(3 * time.Second)
	for {
		status := readStatus()
		if status.State == "success" {
			if status.Result.Processed != 1 || !strings.Contains(status.Redirect, "saved=record-geoip") {
				t.Fatalf("completed refresh = %#v", status)
			}
			break
		}
		if status.State == "failed" {
			t.Fatalf("refresh failed: %s", status.Error)
		}
		select {
		case <-deadline:
			t.Fatal("refresh did not complete")
		case <-time.After(10 * time.Millisecond):
		}
	}
	page, err := st.PageviewRecords(context.Background(), store.PageviewFilters{SiteID: site.ID}, nil, "older", 10)
	if err != nil || len(page.Records) != 1 || page.Records[0].City != "Hong Kong" {
		t.Fatalf("refreshed record = %#v, %v", page.Records, err)
	}
}

func TestRecordGeoIPFlash(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/admin/sites/example?saved=record-geoip&processed=9&changed=7&located=6&unmatched=3&invalid=2&dates=4", nil)
	message := recordGeoIPFlash(request, "en")
	for _, value := range []string{"Processed 9", "7 changed", "6 located", "3 unmatched", "2 invalid", "4 dates"} {
		if !strings.Contains(message, value) {
			t.Fatalf("record GeoIP flash %q does not contain %q", message, value)
		}
	}
}

func TestAdminGeoIPSettingsCanClearPartialMaxMindCredentials(t *testing.T) {
	t.Skip("old credential UI removed; preset selector replaces it")
	app, _, _ := testAdminServer(t)
	app.Config.MaxMindAccountID = "partial-account"
	if err := config.Save(app.ConfigPath, app.Config); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	loaded, err := config.Load(app.ConfigPath)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	app.Config = loaded
	cookie, _ := loginAdmin(t, app)
	request := httptest.NewRequest(http.MethodGet, "/admin/settings", nil)
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	body := response.Body.String()
	if response.Code != http.StatusOK || !strings.Contains(body, `name="clear_maxmind_credentials"`) || !strings.Contains(body, "配置不完整") {
		t.Fatalf("partial MaxMind credentials = status %d body %q", response.Code, body)
	}
	if strings.Contains(body, "partial-account") {
		t.Fatal("partial MaxMind account ID was rendered")
	}
}

func TestAdminSavesGeoIPConfigurationWithoutRestart(t *testing.T) {
	app, _, _ := testAdminServer(t)
	app.Config.IP2LocationToken = "retained-token"
	if err := config.Save(app.ConfigPath, app.Config); err != nil {
		t.Fatal(err)
	}
	cookie, csrf := loginAdmin(t, app)
	form := url.Values{
		"csrf": {csrf}, "password": {"correct horse"},
		"geoip_provider": {"maxmind"}, "geoip_basic_provider": {"maxmind"}, "geoip_update": {"automatic"},
		"maxmind_account_id": {"123456"}, "maxmind_license_key": {"license-key"},
	}
	request := httptest.NewRequest(http.MethodPost, "/admin/settings/geoip/configuration", strings.NewReader(form.Encode()))
	request.Host = "127.0.0.1:8790"
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusSeeOther || !strings.Contains(response.Header().Get("Location"), "saved=geoip-settings") {
		t.Fatalf("configuration save = status %d body %q", response.Code, response.Body.String())
	}
	loaded, err := config.Load(app.ConfigPath)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if loaded.GeoIPProvider != "maxmind" || loaded.GeoIPUpdate != "automatic" || loaded.MaxMindAccountID != "123456" || loaded.MaxMindLicenseKey != "license-key" || loaded.IP2LocationToken != "retained-token" || !strings.Contains(loaded.GeoIPUpdateURL, "maxmind.com") {
		t.Fatalf("saved GeoIP config = %#v", loaded)
	}
	select {
	case <-app.RestartRequested():
		t.Fatal("configuration save unexpectedly requested a restart")
	default:
	}
	if !app.settingsRestartPending() {
		t.Fatal("saved GeoIP configuration should require restart")
	}
}

func TestSettingsRestartNoticePersistsUntilManualRestart(t *testing.T) {
	app, st, _ := testAdminServer(t)
	cookie, csrf := loginAdmin(t, app)
	handler := app.Handler()
	post := func(path string, values url.Values) *httptest.ResponseRecorder {
		values.Set("csrf", csrf)
		values.Set("password", "correct horse")
		request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(values.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		request.AddCookie(cookie)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	get := func(path string) string {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.AddCookie(cookie)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("GET %s = %d", path, response.Code)
		}
		return response.Body.String()
	}
	if strings.Contains(get("/admin"), `class="restart-toast"`) {
		t.Fatal("unexpected initial restart notice")
	}
	for _, section := range []string{"", "/service", "/geoip", "/security"} {
		if strings.Contains(get("/admin/settings"+section), `action="/admin/settings/restart"`) {
			t.Fatalf("restart control duplicated in settings section %q", section)
		}
	}
	if strings.Count(get("/admin/settings/maintenance"), `action="/admin/settings/restart"`) != 1 {
		t.Fatal("maintenance should have one restart control")
	}
	if response := post("/admin/settings/service", url.Values{"base_url": {"https://stats.example.com"}}); response.Code != http.StatusSeeOther {
		t.Fatalf("host save = %d", response.Code)
	}
	if app.settingsRestartPending() || app.externalBaseURL(httptest.NewRequest(http.MethodGet, "/admin", nil)) != "https://stats.example.com" {
		t.Fatal("same-path host change should apply immediately")
	}
	if response := post("/admin/settings/service", url.Values{"base_url": {"https://stats.example.com"}}); response.Code != http.StatusSeeOther || !strings.Contains(response.Header().Get("Location"), "saved=no-change") {
		t.Fatalf("no-op save = %d %s", response.Code, response.Header().Get("Location"))
	}
	if response := post("/admin/settings/service", url.Values{"base_url": {"https://stats.example.com/visitortrace"}}); response.Code != http.StatusSeeOther {
		t.Fatalf("path save = %d", response.Code)
	}
	if !app.settingsRestartPending() || !strings.Contains(get("/admin"), `href="/admin/settings/maintenance#restart"`) || !strings.Contains(get("/admin/settings/maintenance"), `action="/admin/settings/restart"`) {
		t.Fatal("restart reminder did not persist across Admin pages")
	}
	select {
	case <-app.RestartRequested():
		t.Fatal("save restarted the server")
	default:
	}
	saved, err := config.Load(app.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	fresh := New(saved, st)
	fresh.ConfigPath = app.ConfigPath
	if fresh.settingsRestartPending() {
		t.Fatal("notice should clear after a new process loads saved settings")
	}
	invalid := httptest.NewRequest(http.MethodPost, "/admin/settings/restart", strings.NewReader("csrf=invalid"))
	invalid.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	invalid.AddCookie(cookie)
	denied := httptest.NewRecorder()
	handler.ServeHTTP(denied, invalid)
	if denied.Code != http.StatusForbidden {
		t.Fatalf("invalid restart CSRF = %d", denied.Code)
	}
	select {
	case <-app.RestartRequested():
		t.Fatal("invalid restart request stopped the server")
	default:
	}
	response := post("/admin/settings/restart", url.Values{})
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "正在重启") ||
		!strings.Contains(response.Body.String(), `href="https://stats.example.com/visitortrace/admin/settings"`) {
		t.Fatalf("manual restart = %d: %s", response.Code, response.Body.String())
	}
	select {
	case <-app.RestartRequested():
	case <-time.After(2 * time.Second):
		t.Fatal("manual restart was not requested")
	}
}

func TestSelfUpdateRestartUsesSavedBaseURL(t *testing.T) {
	app, _, _ := testAdminServer(t)
	app.Config.BaseURL = "https://stats.example.com/visitortrace"
	if err := config.Save(app.ConfigPath, app.Config); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	cookie, _ := loginAdmin(t, app)
	request := httptest.NewRequest(http.MethodGet, "https://127.0.0.1:8790/admin/settings/maintenance", nil)
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	session, ok := app.requireAdmin(response, request)
	if !ok {
		t.Fatalf("requireAdmin = %d: %s", response.Code, response.Body.String())
	}
	app.finishSelfUpdate(response, request, session, selfupdate.PrepareResult{Version: "0.4.5"})
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `href="https://stats.example.com/visitortrace/admin"`) {
		t.Fatalf("update restart = %d: %s", response.Code, response.Body.String())
	}
	select {
	case <-app.RestartRequested():
	case <-time.After(2 * time.Second):
		t.Fatal("update restart was not requested")
	}
}

func TestManualGeoIPSourceSaveTakesEffectWithoutRestart(t *testing.T) {
	app, _, _ := testAdminServer(t)
	app.Config.GeoIPUpdate = "disabled"
	if err := config.Save(app.ConfigPath, app.Config); err != nil {
		t.Fatal(err)
	}
	var err error
	app.Config, err = config.Load(app.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	cookie, csrf := loginAdmin(t, app)
	mirror := "https://mirror.example.com/dbip.mmdb.gz"
	form := url.Values{
		"csrf": {csrf}, "password": {"correct horse"}, "geoip_provider": {"dbip"},
		"geoip_update": {"disabled"}, "geoip_preset": {"basic"}, "geoip_basic_provider": {"dbip"},
		"geoip_source_primary": {"custom"}, "geoip_update_url_primary": {mirror},
	}
	request := httptest.NewRequest(http.MethodPost, "/admin/settings/geoip/configuration", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusSeeOther || app.effectiveSettings().GeoIPUpdateURL != mirror || app.settingsRestartPending() {
		t.Fatalf("manual source save = %d, effective = %q, pending = %v", response.Code, app.effectiveSettings().GeoIPUpdateURL, app.settingsRestartPending())
	}
	select {
	case <-app.RestartRequested():
		t.Fatal("manual source change restarted the server")
	default:
	}
}

func TestAdminSavesOrderedGeoIPBackups(t *testing.T) {
	app, _, _ := testAdminServer(t)
	cookie, csrf := loginAdmin(t, app)
	form := url.Values{
		"csrf": {csrf}, "password": {"correct horse"},
		"geoip_provider": {"dbip"}, "geoip_update": {"disabled"},
		"geoip_preset": {"precise"}, "geoip_domestic_offline": {"dbip"},
		"geoip_domestic_online": {"tencent"}, "geoip_foreign_offline": {"ip2location"}, "geoip_foreign_online": {"ipinfo"},
		"online_tencent_key": {"key"}, "online_tencent_sk": {"secret"},
		"online_ipinfo_key": {"ipinfo-key"},
		"online_amap_key":   {"amap-key"}, "online_amap_sk": {"amap-secret"},
		"online_bigdatacloud_key":             {"bigdatacloud-key"},
		"geoip_backups":                       {"ip2region", "amap", "bigdatacloud"},
		"geoip_source_primary":                {"official"},
		"geoip_source_foreign":                {"custom"},
		"geoip_update_url_foreign":            {"https://mirror.example.com/foreign.mmdb"},
		"geoip_source_backup_ip2region":       {"custom"},
		"geoip_update_url_backup_ip2region":   {"https://mirror.example.com/ip2region.xdb"},
		"geoip_checksum_url_backup_ip2region": {"https://mirror.example.com/ip2region.sha256"},
	}
	request := httptest.NewRequest(http.MethodPost, "/admin/settings/geoip/configuration", strings.NewReader(form.Encode()))
	request.Host = "127.0.0.1:8790"
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusSeeOther {
		t.Fatalf("save = %d: %s", response.Code, response.Body.String())
	}
	loaded, err := config.Load(app.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded.GeoIPBackups, form["geoip_backups"]) {
		t.Fatalf("saved backups = %v", loaded.GeoIPBackups)
	}
	if loaded.GeoIPDatasetSources["foreign"].URL != "https://mirror.example.com/foreign.mmdb" || loaded.GeoIPDatasetSources["backup_ip2region"].ChecksumURL != "https://mirror.example.com/ip2region.sha256" {
		t.Fatalf("saved dataset sources = %#v", loaded.GeoIPDatasetSources)
	}
	app.Config = loaded
	settings := httptest.NewRequest(http.MethodGet, "/admin/settings/geoip", nil)
	settings.Host = "127.0.0.1:8790"
	settings.AddCookie(cookie)
	page := httptest.NewRecorder()
	app.Handler().ServeHTTP(page, settings)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `name="geoip_backups" value="ip2region"`) || !strings.Contains(page.Body.String(), `name="geoip_backups" value="amap"`) || !strings.Contains(page.Body.String(), `data-geoip-dataset="foreign"`) || !strings.Contains(page.Body.String(), `data-source-mode="custom"`) || !strings.Contains(page.Body.String(), `data-update-url="https://mirror.example.com/foreign.mmdb"`) || strings.Contains(page.Body.String(), "amap-secret") {
		t.Fatalf("saved backup settings = %d: %s", page.Code, page.Body.String())
	}
}

func TestAdminSavesForeignCustomSourceWithoutOfficialToken(t *testing.T) {
	app, _, _ := testAdminServer(t)
	cookie, csrf := loginAdmin(t, app)
	form := url.Values{
		"csrf": {csrf}, "password": {"correct horse"},
		"geoip_provider": {"dbip"}, "geoip_update": {"automatic"}, "geoip_preset": {"recommended"},
		"geoip_domestic_offline": {"dbip"}, "geoip_foreign_offline": {"ip2location"},
		"geoip_source_primary": {"official"}, "geoip_source_foreign": {"custom"},
		"geoip_update_url_foreign": {"https://mirror.example.com/foreign.mmdb"},
	}
	request := httptest.NewRequest(http.MethodPost, "/admin/settings/geoip/configuration", strings.NewReader(form.Encode()))
	request.Host = "127.0.0.1:8790"
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusSeeOther {
		t.Fatalf("save custom source = %d %s", response.Code, response.Body.String())
	}
	loaded, err := config.Load(app.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.GeoIPDatasetSources["foreign"].URL != form.Get("geoip_update_url_foreign") {
		t.Fatalf("foreign source = %#v", loaded.GeoIPDatasetSources["foreign"])
	}
}

func TestAdminRecommendedIPinfoUsesOnlineDataset(t *testing.T) {
	app, _, _ := testAdminServer(t)
	cookie, csrf := loginAdmin(t, app)
	form := url.Values{
		"csrf": {csrf}, "password": {"correct horse"},
		"geoip_provider": {"dbip"}, "geoip_update": {"disabled"}, "geoip_preset": {"recommended"},
		"geoip_domestic_offline": {"ipinfo"}, "geoip_foreign_offline": {"ip2location"},
		"online_ipinfo_key":    {"token"},
		"geoip_source_primary": {"official"}, "geoip_source_foreign": {"official"},
	}
	request := httptest.NewRequest(http.MethodPost, "/admin/settings/geoip/configuration", strings.NewReader(form.Encode()))
	request.Host = "127.0.0.1:8790"
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusSeeOther {
		t.Fatalf("save recommended = %d %s", response.Code, response.Body.String())
	}
	loaded, err := config.Load(app.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.GeoIPProvider != "dbip" || loaded.GeoIPDomesticOffline != "ipinfo" || loaded.OnlineServices["ipinfo"].Key != "token" {
		t.Fatalf("recommended config = %#v", loaded)
	}
}

func TestRecommendedServerBuildsOnlineDomesticPrimary(t *testing.T) {
	app, st, _ := testAdminServer(t)
	cfg := app.Config
	cfg.GeoIPPreset = "recommended"
	cfg.GeoIPDomesticOffline = "ipinfo"
	cfg.GeoIPForeignOffline = "ip2location"
	cfg.OnlineServices = map[string]config.OnlineServiceConfig{"ipinfo": {Key: "test-token"}}
	recommended := New(cfg, st)
	if recommended.geoChain == nil || !recommended.geoChain.Available() {
		t.Fatal("recommended server did not build the IPinfo domestic client")
	}
}

func TestBasicServerBuildsOnlinePrimary(t *testing.T) {
	app, st, _ := testAdminServer(t)
	cfg := app.Config
	cfg.GeoIPPreset = "basic"
	cfg.GeoIPBasicBackend = "ipinfo"
	cfg.OnlineServices = map[string]config.OnlineServiceConfig{"ipinfo": {Key: "test-token"}}
	basic := New(cfg, st)
	if basic.geoSingleOnline == nil || !basic.geoIPAvailableLocked() {
		t.Fatal("basic server did not build the selected online primary")
	}
}

func TestAdminSavesBasicOnlinePrimary(t *testing.T) {
	app, _, _ := testAdminServer(t)
	cookie, csrf := loginAdmin(t, app)
	form := url.Values{
		"csrf": {csrf}, "password": {"correct horse"},
		"geoip_provider": {"dbip"}, "geoip_update": {"disabled"}, "geoip_preset": {"basic"},
		"geoip_basic_provider": {"ipinfo"}, "online_ipinfo_key": {"test-token"},
	}
	request := httptest.NewRequest(http.MethodPost, "/admin/settings/geoip/configuration", strings.NewReader(form.Encode()))
	request.Host = "127.0.0.1:8790"
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusSeeOther {
		t.Fatalf("save basic online = %d %s", response.Code, response.Body.String())
	}
	loaded, err := config.Load(app.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.GeoIPBasicBackend != "ipinfo" || loaded.SelectedGeoIPDatasets()[0].ID != "online_ipinfo" {
		t.Fatalf("basic online config = %#v", loaded)
	}
}

func TestAdminSavesPreciseOfflineSecondary(t *testing.T) {
	app, _, _ := testAdminServer(t)
	cookie, csrf := loginAdmin(t, app)
	form := url.Values{
		"csrf": {csrf}, "password": {"correct horse"},
		"geoip_provider": {"ip2region"}, "geoip_update": {"disabled"}, "geoip_preset": {"precise"},
		"geoip_domestic_offline": {"ip2region"}, "geoip_domestic_online": {"dbip"},
		"geoip_foreign_offline": {"ip2location"}, "geoip_foreign_online": {"maxmind"},
		"geoip_backups": {"amap"}, "online_amap_key": {"test-key"},
		"geoip_source_domestic_b": {"custom"}, "geoip_update_url_domestic_b": {"https://mirror.example.com/domestic-b.mmdb"},
	}
	request := httptest.NewRequest(http.MethodPost, "/admin/settings/geoip/configuration", strings.NewReader(form.Encode()))
	request.Host = "127.0.0.1:8790"
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusSeeOther {
		t.Fatalf("save precise offline secondary = %d %s", response.Code, response.Body.String())
	}
	loaded, err := config.Load(app.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	datasets := loaded.SelectedGeoIPDatasets()
	if len(datasets) != 5 || datasets[1].ID != "domestic_b" || datasets[1].Provider != "dbip" || datasets[1].Online || datasets[1].UpdateURL != "https://mirror.example.com/domestic-b.mmdb" || datasets[3].ID != "foreign_b" || datasets[3].Provider != "maxmind" {
		t.Fatalf("precise offline datasets = %#v", datasets)
	}
}

func TestAdminConfigurationRejectsWrongPassword(t *testing.T) {
	app, _, _ := testAdminServer(t)
	cookie, csrf := loginAdmin(t, app)
	// Expire the login-time verification so the password gate is active.
	digest := store.HashSessionToken(cookie.Value)
	expired := time.Now().UTC().Add(-10 * time.Minute)
	if err := app.Store.MarkAdministratorPasswordVerified(context.Background(), digest, expired); err != nil {
		t.Fatalf("expire step-up window: %v", err)
	}
	form := url.Values{
		"csrf": {csrf}, "password": {"wrong password"}, "base_url": {"https://stats.example.com"},
		"geoip_provider": {"ip2location"}, "geoip_update": {"disabled"},
	}
	request := httptest.NewRequest(http.MethodPost, "/admin/settings/geoip/configuration", strings.NewReader(form.Encode()))
	request.Host = "127.0.0.1:8790"
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusForbidden || response.Header().Get("Vt-Auth") != "step-up" {
		t.Fatalf("wrong password = status %d step-up %q", response.Code, response.Header().Get("Vt-Auth"))
	}
	loaded, err := config.Load(app.ConfigPath)
	if err != nil || loaded.GeoIPProvider != "dbip" {
		t.Fatalf("config changed after wrong password: %#v, %v", loaded, err)
	}
}

func TestAdminManualGeoIPUpdateRunsWhenAutomaticUpdatesAreDisabled(t *testing.T) {
	downloads := 0
	downloadServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		downloads++
		_, _ = io.WriteString(w, "invalid MMDB fixture")
	}))
	defer downloadServer.Close()
	app, st, _ := testAdminServer(t)
	app.Config.GeoIPUpdate = "disabled"
	app.Config.GeoIPUpdateURL = downloadServer.URL + "/city.mmdb"
	if err := config.Save(app.ConfigPath, app.Config); err != nil {
		t.Fatal(err)
	}
	cookie, csrf := loginAdmin(t, app)
	form := url.Values{"csrf": {csrf}, "force": {"1"}}
	request := httptest.NewRequest(http.MethodPost, "/admin/settings/geoip/update", strings.NewReader(form.Encode()))
	request.Host = "127.0.0.1:8790"
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusSeeOther || !strings.Contains(response.Header().Get("Location"), "error=") || downloads != 1 {
		t.Fatalf("manual GeoIP update = status %d location %q downloads %d", response.Code, response.Header().Get("Location"), downloads)
	}
	statuses, err := st.OperationStatuses(context.Background())
	if err != nil {
		t.Fatalf("OperationStatuses() error = %v", err)
	}
	foundFailure := false
	for _, status := range statuses {
		if status.Operation == "geoip_update" && status.Succeeded != nil && !*status.Succeeded {
			foundFailure = true
		}
	}
	if !foundFailure {
		t.Fatalf("manual GeoIP failure was not recorded: %#v", statuses)
	}
}

func TestGeoIPSettingsShowSelectedDatasetsAndRejectUnselectedMaintenance(t *testing.T) {
	app, st, _ := testAdminServer(t)
	app.Config.GeoIPPreset = "precise"
	app.Config.GeoIPDomesticOffline = "dbip"
	app.Config.GeoIPUpdate = "disabled"
	app.Config.GeoIPDomesticOnline = "tencent"
	app.Config.GeoIPForeignOnline = "ipinfo"
	app.Config.GeoIPBackups = []string{"ip2region", "amap"}
	app.Config.OnlineServices = map[string]config.OnlineServiceConfig{
		"tencent": {Key: "tencent-key", SK: "secret"},
		"ipinfo":  {Key: "ipinfo-key"},
		"amap":    {Key: "amap-key", SK: "secret"},
	}
	if err := app.Config.Validate(); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := st.StartOperation(context.Background(), "geoip_foreign_ip2location", now.Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := st.FinishOperation(context.Background(), "geoip_foreign_ip2location", now, true, "foreign dataset updated"); err != nil {
		t.Fatal(err)
	}
	if err := config.Save(app.ConfigPath, app.Config); err != nil {
		t.Fatal(err)
	}
	cookie, csrf := loginAdmin(t, app)
	page := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/admin/settings/geoip", nil)
	request.Host = "127.0.0.1:8790"
	request.AddCookie(cookie)
	app.Handler().ServeHTTP(page, request)
	body := page.Body.String()
	for _, id := range []string{"primary", "foreign", "online_tencent", "online_ipinfo", "backup_ip2region", "online_amap"} {
		if !strings.Contains(body, `data-geoip-dataset="`+id+`"`) {
			t.Errorf("missing dataset %s", id)
		}
	}
	if page.Code != http.StatusOK || !strings.Contains(body, "foreign dataset updated") || strings.Contains(body, `data-geoip-dataset="backup_maxmind"`) {
		t.Fatalf("dataset status page = %d", page.Code)
	}
	form := url.Values{"csrf": {csrf}, "dataset": {"backup_maxmind"}, "force": {"1"}}
	update := httptest.NewRequest(http.MethodPost, "/admin/settings/geoip/update", strings.NewReader(form.Encode()))
	update.Host = "127.0.0.1:8790"
	update.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	update.AddCookie(cookie)
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, update)
	if response.Code != http.StatusSeeOther || !strings.Contains(response.Header().Get("Location"), "error=") {
		t.Fatalf("unselected update = %d %s", response.Code, response.Header().Get("Location"))
	}
}

func TestGeoIPBackupManualCheckUsesItsOwnFile(t *testing.T) {
	fixture, err := os.ReadFile("../../.geoip-cache/ip2region.xdb")
	if err != nil {
		t.Skipf("ip2region fixture unavailable: %v", err)
	}
	app, _, _ := testAdminServer(t)
	app.Config.GeoIPPreset = "precise"
	app.Config.GeoIPDomesticOffline = "dbip"
	app.Config.GeoIPUpdate = "disabled"
	app.Config.GeoIPDomesticOnline = "tencent"
	app.Config.GeoIPForeignOnline = "ipinfo"
	app.Config.GeoIPBackups = []string{"ip2region"}
	app.Config.OnlineServices = map[string]config.OnlineServiceConfig{"tencent": {Key: "key", SK: "secret"}, "ipinfo": {Key: "key"}}
	backupPath := filepath.Join(app.Config.DataDir, "geoip-backup-ip2region.xdb")
	if err := os.WriteFile(backupPath, fixture, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := config.Save(app.ConfigPath, app.Config); err != nil {
		t.Fatal(err)
	}
	app.Config, err = config.Load(app.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	cookie, csrf := loginAdmin(t, app)
	form := url.Values{"csrf": {csrf}, "dataset": {"backup_ip2region"}, "force": {"0"}}
	request := httptest.NewRequest(http.MethodPost, "/admin/settings/geoip/update", strings.NewReader(form.Encode()))
	request.Host = "127.0.0.1:8790"
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusSeeOther || !strings.Contains(response.Header().Get("Location"), "saved=geoip-current") {
		t.Fatalf("backup check = %d %s", response.Code, response.Header().Get("Location"))
	}
}

type geoIPRoundTripFunc func(*http.Request) (*http.Response, error)

func (f geoIPRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestGeoIPOnlineServiceProbeRecordsResultWithoutLeakingToken(t *testing.T) {
	app, st, _ := testAdminServer(t)
	app.Config.GeoIPPreset = "precise"
	app.Config.GeoIPDomesticOffline = "dbip"
	app.Config.GeoIPUpdate = "disabled"
	app.Config.GeoIPDomesticOnline = "ipinfo"
	app.Config.GeoIPForeignOnline = "ipinfo"
	app.Config.GeoIPBackups = []string{"ip2region"}
	app.Config.OnlineServices = map[string]config.OnlineServiceConfig{"ipinfo": {Key: "probe-secret-token"}}
	if err := config.Save(app.ConfigPath, app.Config); err != nil {
		t.Fatal(err)
	}
	loadedConfig, err := config.Load(app.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	app.Config = loadedConfig
	cookie, csrf := loginAdmin(t, app)
	failed := false
	previousTransport := http.DefaultTransport
	http.DefaultTransport = geoIPRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		if request.URL.Host != "ipinfo.io" || request.URL.Query().Get("token") != "probe-secret-token" {
			t.Errorf("unexpected online probe request: %s", request.URL)
		}
		if failed {
			return nil, fmt.Errorf("request %s failed", request.URL)
		}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"country":"CN","city":"Nanjing","loc":"32.1,118.8"}`))}, nil
	})
	defer func() { http.DefaultTransport = previousTransport }()
	probe := func() *httptest.ResponseRecorder {
		form := url.Values{"csrf": {csrf}, "dataset": {"online_ipinfo"}}
		request := httptest.NewRequest(http.MethodPost, "/admin/settings/geoip/update", strings.NewReader(form.Encode()))
		request.Host = "127.0.0.1:8790"
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		request.AddCookie(cookie)
		response := httptest.NewRecorder()
		app.Handler().ServeHTTP(response, request)
		return response
	}
	if response := probe(); response.Code != http.StatusSeeOther || !strings.Contains(response.Header().Get("Location"), "saved=geoip-current") {
		t.Fatalf("successful probe = %d %s", response.Code, response.Header().Get("Location"))
	}
	failed = true
	if response := probe(); response.Code != http.StatusSeeOther || !strings.Contains(response.Header().Get("Location"), "error=") || strings.Contains(response.Header().Get("Location"), "probe-secret-token") {
		t.Fatalf("failed probe = %d %s", response.Code, response.Header().Get("Location"))
	}
	statuses, err := st.OperationStatuses(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, status := range statuses {
		if status.Operation == "geoip_online_ipinfo" {
			if status.Succeeded == nil || *status.Succeeded || strings.Contains(status.Summary, "probe-secret-token") {
				t.Fatalf("unsafe probe status = %#v", status)
			}
			return
		}
	}
	t.Fatal("online probe status was not recorded")
}

func TestPublicAnalyticsHidesSensitiveFields(t *testing.T) {
	app, st, site := testServer(t)
	now := time.Now().UTC()
	latitude := 30.5928
	longitude := 114.3055
	_, err := st.RecordPageview(context.Background(), store.PageviewObservation{
		SiteID: site.ID, OccurredAt: now, Path: "/private-page-path", CountryCode: "CN", RegionCode: "HB", City: "Wuhan",
		Latitude: &latitude, Longitude: &longitude,
		VisitorDigest: bytes.Repeat([]byte{7}, 32), OriginalIP: "203.0.113.7", OperatingSystem: "Linux", Browser: "Firefox",
	})
	if err != nil {
		t.Fatalf("RecordPageview() error = %v", err)
	}
	request := httptest.NewRequest(http.MethodGet, "/public/"+site.ID+"/analytics?range=30d", nil)
	request.Header.Set("Accept-Language", "en-US,en;q=0.9")
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("Public Analytics status = %d, body = %q", response.Code, response.Body.String())
	}
	body := response.Body.String()
	if strings.Contains(body, "203.0.113.7") {
		t.Fatal("Public Analytics exposed the original IP")
	}
	if strings.Contains(body, "0707070707070707070707070707070707070707070707070707070707070707") {
		t.Fatal("Public Analytics exposed the Visitor Digest")
	}
	if strings.Contains(body, "/private-page-path") {
		t.Fatal("Public Analytics exposed a page path")
	}
	for _, hidden := range []string{"Firefox", "Linux", "/admin/sites/", "Admin Console", "operating_systems", "browsers", "range=custom", "data-public-tracker"} {
		if strings.Contains(body, hidden) {
			t.Errorf("public overview exposed %q", hidden)
		}
	}
	if !strings.Contains(body, "Wuhan") || !strings.Contains(body, "Countries or regions") {
		t.Fatalf("Public Analytics is missing aggregate data: %q", body)
	}
	if !strings.Contains(body, `/assets/analytics.js`) || !strings.Contains(body, `"date"`) || !strings.Contains(body, `analytics-map.svg?`) || !strings.Contains(body, `data-map-controls`) || !strings.Contains(body, `Reset map position and zoom`) || !strings.Contains(body, "Visitor Overview") {
		t.Fatalf("Public Analytics enhancement or range map fallback is missing: %q", body)
	}
	japaneseRequest := httptest.NewRecorder()
	japanese := httptest.NewRequest(http.MethodGet, "/public/"+site.ID+"/analytics?range=30d&lang=ja", nil)
	app.Handler().ServeHTTP(japaneseRequest, japanese)
	if japaneseRequest.Code != http.StatusOK || !strings.Contains(japaneseRequest.Body.String(), `<html lang="ja">`) || !strings.Contains(japaneseRequest.Body.String(), "訪問者マップ") {
		t.Fatalf("Japanese Public Analytics = %d, body = %q", japaneseRequest.Code, japaneseRequest.Body.String())
	}
}

func TestAdminAnalyticsIncludesPathsForPrivateSite(t *testing.T) {
	app, st, site := testAdminServer(t)
	if _, err := st.DB.ExecContext(context.Background(), `UPDATE sites SET publish_public = 0 WHERE id = ?`, site.ID); err != nil {
		t.Fatal(err)
	}
	latitude, longitude := 31.2304, 121.4737
	if _, err := st.RecordPageview(context.Background(), store.PageviewObservation{
		SiteID: site.ID, OccurredAt: time.Now(), Path: "/admin-only-path", CountryCode: "CN", RegionCode: "SH", City: "Shanghai",
		Latitude: &latitude, Longitude: &longitude, VisitorDigest: bytes.Repeat([]byte{10}, 32), OriginalIP: "203.0.113.10", OperatingSystem: "Linux", Browser: "Firefox",
	}); err != nil {
		t.Fatal(err)
	}
	location, _ := time.LoadLocation(site.Timezone)
	today := time.Now().In(location).Format(time.DateOnly)
	if _, err := st.DB.ExecContext(context.Background(), `
		INSERT INTO site_deduplication_rules (site_id, effective_date, window_days, created_at)
		VALUES (?, ?, 5, ?)
	`, site.ID, today, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	cookie, _ := loginAdmin(t, app)
	request := httptest.NewRequest(http.MethodGet, "/admin/sites/"+site.ID+"/analytics?range=today&lang=en", nil)
	request.Host = "127.0.0.1:8790"
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	body := response.Body.String()
	if response.Code != http.StatusOK || !strings.Contains(body, "/admin-only-path") || !strings.Contains(body, "Path performance") || !strings.Contains(body, `id="path-chart"`) || !strings.Contains(body, `data-detail-src="/assets/world-detail.json?v=`) || !strings.Contains(body, "Counting rule changes") || !strings.Contains(body, `"window_days":5`) || !strings.Contains(body, `data-map-controls`) {
		t.Fatalf("Admin Analytics = status %d body %q", response.Code, body)
	}
	siteRequest := httptest.NewRequest(http.MethodGet, "/admin/sites/"+site.ID+"?lang=en", nil)
	siteRequest.Host = "127.0.0.1:8790"
	siteRequest.AddCookie(cookie)
	siteResponse := httptest.NewRecorder()
	app.Handler().ServeHTTP(siteResponse, siteRequest)
	siteBody := siteResponse.Body.String()
	if siteResponse.Code != http.StatusOK || !strings.Contains(siteBody, `id="visitor-map"`) || !strings.Contains(siteBody, `id="geo-chart"`) || !strings.Contains(siteBody, `id="analytics-data"`) || !strings.Contains(siteBody, `"area":"China"`) || !strings.Contains(siteBody, `"name":"Shanghai"`) || !strings.Contains(siteBody, `data-detail-src="/assets/world-detail.json?v=`) || !strings.Contains(siteBody, `/assets/analytics.js`) || !strings.Contains(siteBody, `data-map-controls`) || !strings.Contains(siteBody, `id="preset-widget-preview"`) {
		t.Fatalf("private Site interactive map = status %d body %q", siteResponse.Code, siteBody)
	}
	previewRequest := httptest.NewRequest(http.MethodGet, "/admin/sites/"+site.ID+"/preset-preview?lang=en", nil)
	previewRequest.Host = "127.0.0.1:8790"
	previewRequest.AddCookie(cookie)
	previewResponse := httptest.NewRecorder()
	app.Handler().ServeHTTP(previewResponse, previewRequest)
	if previewResponse.Code != http.StatusOK || !strings.Contains(previewResponse.Body.String(), `data-city="Shanghai"`) || !strings.Contains(previewResponse.Body.String(), `href="/public/`+site.ID+`/analytics"`) || strings.Contains(previewResponse.Body.String(), `href="/admin/sites/`+site.ID+`/analytics"`) {
		t.Fatalf("private Site Widget preview = status %d body %q", previewResponse.Code, previewResponse.Body.String())
	}
	public := httptest.NewRecorder()
	app.Handler().ServeHTTP(public, httptest.NewRequest(http.MethodGet, "/public/"+site.ID+"/analytics", nil))
	if public.Code != http.StatusNotFound {
		t.Fatalf("private Public Analytics status = %d", public.Code)
	}
}

func TestPublicAnalyticsMapHonorsDateRange(t *testing.T) {
	app, st, site := testServer(t)
	recentLat, recentLon := 30.5928, 114.3055
	oldLat, oldLon := 48.8566, 2.3522
	now := time.Now().UTC()
	observations := []store.PageviewObservation{
		{SiteID: site.ID, OccurredAt: now, Path: "/recent", CountryCode: "CN", RegionCode: "HB", City: "Wuhan", Latitude: &recentLat, Longitude: &recentLon, VisitorDigest: bytes.Repeat([]byte{8}, 32), OriginalIP: "203.0.113.8", OperatingSystem: "Linux", Browser: "Firefox"},
		{SiteID: site.ID, OccurredAt: now.AddDate(0, 0, -40), Path: "/old", CountryCode: "FR", RegionCode: "IDF", City: "Paris", Latitude: &oldLat, Longitude: &oldLon, VisitorDigest: bytes.Repeat([]byte{9}, 32), OriginalIP: "203.0.113.9", OperatingSystem: "Linux", Browser: "Firefox"},
	}
	for _, observation := range observations {
		if _, err := st.RecordPageview(context.Background(), observation); err != nil {
			t.Fatal(err)
		}
	}
	request := httptest.NewRequest(http.MethodGet, "/public/"+site.ID+"/analytics-map.svg?range=30d", nil)
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "Wuhan") || strings.Contains(response.Body.String(), "Paris") {
		t.Fatalf("date-range analytics map = status %d body %q", response.Code, response.Body.String())
	}
	longer := httptest.NewRecorder()
	app.Handler().ServeHTTP(longer, httptest.NewRequest(http.MethodGet, "/public/"+site.ID+"/analytics-map.svg?range=90d", nil))
	if longer.Code != http.StatusOK || !strings.Contains(longer.Body.String(), "Paris") {
		t.Fatal("analytics map reused a different date range")
	}
}

func TestSiteSettingsAcceptsMultipartForm(t *testing.T) {
	app, st, site := testAdminServer(t)
	cookie, csrf := loginAdmin(t, app)
	// Fetch-built FormData submits multipart; CSRF validation and the handler
	// must both accept that encoding (regression: it returned 403).
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for _, field := range [][2]string{
		{"csrf", csrf}, {"name", site.Name}, {"timezone", site.Timezone},
		{"origins", "https://example.com"}, {"dedup_window_days", "1"},
		{"retention_days", "30"}, {"retention_mode", "limited"}, {"publish_public", "on"},
	} {
		if err := writer.WriteField(field[0], field[1]); err != nil {
			t.Fatalf("write multipart field: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}
	settingsRequest := httptest.NewRequest(http.MethodPost, "/admin/sites/"+site.ID+"/settings", &body)
	settingsRequest.Host = "127.0.0.1:8790"
	settingsRequest.Header.Set("Content-Type", writer.FormDataContentType())
	settingsRequest.AddCookie(cookie)
	settingsResponse := httptest.NewRecorder()
	app.Handler().ServeHTTP(settingsResponse, settingsRequest)
	if settingsResponse.Code != http.StatusSeeOther || settingsResponse.Header().Get("Location") != "/admin/sites/"+site.ID+"?saved=settings#settings" {
		t.Fatalf("multipart settings update = status %d body = %q", settingsResponse.Code, settingsResponse.Body.String())
	}
	updated, err := st.GetSite(context.Background(), site.ID)
	if err != nil || !updated.PublishPublic || updated.RetentionUnlimited {
		t.Fatalf("multipart settings were not applied: %#v, %v", updated, err)
	}
}

func TestStepUpWindowAndSiteDeletionConfirmation(t *testing.T) {
	app, st, site := testAdminServer(t)
	cookie, csrf := loginAdmin(t, app)
	post := func(path string, form url.Values) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
		request.Host = "127.0.0.1:8790"
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		request.AddCookie(cookie)
		response := httptest.NewRecorder()
		app.Handler().ServeHTTP(response, request)
		return response
	}
	// Irreversible actions require an explicit password and exact target even
	// immediately after login.
	if response := post("/admin/sites/"+site.ID+"/reset", url.Values{"csrf": {csrf}, "confirm_site_name": {site.Name}}); response.Code != http.StatusForbidden || response.Header().Get("Vt-Auth") != "step-up" {
		t.Fatalf("reset without password = status %d step-up %q", response.Code, response.Header().Get("Vt-Auth"))
	}
	if response := post("/admin/sites/"+site.ID+"/reset", url.Values{"csrf": {csrf}, "password": {"correct horse"}}); response.Code != http.StatusSeeOther || !strings.Contains(response.Header().Get("Location"), "error=") {
		t.Fatalf("reset without target = status %d location %q", response.Code, response.Header().Get("Location"))
	}
	digest := store.HashSessionToken(cookie.Value)
	expired := time.Now().UTC().Add(-10 * time.Minute)
	if err := st.MarkAdministratorPasswordVerified(context.Background(), digest, expired); err != nil {
		t.Fatalf("expire step-up window: %v", err)
	}
	if response := post("/admin/sites/"+site.ID+"/reset", url.Values{"csrf": {csrf}, "confirm_site_name": {site.Name}}); response.Code != http.StatusForbidden || response.Header().Get("Vt-Auth") != "step-up" {
		t.Fatalf("reset outside window = status %d step-up %q", response.Code, response.Header().Get("Vt-Auth"))
	}
	// A correct password authorizes the action and re-opens the window.
	if response := post("/admin/sites/"+site.ID+"/reset", url.Values{"csrf": {csrf}, "confirm_site_name": {site.Name}, "password": {"correct horse"}}); response.Code != http.StatusSeeOther || !strings.Contains(response.Header().Get("Location"), "saved=reset") {
		t.Fatalf("reset with password = status %d location %q", response.Code, response.Header().Get("Location"))
	}
	// The renewed window does not bypass the deletion password.
	deleteURL := "/admin/sites/" + site.ID + "/delete"
	if response := post(deleteURL, url.Values{"csrf": {csrf}, "confirm_site_name": {"wrong-name"}}); response.Code != http.StatusSeeOther || !strings.Contains(response.Header().Get("Location"), "error=") {
		t.Fatalf("delete with wrong Site ID = status %d location %q", response.Code, response.Header().Get("Location"))
	}
	if response := post(deleteURL, url.Values{"csrf": {csrf}, "confirm_site_name": {site.Name}}); response.Code != http.StatusForbidden || response.Header().Get("Vt-Auth") != "step-up" {
		t.Fatalf("delete without password = status %d step-up %q", response.Code, response.Header().Get("Vt-Auth"))
	}
	response := post(deleteURL, url.Values{"csrf": {csrf}, "confirm_site_name": {site.Name}, "password": {"correct horse"}})
	if response.Code != http.StatusSeeOther || !strings.Contains(response.Header().Get("Location"), "saved=deleted") {
		t.Fatalf("delete with matching Site ID = status %d location %q", response.Code, response.Header().Get("Location"))
	}
	if _, err := st.GetSite(context.Background(), site.ID); err == nil {
		t.Fatalf("site still exists after deletion")
	}
}

func TestAdminAuthorizationDialogEndpoints(t *testing.T) {
	app, st, _ := testAdminServer(t)
	cookie, csrf := loginAdmin(t, app)
	get := func(withCookie bool) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, "/admin/auth/context", nil)
		request.Host = "127.0.0.1:8790"
		if withCookie {
			request.AddCookie(cookie)
		}
		response := httptest.NewRecorder()
		app.Handler().ServeHTTP(response, request)
		return response
	}
	if response := get(false); response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous auth context = %d", response.Code)
	}
	if response := get(true); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), csrf) || !strings.Contains(response.Body.String(), `"stepUpActive":true`) || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("admin auth context = %d %s", response.Code, response.Body.String())
	}
	verify := func(token, candidate string) *httptest.ResponseRecorder {
		form := url.Values{"csrf": {token}, "password": {candidate}}
		request := httptest.NewRequest(http.MethodPost, "/admin/auth/verify", strings.NewReader(form.Encode()))
		request.Host = "127.0.0.1:8790"
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		request.AddCookie(cookie)
		response := httptest.NewRecorder()
		app.Handler().ServeHTTP(response, request)
		return response
	}
	if response := verify("stale", "correct horse"); response.Code != http.StatusForbidden || response.Header().Get("Vt-Auth") != "csrf" {
		t.Fatalf("stale token verification = %d %q", response.Code, response.Header().Get("Vt-Auth"))
	}
	digest := store.HashSessionToken(cookie.Value)
	if err := st.MarkAdministratorPasswordVerified(context.Background(), digest, time.Now().UTC().Add(-10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if response := verify(csrf, "wrong password"); response.Code != http.StatusForbidden || response.Header().Get("Vt-Auth") != "step-up" {
		t.Fatalf("wrong password verification = %d %q", response.Code, response.Header().Get("Vt-Auth"))
	}
	if response := get(true); !strings.Contains(response.Body.String(), `"stepUpActive":false`) {
		t.Fatalf("wrong password reopened window: %s", response.Body.String())
	}
	if response := verify(csrf, "correct horse"); response.Code != http.StatusNoContent {
		t.Fatalf("correct password verification = %d", response.Code)
	}
	if response := get(true); !strings.Contains(response.Body.String(), `"stepUpActive":true`) {
		t.Fatalf("correct password did not reopen window: %s", response.Body.String())
	}
}

func TestAnalyticsAssetServesPrecompressedBundle(t *testing.T) {
	app, _, _ := testServer(t)
	request := httptest.NewRequest(http.MethodGet, "/assets/analytics.js", nil)
	request.Header.Set("Accept-Encoding", "br, gzip")
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Header().Get("Content-Encoding") != "br" || response.Header().Get("Vary") != "Accept-Encoding" {
		t.Fatalf("analytics asset headers = status %d encoding %q vary %q", response.Code, response.Header().Get("Content-Encoding"), response.Header().Get("Vary"))
	}
	if response.Body.Len() > 280*1024 {
		t.Fatalf("Brotli analytics asset = %d bytes, want <= 280 KiB", response.Body.Len())
	}
}

func TestAppAssetServesPrecompressedBundle(t *testing.T) {
	app, _, _ := testServer(t)
	request := httptest.NewRequest(http.MethodGet, "/assets/app.js", nil)
	request.Header.Set("Accept-Encoding", "gzip")
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Header().Get("Content-Encoding") != "gzip" || response.Header().Get("Vary") != "Accept-Encoding" {
		t.Fatalf("app asset headers = status %d encoding %q vary %q", response.Code, response.Header().Get("Content-Encoding"), response.Header().Get("Vary"))
	}
	if response.Body.Len() > 16*1024 {
		t.Fatalf("Gzip app asset = %d bytes, want <= 16 KiB", response.Body.Len())
	}
}

func TestMapPresetDefaultsAndOverrides(t *testing.T) {
	app, st, site := testServer(t)
	options := maprender.DefaultOptions()
	options.Width = 640
	options.Height = 320
	options.Show = map[string]bool{}
	preset, err := maprender.PresetJSON(options)
	if err != nil {
		t.Fatalf("PresetJSON() error = %v", err)
	}
	if err := st.UpdateMapPreset(context.Background(), site.ID, preset); err != nil {
		t.Fatalf("UpdateMapPreset() error = %v", err)
	}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/sites/"+site.ID+"/map.svg", nil)
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `width="640" height="320"`) {
		t.Fatalf("preset map = status %d body prefix %q", response.Code, response.Body.String()[:min(120, len(response.Body.String()))])
	}
	override := httptest.NewRequest(http.MethodGet, "/api/v1/sites/"+site.ID+"/map.svg?w=300&h=168&show=title", nil)
	overrideResponse := httptest.NewRecorder()
	app.Handler().ServeHTTP(overrideResponse, override)
	if overrideResponse.Code != http.StatusOK || !strings.Contains(overrideResponse.Body.String(), `width="300" height="168"`) || strings.Contains(overrideResponse.Body.String(), "Total Pageviews") {
		t.Fatalf("preset override = status %d body prefix %q", overrideResponse.Code, overrideResponse.Body.String()[:min(160, len(overrideResponse.Body.String()))])
	}
}

func testServer(t *testing.T) (*Server, *store.Store, store.Site) {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Default(dir)
	if err := os.WriteFile(cfg.GeoIPPath, []byte("placeholder"), 0o600); err != nil {
		t.Fatalf("write GeoIP fixture: %v", err)
	}
	st, err := store.Initialize(context.Background(), filepath.Join(dir, "visitortrace.sqlite3"), "test-hash")
	if err != nil {
		t.Fatalf("Initialize() error = %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	created, err := st.CreateSite(context.Background(), store.CreateSiteParams{Name: "Test", AllowedOrigins: []string{"https://example.com"}})
	if err != nil {
		t.Fatalf("CreateSite() error = %v", err)
	}
	return New(cfg, st), st, created
}

func testAdminServer(t *testing.T) (*Server, *store.Store, store.Site) {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Default(dir)
	configPath := filepath.Join(dir, "config.json")
	if err := config.Save(configPath, cfg); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	passwordHash, err := password.Hash([]byte("correct horse"))
	if err != nil {
		t.Fatalf("Hash() error = %v", err)
	}
	st, err := store.Initialize(context.Background(), filepath.Join(dir, "visitortrace.sqlite3"), passwordHash)
	if err != nil {
		t.Fatalf("Initialize() error = %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	site, err := st.CreateSite(context.Background(), store.CreateSiteParams{Name: "Admin Site", AllowedOrigins: []string{"https://example.com"}})
	if err != nil {
		t.Fatalf("CreateSite() error = %v", err)
	}
	app := New(cfg, st)
	app.ConfigPath = configPath
	return app, st, site
}

func loginAdmin(t *testing.T, app *Server) (*http.Cookie, string) {
	t.Helper()
	login := httptest.NewRequest(http.MethodPost, "/admin/login", strings.NewReader(url.Values{"password": {"correct horse"}}.Encode()))
	login.Host = "127.0.0.1:8790"
	login.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	loggedIn := httptest.NewRecorder()
	app.Handler().ServeHTTP(loggedIn, login)
	if loggedIn.Code != http.StatusSeeOther || len(loggedIn.Result().Cookies()) != 1 {
		t.Fatalf("login status = %d, body = %q", loggedIn.Code, loggedIn.Body.String())
	}
	cookie := loggedIn.Result().Cookies()[0]
	dashboard := httptest.NewRequest(http.MethodGet, "/admin", nil)
	dashboard.Host = "127.0.0.1:8790"
	dashboard.AddCookie(cookie)
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, dashboard)
	match := regexp.MustCompile(`name="csrf" value="([a-f0-9]{64})"`).FindStringSubmatch(response.Body.String())
	if response.Code != http.StatusOK || len(match) != 2 {
		t.Fatalf("dashboard status = %d, body = %q", response.Code, response.Body.String())
	}
	return cookie, match[1]
}

func min(left, right int) int {
	if left < right {
		return left
	}
	return right
}
