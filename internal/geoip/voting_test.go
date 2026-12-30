package geoip

import (
	"context"
	"errors"
	"net/netip"
	"testing"
)

func TestBranchCityWeights(t *testing.T) {
	// The same source split should favor ip2region with BigDataCloud at home,
	// and the IP2Location/DB-IP pair abroad.
	for _, tc := range []struct{ country, region, a, b, backup, want string }{
		{"CN", "JS", "Zhenjiang", "Nanjing", "bigdatacloud", "Zhenjiang"},
		{"US", "CA", "San Jose", "San Francisco", "bigdatacloud", "San Francisco"},
	} {
		t.Run(tc.country, func(t *testing.T) {
			a := Location{CountryCode: tc.country, RegionCode: tc.region, City: tc.a}
			b := Location{CountryCode: tc.country, RegionCode: tc.region, City: tc.b}
			lat, lon := 10.0, 20.0
			a.Latitude, a.Longitude = &lat, &lon
			c := NewChain([]*ChainBackend{
				offlineSample("ip2region", a), offlineSample("ip2location", b),
				offlineSample("dbip", b), offlineSample(tc.backup, a),
				offlineSample("dbip", b), // a duplicate source must never add a vote
			}, "ip2region", "ip2location", true)
			c.SetCross("ip2location", "ip2region")
			var report LookupReport
			l := c.LookupWithReport(t.Context(), netip.MustParseAddr("192.0.2.5"), &report)
			if l.City != tc.want || (l.Latitude != nil) != (tc.want == tc.a) || len(report.Sources) != 4 || report.Fallback != NoFallback {
				t.Fatalf("got %+v, %+v", l, report)
			}
		})
	}
}

func TestWeightedVoteBoundaries(t *testing.T) {
	vote := func(cc, region, city string, w float64) observation {
		return observation{normalizeEvidence(Location{CountryCode: cc, RegionCode: region, City: city}), w}
	}
	nj := vote("CN", "JS", "Nanjing", 1.2)
	zj := vote("CN", "JS", "Zhenjiang", 1)
	bj := vote("CN", "BJ", "Beijing", 1)
	us := vote("US", "TX", "Austin", 1)
	js := vote("CN", "JS", "", 1)
	empty := observation{}
	for _, tc := range []struct {
		name             string
		votes            []observation
		cc, region, city string
		reason           FallbackReason
	}{
		{"weighted tie", []observation{nj, zj, zj, vote("CN", "JS", "南京", 0.8)}, "CN", "JS", "", CityConflict},
		{"same province different cities", []observation{nj, zj}, "CN", "JS", "", CityConflict},
		{"one heavy vote", []observation{vote("CN", "JS", "Nanjing", 9), zj, zj}, "CN", "JS", "", CityConflict},
		{"one alternate", []observation{js, nj}, "CN", "JS", "", InsufficientEvidence},
		{"unopposed primary", []observation{nj, js, empty}, "CN", "JS", "Nanjing", NoFallback},
		{"province split", []observation{nj, bj, nj, bj}, "CN", "", "", RegionConflict},
		{"province confirmed", []observation{nj, bj, nj}, "CN", "JS", "Nanjing", NoFallback},
		{"province held with two alternatives", []observation{js, bj, bj}, "CN", "JS", "", RegionConflict},
		{"province corrected by three", []observation{js, bj, bj, bj}, "CN", "BJ", "Beijing", NoFallback},
		{"country split", []observation{nj, us, nj, us}, "CN", "", "", CountryConflict},
		{"different country majority", []observation{nj, us, us}, "CN", "", "", CountryConflict},
		{"same country majority", []observation{nj, us, nj}, "CN", "JS", "Nanjing", NoFallback},
		{"empty primary and split", []observation{empty, us, nj}, "", "", "", CountryConflict},
		{"no candidates", []observation{empty, empty}, "", "", "", InsufficientEvidence},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l, reason := resolveEvidence(tc.votes)
			if l.CountryCode != tc.cc || l.RegionCode != tc.region || l.City != tc.city || reason != tc.reason {
				t.Fatalf("result %+v, reason %d", l, reason)
			}
		})
	}
}

type failedLookup struct{}

func (failedLookup) Lookup(context.Context, netip.Addr) (Location, error) {
	return Location{CountryCode: "CN", City: "Nanjing"}, errors.New("request failed")
}

func TestSourceReport(t *testing.T) {
	wait := new(timedOut)
	c := NewChain([]*ChainBackend{
		offlineSample("ip2region", Location{CountryCode: "CN", RegionCode: "JS", City: "Zhenjiang"}),
		offlineSample("ip2location", Location{}),
		{Name: "tencent", Online: wait, DomesticWeight: 1.2},
		{Name: "amap", Online: failedLookup{}, DomesticWeight: 1},
		offlineSample("dbip", Location{CountryCode: "CN", RegionCode: "JS"}),
	}, "ip2region", "ip2location", true)
	c.SetCross("tencent", "ipinfo")
	var report LookupReport
	got := c.LookupWithReport(t.Context(), netip.MustParseAddr("192.0.2.1"), &report)
	if got.City != "Zhenjiang" || wait.calls != 1 || len(report.Sources) != 5 {
		t.Fatalf("result %+v report %+v", got, report)
	}
	want := map[string]SourceStatus{"ip2region": CityAnswer, "ip2location": EmptyAnswer, "tencent": Timeout, "amap": Failure, "dbip": CoarseAnswer}
	for _, s := range report.Sources {
		if v, ok := want[s.Provider]; !ok || v != s.Status {
			t.Errorf("unexpected source %+v", s)
		}
		delete(want, s.Provider)
	}
}
