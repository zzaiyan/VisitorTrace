package geoiponline

import (
	"fmt"
	"github.com/zzaiyan/VisitorTrace/internal/geoip"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func TestProviderCitySuffix(t *testing.T) {
	for _, tt := range []struct{ province, raw, want string }{
		{"吉林省", "吉林市", "Jilin"}, {"江西省", "景德镇市", "Jingdezhen"},
	} {
		for _, provider := range []string{"amap", "tencent"} {
			t.Run(provider+"/"+tt.raw, func(t *testing.T) {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if provider == "amap" {
						fmt.Fprintf(w, `{"status":"1","province":%q,"city":%q}`, tt.province, tt.raw)
					} else {
						fmt.Fprintf(w, `{"status":0,"result":{"ad_info":{"nation_code":156,"province":%q,"city":%q}}}`, tt.province, tt.raw)
					}
				}))
				defer srv.Close()
				c, err := New(provider, "sample", time.Second)
				if err != nil {
					t.Fatal(err)
				}
				c.setBaseURL(srv.URL)
				got, err := c.Lookup(t.Context(), netip.MustParseAddr("192.0.2.4"))
				if err != nil || geoip.PostprocessLocation(got).City != tt.want {
					t.Fatalf("result %+v err %v", got, err)
				}
			})
		}
	}
}
