package geoip

import (
	"context"
	"net/netip"
	"testing"
)

func offlineSample(name string, l Location) *ChainBackend {
	d, f := DefaultChainWeights(name)
	return &ChainBackend{Name: name, Offline: &Resolver{backend: stubOfflineDB{l}}, DomesticWeight: d, ForeignWeight: f}
}

func TestPreciseEvidence(t *testing.T) {
	cn := func(region, city string) Location { return Location{CountryCode: "CN", RegionName: region, City: city} }
	js, gd, empty := cn("江苏省", ""), cn("广东省", ""), cn("", "")
	bj, nj, gz := cn("", "Beijing"), cn("", "Nanjing"), cn("", "Guangzhou")
	for _, tt := range []struct {
		name                            string
		primary, cross, foreign, backup Location
		country, region, city           string
	}{
		{"Jiangsu disagreement", js, empty, bj, nj, "CN", "JS", ""},
		{"Liaoning disagreement", cn("辽宁", ""), empty, bj, cn("", "Shenyang"), "CN", "LN", ""},
		{"province veto", js, empty, bj, bj, "CN", "JS", ""},
		{"two city aliases", gd, empty, gz, cn("Guangdong Province", "广州市"), "CN", "GD", "Guangzhou"},
		{"country only", empty, empty, cn("", "Chengdu"), cn("", "长春"), "CN", "", ""},
		{"single weak city", empty, Location{}, empty, nj, "CN", "", ""},
		{"two different cities one province", empty, Location{}, nj, cn("", "无锡"), "CN", "JS", ""},
		{"province as city", js, cn("江苏省", "江苏省"), nj, empty, "CN", "JS", ""},
		{"conflict within source", js, empty, cn("江苏省", "北京"), nj, "CN", "JS", ""},
		{"county", js, empty, cn("江苏", "昆山"), cn("江苏", "Kunshan"), "CN", "JS", ""},
		{"district", gd, empty, cn("广东", "龙岗区"), cn("广东", "Longgang District"), "CN", "GD", ""},
		{"unverified name", gd, empty, cn("广东", "Small Place"), cn("广东", "Small Place"), "CN", "GD", ""},
		{"same province city dispute", nj, cn("江苏省", "无锡"), empty, empty, "CN", "JS", ""},
		{"mainland vs Taiwan", empty, Location{CountryCode: "TW", City: "Taipei"}, empty, cn("台湾省", "台北"), "CN", "", ""},
		{"domestic primary empty", Location{}, empty, gz, cn("", "广州"), "CN", "GD", "Guangzhou"},
		{"single country only", Location{}, empty, Location{}, Location{}, "CN", "", ""},
		{"two conflicting countries without primary", Location{}, Location{CountryCode: "DE"}, Location{}, Location{CountryCode: "FR"}, "", "", ""},
		{"all missing", Location{}, Location{}, Location{}, Location{}, "", "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			chain := NewChain([]*ChainBackend{offlineSample("ip2region", tt.primary), offlineSample("ip2location", tt.foreign), offlineSample("second", tt.cross), offlineSample("dbip", tt.backup)}, "ip2region", "ip2location", true)
			chain.SetCross("second", "second")
			l := chain.Lookup(t.Context(), netip.MustParseAddr("192.0.2.1"))
			if l.CountryCode != tt.country || l.RegionCode != tt.region || l.City != tt.city || l.Latitude != nil || l.Longitude != nil {
				t.Errorf("result %+v", l)
			}
		})
	}
}

func TestEvidenceScopeAndPoints(t *testing.T) {
	point := func(cc, region, city string, lat, lon float64) Location {
		return normalizeEvidence(Location{CountryCode: cc, RegionCode: region, City: city, Latitude: &lat, Longitude: &lon})
	}
	for _, tt := range []struct {
		name string
		a, b Location
		city string
		pin  bool
	}{
		{"numeric code", normalizeEvidence(Location{CountryCode: "156", City: "广州"}), point("CN", "GD", "Guangzhou", 23, 113), "Guangzhou", true},
		{"distant points", point("CN", "GD", "Guangzhou", 23, 113), point("CN", "GD", "广州", 40, 116), "Guangzhou", false},
		{"invalid pair", point("CN", "GD", "广州", 92, 100), point("CN", "GD", "广州", 0, 0), "Guangzhou", false},
		{"country namesakes", point("FR", "", "Paris", 48, 2), point("US", "TX", "Paris", 33, -95), "", false},
		{"state namesakes", point("US", "IL", "Springfield", 39, -89), point("US", "MO", "Springfield", 37, -93), "", false},
		{"Hong Kong", point("HK", "", "Hong Kong", 22, 114), point("CN", "HK", "香港", 22, 114), "Hong Kong", true},
		{"Macao", point("MO", "", "Macau", 22, 113), point("CN", "MO", "澳门", 22, 113), "Macau", true},
		{"Taiwan", point("TW", "", "Taipei", 25, 121), point("CN", "TW", "台北", 25, 121), "Taipei", true},
		{"different territories", point("HK", "", "Central", 22, 114), point("MO", "", "Central", 22, 113), "", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l, _ := resolveEvidence([]observation{{tt.a, 1}, {tt.b, 1}})
			if l.City != tt.city || (l.Latitude != nil) != tt.pin || (l.Longitude != nil) != tt.pin {
				t.Errorf("result %+v", l)
			}
		})
	}
}

type timedOut struct{ calls int }

func (s *timedOut) Lookup(context.Context, netip.Addr) (Location, error) {
	s.calls++
	return Location{}, context.DeadlineExceeded
}

func TestEvidenceQueryBudget(t *testing.T) {
	cross, backup := &timedOut{}, &timedOut{}
	chain := NewChain([]*ChainBackend{
		offlineSample("primary", Location{CountryCode: "CN", RegionCode: "GD"}),
		offlineSample("foreign", Location{CountryCode: "CN", City: "Guangzhou"}),
		{Name: "cross", Online: cross, DomesticWeight: 1},
		offlineSample("dbip", Location{CountryCode: "CN", City: "广州"}),
		{Name: "backup", Online: backup, DomesticWeight: 1},
	}, "primary", "foreign", true)
	chain.SetCross("cross", "")
	addr := netip.MustParseAddr("192.0.2.1")
	if got := chain.Lookup(t.Context(), addr); got.City != "Guangzhou" || cross.calls != 1 || backup.calls != 0 {
		t.Fatalf("got %+v, calls %d/%d", got, cross.calls, backup.calls)
	}
	chain.backends[0] = offlineSample("primary", Location{CountryCode: "CN", City: "Shenzhen"})
	if got := chain.Lookup(t.Context(), addr); got.City != "Guangzhou" || cross.calls != 2 || backup.calls > 1 {
		t.Fatalf("got %+v, calls %d/%d", got, cross.calls, backup.calls)
	}
}
