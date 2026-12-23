package server

import (
	"testing"

	"github.com/zzaiyan/VisitorTrace/internal/store"
)

func TestRecordLocationLevels(t *testing.T) {
	for _, tt := range []struct {
		lang, cc, region, city string
		want                   recordPlace
	}{
		{"zh-CN", "CN", "CN-JS", "", recordPlace{"", "江苏省", "CN"}},
		{"en", "CN", "LN", "", recordPlace{"", "Liaoning", "CN"}},
		{"zh-CN", "CN", "Hubei", "Wuhan", recordPlace{"武汉", "湖北省", "CN"}},
		{"zh-CN", "CN", "JS", "Suzhou", recordPlace{"苏州", "江苏省", "CN"}},
		{"zh-CN", "CN", "AH", "Suzhou", recordPlace{"宿州", "安徽省", "CN"}},
		{"en", "CN", "GD", "广州市", recordPlace{"Guangzhou", "Guangdong", "CN"}},
		{"zh-CN", "CN", "", "青海省", recordPlace{"", "青海省", "CN"}},
		{"zh-CN", "CN", "GD", "龙岗区", recordPlace{"", "广东省", "CN"}},
		{"en", "US", "CA", "", recordPlace{"", "CA", "US"}},
		{"zh-CN", "CN", "", "", recordPlace{"", "", "CN"}},
		{"en", "", "", "", recordPlace{}},
	} {
		got := recordLocation(tt.lang, store.PageviewRecord{CountryCode: tt.cc, RegionCode: tt.region, City: tt.city})
		if got != tt.want {
			t.Errorf("%+v: got %+v", tt, got)
		}
	}
}
