package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"

	"github.com/zzaiyan/VisitorTrace/internal/config"
	"github.com/zzaiyan/VisitorTrace/internal/geoip"
	"github.com/zzaiyan/VisitorTrace/internal/store"
	"github.com/zzaiyan/VisitorTrace/internal/useragent"
)

type diagnosticsLookup struct{}

func (diagnosticsLookup) Lookup(_ context.Context, address netip.Addr) (geoip.Location, error) {
	switch address.As4()[3] {
	case 1:
		return geoip.Location{CountryCode: "CN", RegionName: "江西省", City: "景德镇"}, nil
	case 2:
		return geoip.Location{CountryCode: "CN", RegionName: "吉林省"}, nil
	case 3:
		return geoip.Location{CountryCode: "CA"}, nil
	case 4:
		return geoip.Location{}, nil
	case 5:
		return geoip.Location{}, context.DeadlineExceeded
	default:
		return geoip.Location{}, errors.New("mock-request-with-private-token")
	}
}

func TestGeoDiagnosticsAdminPage(t *testing.T) {
	app, st, site := testAdminServer(t)
	app.Config.GeoIPBasicBackend = "ipinfo"
	app.geoSingleOnline = diagnosticsLookup{}
	get := func(cookie *http.Cookie, lang string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/admin/settings/geoip?lang="+lang, nil)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		app.Handler().ServeHTTP(w, r)
		return w
	}
	if res := get(nil, "en"); res.Code != http.StatusSeeOther || strings.Contains(res.Body.String(), "geo-diagnostics") {
		t.Fatalf("guest response %d", res.Code)
	}
	cookie, _ := loginAdmin(t, app)
	if res := get(cookie, "en"); res.Code != http.StatusOK || !strings.Contains(res.Body.String(), translate("en", "diag_waiting")) {
		t.Fatalf("empty diagnostics status %d", res.Code)
	}

	// The same resolver is also used outside ingestion. Refreshes must not
	// change live counters, even if a provider returns a city.
	app.locate(t.Context(), netip.MustParseAddr("192.0.2.1"), nil)
	for i := byte(1); i <= 6; i++ {
		address := netip.AddrFrom4([4]byte{192, 0, 2, i})
		digest := make([]byte, 32)
		digest[0] = i
		if err := app.recordResolvedPageview(t.Context(), site, address, digest, "example.com", "/demo", useragent.Classification{}, store.CollectionMethodJS); err != nil {
			t.Fatal(err)
		}
	}
	var city string
	if err := st.DB.QueryRow("SELECT city FROM pageviews ORDER BY id LIMIT 1").Scan(&city); err != nil || city != "Jingdezhen" {
		t.Fatalf("stored city %q err %v", city, err)
	}
	view := app.geoDiagnosticsSnapshot("en")
	if view.geoTotals != (geoTotals{Total: 6, Cities: 1, Regions: 1, Countries: 1, Unknown: 3, Insufficient: 5}) || len(view.Providers) != 1 || view.Providers[0].geoSourceCounts != (geoSourceCounts{Total: 6, Cities: 1, Coarse: 2, Empty: 1, Timeouts: 1, Failures: 1}) {
		t.Fatalf("unexpected snapshot %+v", view)
	}
	for _, lang := range []string{"zh-CN", "en", "ja"} {
		res := get(cookie, lang)
		body := res.Body.String()
		if res.Code != http.StatusOK || !strings.Contains(body, "16.7%") || !strings.Contains(body, translate(lang, "diag_timeout")) || !strings.Contains(body, "</html>") {
			t.Fatalf("incomplete %s page %d", lang, res.Code)
		}
		for _, private := range []string{"mock-request-with-private-token", "192.0.2.", "Jingdezhen", "/demo", "diag_"} {
			if strings.Contains(body, private) {
				t.Fatalf("unexpected %q on %s page", private, lang)
			}
		}
	}
}

func TestGeoDiagnosticsConcurrentSnapshots(t *testing.T) {
	app := Server{Config: config.Config{GeoIPPreset: "basic", GeoIPBasicBackend: "amap"}}
	var workers sync.WaitGroup
	for i := range 3 {
		workers.Go(func() {
			for range 50 {
				app.geoDiagnostics.observe(geoip.Location{CountryCode: "CN"}, geoip.LookupReport{
					Sources:  []geoip.SourceResult{{Provider: "amap", Cached: true, Status: geoip.CityAnswer}},
					Fallback: []geoip.FallbackReason{geoip.CityConflict, geoip.RegionConflict, geoip.CountryConflict}[i],
				})
				view := app.geoDiagnosticsSnapshot("en")
				if view.Providers[0].Cached != view.Total {
					t.Error("partial snapshot")
				}
			}
		})
	}
	workers.Wait()
	got := app.geoDiagnosticsSnapshot("en")
	if got.Total != 150 || got.Fallbacks() != 150 || got.CityConflict != 50 || got.RegionConflict != 50 || got.CountryConflict != 50 {
		t.Fatalf("unexpected concurrent totals %+v", got)
	}
}
