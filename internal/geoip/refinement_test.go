package geoip

import (
	"context"
	"net/netip"
	"testing"
)

func TestFragmentedCityVote(t *testing.T) {
	// Exercise a split vote among cities in the same subdivision.
	vote := func(city string, w float64) observation {
		return observation{Location{CountryCode: "US", RegionCode: "WA", City: city}, w}
	}
	a := vote("Seattle", 1)
	b := vote("Tacoma", 1)
	c := vote("Olympia", 1)
	d := vote("Spokane", 1)
	for _, tc := range []struct {
		name     string
		votes    []observation
		expected string
	}{
		{"clear plurality", []observation{a, a, a, b, b, c, d}, "Seattle"},
		{"narrow lead", []observation{a, a, a, b, vote("Tacoma", 1.1), c, d}, ""},
		{"too little weight", []observation{a, a, a, b, b, c, d, vote("Kent", 1)}, ""},
		{"equal count", []observation{a, a, a, vote("Tacoma", .6), vote("Tacoma", .6), vote("Tacoma", .6), c, d}, ""},
		{"only two", []observation{a, a, b, c, d}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for range tc.votes {
				got, _ := resolveEvidence(tc.votes)
				if got.City != tc.expected {
					t.Fatalf("got %+v, want %q", got, tc.expected)
				}
				tc.votes = append(tc.votes[1:], tc.votes[0])
			}
		})
	}
}

func TestCorrectingPrimaryScope(t *testing.T) {
	vote := func(country, region, city string, w float64) observation {
		return observation{normalizeEvidence(Location{CountryCode: country, RegionCode: region, City: city}), w}
	}
	uk := vote("GB", "ENG", "London", 1)
	us := vote("US", "NY", "New York City", 1)
	ca := vote("CA", "ON", "Toronto", 1)
	cn := vote("CN", "GD", "Guangzhou", 1)
	js := vote("CN", "JS", "", 1)
	hk := vote("HK", "", "", 1)
	unknown := vote("CN", "GD", "Unverified Place", 1)
	for _, tc := range []struct {
		name                  string
		votes                 []observation
		country, region, city string
	}{
		{"country correction", []observation{us, uk, ca, uk, uk}, "GB", "ENG", "London"},
		{"count only", []observation{us, uk, vote("CA", "ON", "Toronto", 2.5), uk, uk}, "US", "", ""},
		{"country majority without city", []observation{us, uk, uk, vote("GB", "ENG", "Leeds", 1)}, "US", "", ""},
		{"plurality cannot move country", []observation{us, uk, uk, uk, vote("GB", "ENG", "Leeds", 1), ca, vote("IE", "", "Dublin", 1)}, "US", "", ""},
		{"no mainland crossing", []observation{hk, cn, cn, cn}, "HK", "", ""},
		{"province correction", []observation{js, cn, cn, cn}, "CN", "GD", "Guangzhou"},
		{"unverified locality", []observation{js, unknown, unknown, unknown}, "CN", "JS", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := resolveEvidence(tc.votes)
			if got.CountryCode != tc.country || got.RegionCode != tc.region || got.City != tc.city {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

type recordedLookup struct {
	location Location
	calls    int
}

func (b *recordedLookup) Lookup(context.Context, netip.Addr) (Location, error) {
	b.calls++
	return b.location, nil
}

func TestStagedCityLookup(t *testing.T) {
	addr := netip.MustParseAddr("192.0.2.6")
	province := Location{CountryCode: "CN", RegionCode: "ZJ"}
	hz := Location{CountryCode: "CN", RegionCode: "ZJ", City: "Hangzhou"}
	nb := Location{CountryCode: "CN", RegionCode: "ZJ", City: "Ningbo"}
	rival := Location{CountryCode: "CN", RegionCode: "JS", City: "Nanjing"}
	for _, tc := range []struct {
		name          string
		first, second Location
		w1, w2        float64
		expected      string
		wantCalls     int
	}{
		{"strong corroboration stops", hz, nb, 1.2, 1, "Hangzhou", 1},
		{"wait for stronger source", hz, nb, 1, 1.2, "", 2},
		{"wait for equal source", hz, nb, 1, 1, "", 2},
		{"in-province split", nb, hz, 1.2, 1, "", 2},
		{"missing then corroborated", Location{}, hz, 1, 1, "Hangzhou", 2},
		{"no corroboration", Location{}, Location{}, 1, 1, "", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, b, excluded := &recordedLookup{location: tc.first}, &recordedLookup{location: tc.second}, &recordedLookup{}
			c := NewChain([]*ChainBackend{
				offlineSample("primary", province), offlineSample("cross", province), offlineSample("foreign", rival),
				{Name: "first", Online: a, DomesticWeight: tc.w1}, {Name: "first", Online: a, DomesticWeight: tc.w1},
				{Name: "excluded", Online: excluded, ForeignWeight: 1},
				{Name: "second", Online: b, DomesticWeight: tc.w2}, offlineSample("dbip", hz),
			}, "primary", "foreign", true)
			c.SetCross("cross", "other")
			var report LookupReport
			got := c.LookupWithReport(t.Context(), addr, &report)
			if got.City != tc.expected || got.RegionCode != "ZJ" || a.calls != 1 || a.calls+b.calls != tc.wantCalls || excluded.calls != 0 || len(report.Sources) != 4+tc.wantCalls {
				t.Fatalf("location %+v, lookups %d/%d, report %+v", got, a.calls, b.calls, report)
			}
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			got = c.LookupWithReport(ctx, addr, &report)
			if got.City != "" || got.RegionCode != "ZJ" || a.calls+b.calls != tc.wantCalls || len(report.Sources) != 4 {
				t.Fatalf("cancelled lookup %+v %+v", got, report)
			}
		})
	}
}
