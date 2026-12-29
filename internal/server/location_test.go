package server

import (
	"strings"
	"testing"

	"github.com/zzaiyan/VisitorTrace/internal/geoip"
	"github.com/zzaiyan/VisitorTrace/internal/store"
)

func TestRecordLocationLevels(t *testing.T) {
	for _, tt := range []struct {
		cc, region, city string
		want             geoip.Place
	}{
		{"CN", "CN-JS", "", geoip.Place{Region: "Jiangsu", Country: "China"}},
		{"CN", "LN", "", geoip.Place{Region: "Liaoning", Country: "China"}},
		{"CN", "Hubei", "武汉市", geoip.Place{City: "Wuhan", Region: "Hubei", Country: "China"}},
		{"CN", "JS", "苏州", geoip.Place{City: "Suzhou", Region: "Jiangsu", Country: "China"}},
		{"CN", "AH", "Suzhou", geoip.Place{City: "Suzhou", Region: "Anhui", Country: "China"}},
		{"CN", "GD", "广州市", geoip.Place{City: "Guangzhou", Region: "Guangdong", Country: "China"}},
		{"CN", "", "青海省", geoip.Place{Region: "Qinghai", Country: "China"}},
		{"CN", "GD", "龙岗区", geoip.Place{Region: "Guangdong", Country: "China"}},
		{"US", "CA", "", geoip.Place{Region: "California", Country: "United States"}},
		{"JP", "13", "東京", geoip.Place{City: "Tokyo", Country: "Japan"}},
		{"CN", "HB", "测试未收录甲乙丙", geoip.Place{Region: "Hubei", Country: "China"}},
		{"CN", "QQ", "测试未收录甲乙丙", geoip.Place{Country: "China"}},
		{"CN", "", "", geoip.Place{Country: "China"}},
		{"", "", "武汉市", geoip.Place{City: "Wuhan"}},
		{"", "", "未收录甲乙丙", geoip.Place{}},
		{"", "", "", geoip.Place{}},
	} {
		got := recordLocation(store.PageviewRecord{CountryCode: tt.cc, RegionCode: tt.region, City: tt.city})
		if got != tt.want {
			t.Errorf("%+v: got %+v", tt, got)
		}
	}
}

func TestEnglishPlaceLabelsAcrossLanguages(t *testing.T) {
	for _, lang := range []string{"zh-CN", "en", "ja"} {
		for key, want := range map[string]string{"CN": "China", "JP": "Japan", "US": "United States", "CN|JS|Suzhou": "Suzhou, Jiangsu", "CN|AH|Suzhou": "Suzhou, Anhui", "CN|HB|武汉市": "Wuhan", "unknown": translate(lang, "unknown"), "CN|GD|未收录甲乙丙": translate(lang, "unknown") + " · Guangdong"} {
			if got := geoLabel(lang, key); got != want {
				t.Errorf("%s %s: %s, want %s", lang, key, got, want)
			}
		}
		p := analyticsChartPoints([]store.MapPoint{{CountryCode: "CN", RegionCode: "GD", City: "未收录甲乙丙", Latitude: 23, Longitude: 113, Pageviews: 4}, {CountryCode: "CN", RegionCode: "JS"}}, lang)
		if len(p) != 1 || p[0].Lat != 23 || p[0].Lon != 113 || p[0].PV != 4 || p[0].Name != translate(lang, "unknown")+" · Guangdong" {
			t.Errorf("unexpected point %+v", p)
		}
	}
	for _, pair := range [][2]string{{"武汉市", "Wuhan"}, {"未收录甲乙丙", "未收录甲乙丙"}} {
		row := pageviewCSVRow(store.PageviewRecord{CountryCode: "CN", RegionCode: "HB", City: pair[0]})
		if len(row) != 18 || strings.Join(row[8:11], "|") != "CN|HB|"+pair[1] {
			t.Errorf("CSV %v", row[8:11])
		}
	}
}

func TestMapLabelsKeepCitiesSeparateFromArea(t *testing.T) {
	for _, tt := range []struct{ cc, region, city, title, area string }{
		{"CN", "GD", "广州市", "Guangzhou", "Guangdong, China"},
		{"CN", "JS", "苏州", "Suzhou", "Jiangsu, China"},
		{"CN", "AH", "宿州", "Suzhou", "Anhui, China"},
		{"CN", "SH", "Shanghai", "Shanghai", "China"},
		{"US", "CA", "San Francisco", "San Francisco", "California, United States"},
		{"US", "NY", "New York", "New York", "United States"},
		{"SG", "SG", "Singapore", "Singapore", ""},
		{"BR", "SP", "São Paulo", "Sao Paulo", "Brazil"},
		{"", "", "Place", "Place", ""},
	} {
		point := store.MapPoint{CountryCode: tt.cc, RegionCode: tt.region, City: tt.city, Latitude: 23, Longitude: 113, Pageviews: 21, UniqueVisitors: 7}
		for _, lang := range []string{"zh-CN", "en", "ja"} {
			got := analyticsChartPoints([]store.MapPoint{point}, lang)
			if len(got) != 1 || got[0].Name != tt.title || got[0].Area != tt.area || got[0].Lon != 113 || got[0].Lat != 23 || got[0].PV != 21 || got[0].UV != 7 {
				t.Errorf("%s: %+v -> %+v", lang, tt, got)
			}
		}
	}
}
