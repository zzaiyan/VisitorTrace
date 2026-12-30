package geoip

import (
	"net/netip"
	"testing"
)

func TestChineseProviderCityNames(t *testing.T) {
	for _, tt := range []struct{ province, raw, city string }{
		{"江西省", "景德镇市", "Jingdezhen"}, {"江西省", "景德镇", "Jingdezhen"},
		{"吉林省", "吉林市", "Jilin"}, {"吉林省", "吉林", ""}, {"吉林省", "吉林省", ""},
		{"江苏省", "镇江市", "Zhenjiang"}, {"江苏省", "景德镇市", ""},
		{"广东省", "龙岗区", ""}, {"广东省", "南头镇", ""}, {"江苏省", "昆山县", ""},
	} {
		t.Run(tt.province+tt.raw, func(t *testing.T) {
			local := locationFromIP2Region("中国|" + tt.province + "|" + tt.raw + "|0|CN")
			dbip := Location{CountryCode: "CN", RegionName: tt.province, City: normalizeDBIPCity("CN", tt.raw, tt.province)}
			for _, l := range []Location{local, dbip} {
				if got := PostprocessLocation(l); got.City != tt.city {
					t.Errorf("raw %+v -> %+v, want city %q", l, got, tt.city)
				}
			}
		})
	}
}

func TestSARCityEvidence(t *testing.T) {
	for _, tt := range []struct{ scope, primaryRegion, primaryCity, backupRegion, backupCity, want string }{
		{"HK", "Hong Kong", "Hong Kong", "Kowloon", "香港", "Hong Kong"},
		{"MO", "Macao", "Macao", "Taipa", "澳门", "Macau"},
		{"HK", "Hong Kong", "", "Kowloon", "", ""},
		{"HK", "Hong Kong", "Hong Kong", "Kowloon", "Kowloon", ""},
		{"HK", "Hong Kong", "Central", "Kowloon", "Central", ""},
		{"HK", "Hong Kong", "Hong Kong", "Kowloon", "Macau", ""},
		{"TW", "North", "Central", "South", "Central", ""},
	} {
		t.Run(tt.scope+"/"+tt.primaryCity+"/"+tt.backupCity, func(t *testing.T) {
			point := func(region, city string) Location {
				return Location{CountryCode: tt.scope, RegionName: region, City: city}
			}
			c := NewChain([]*ChainBackend{
				offlineSample("ip2region", Location{CountryCode: "US", City: "Englewood"}),
				offlineSample("ip2location", point(tt.primaryRegion, tt.primaryCity)),
				offlineSample("dbip", point(tt.backupRegion, tt.backupCity)),
			}, "ip2region", "ip2location", true)
			c.SetCross("tencent", "ipinfo")
			got := c.Lookup(t.Context(), netip.MustParseAddr("192.0.2.3"))
			if got.City != tt.want || got.CountryCode != "CN" || (tt.want == "" && got.RegionCode != tt.scope) {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestTerritoryConflictsDoNotPromoteCities(t *testing.T) {
	for _, l := range []Location{
		{CountryCode: "HK", RegionName: "Macau", City: "Hong Kong"},
		{CountryCode: "MO", RegionName: "Hong Kong", City: "Macau"},
		{CountryCode: "CN", RegionCode: "HK", RegionName: "澳门", City: "香港"},
		{CountryCode: "HK", RegionName: "Kowloon", City: "Macao"},
	} {
		if got := PostprocessLocation(l); got.City != "" {
			t.Errorf("conflict %+v -> %+v", l, got)
		}
	}
}
