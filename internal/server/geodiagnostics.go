package server

import (
	"sync"
	"time"

	"github.com/zzaiyan/VisitorTrace/internal/geoip"
)

// Process-local aggregates for the active configuration. The only map keys
// are provider identifiers, never values supplied by a visitor or an API.
type geoDiagnostics struct {
	mu        sync.Mutex
	totals    geoTotals
	providers map[string]geoSourceCounts
}

type geoTotals struct {
	Total, Cities, Regions, Countries, Unknown                  uint64
	CountryConflict, RegionConflict, CityConflict, Insufficient uint64
}

func (t geoTotals) Coverage() float64 {
	if t.Total == 0 {
		return 0
	}
	return 100 * float64(t.Cities) / float64(t.Total)
}

func (t geoTotals) Fallbacks() uint64 { return t.Total - t.Cities }

type geoSourceCounts struct {
	Total, Cities, Coarse, Empty, Timeouts, Failures, Cached uint64
}

func (d *geoDiagnostics) observe(l geoip.Location, report geoip.LookupReport) {
	d.mu.Lock()
	defer d.mu.Unlock()
	t := &d.totals
	t.Total++
	switch {
	case l.City != "":
		t.Cities++
	case l.RegionCode != "":
		t.Regions++
	case l.CountryCode != "":
		t.Countries++
	default:
		t.Unknown++
	}
	if l.City == "" {
		switch report.Fallback {
		case geoip.CountryConflict:
			t.CountryConflict++
		case geoip.RegionConflict:
			t.RegionConflict++
		case geoip.CityConflict:
			t.CityConflict++
		default:
			t.Insufficient++
		}
	}
	if d.providers == nil {
		d.providers = make(map[string]geoSourceCounts)
	}
	for _, source := range report.Sources {
		p := d.providers[source.Provider]
		p.Total++
		switch source.Status {
		case geoip.CityAnswer:
			p.Cities++
		case geoip.CoarseAnswer:
			p.Coarse++
		case geoip.Timeout:
			p.Timeouts++
		case geoip.Failure:
			p.Failures++
		default:
			p.Empty++
		}
		if source.Cached {
			p.Cached++
		}
		d.providers[source.Provider] = p
	}
}

type geoProviderRow struct {
	Label  string
	Online bool
	geoSourceCounts
}

type geoDiagnosticsView struct {
	Started time.Time
	geoTotals
	Providers []geoProviderRow
}

func (s *Server) geoDiagnosticsSnapshot(lang string) geoDiagnosticsView {
	// The saved configuration can be pending restart. Display the providers
	// actually serving traffic, in their configured order.
	selected := s.Config.SelectedGeoIPDatasets()
	labels := geoProviderLabels(lang)
	d := &s.geoDiagnostics
	d.mu.Lock()
	defer d.mu.Unlock()
	view := geoDiagnosticsView{geoTotals: d.totals, Started: s.Started}
	for _, source := range selected {
		view.Providers = append(view.Providers, geoProviderRow{labels[source.Provider], source.Online, d.providers[source.Provider]})
	}
	return view
}
