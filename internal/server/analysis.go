package server

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/zzaiyan/VisitorTrace/internal/store"
)

// Use site-local aggregate keys in record links, including on DST boundaries.
func recordLink(a store.PublicAnalyticsData, kind, value string) string {
	q := url.Values{"site_id": {a.SiteID}, "local_start": {a.StartDate}, "local_end": {a.EndDate}}
	switch kind {
	case "city":
		parts := strings.SplitN(value, "|", 3)
		if len(parts) != 3 {
			return ""
		}
		q.Set("city", parts[2])
		if parts[0] != "" {
			q.Set("country", parts[0])
		}
		if parts[1] != "" {
			q.Set("region", parts[1])
		}
	case "country", "hostname", "browser", "os":
		if value == "unknown" {
			return ""
		}
		q.Set(kind, value)
	case "path":
		q.Set(kind, value)
	}
	return "/admin/records?" + q.Encode()
}

type changeMetric struct {
	Label, Value, Delta, Prior string
	Direction                  string
}

func trafficMetrics(a store.PublicAnalyticsData, lang string) []changeMetric {
	totals := func(days []store.DailyMetric) []float64 {
		var pv, uv, active float64
		for _, day := range days {
			pv += float64(day.Pageviews)
			uv += float64(day.UniqueVisitors)
			if day.Pageviews > 0 {
				active++
			}
		}
		return []float64{pv, uv, pv / float64(max(1, len(days))), active}
	}
	now, prior := totals(a.Daily), totals(a.Previous)
	metrics := make([]changeMetric, 0, 4)
	for i, key := range []string{"pageviews", "uv_total", "daily_average", "active_days"} {
		format := "%.0f"
		if i == 2 {
			format = "%.1f"
		}
		m := changeMetric{Label: translate(lang, key), Value: fmt.Sprintf(format, now[i])}
		if len(a.Previous) > 0 {
			m.Prior = fmt.Sprintf(format, prior[i])
			switch {
			case now[i] > prior[i]:
				m.Direction = "up"
			case now[i] < prior[i]:
				m.Direction = "down"
			}
			switch {
			case prior[i] == now[i]:
				m.Delta = "0%"
			case prior[i] == 0:
				m.Delta = translate(lang, "new_activity")
			default:
				m.Delta = fmt.Sprintf("%+.1f%%", 100*(now[i]-prior[i])/prior[i])
			}
		}
		metrics = append(metrics, m)
	}
	return metrics
}

func periodStart(days []store.DailyMetric) string {
	if len(days) == 0 {
		return ""
	}
	return days[0].Date
}

func periodEnd(days []store.DailyMetric) string {
	if len(days) == 0 {
		return ""
	}
	return days[len(days)-1].Date
}

func retentionGap(site store.Site, start string) bool {
	if site.RetentionUnlimited {
		return false
	}
	loc, err := time.LoadLocation(site.Timezone)
	if err != nil {
		return false
	}
	return start <= time.Now().Add(-time.Duration(site.RetentionDays)*24*time.Hour).In(loc).Format(time.DateOnly)
}

type reportRanking struct {
	Kind, Title, Label, Chart string
	Items                     []store.AnalyticsMetric
}

func rankings(a store.PublicAnalyticsData) []reportRanking {
	return []reportRanking{
		{"path", "path_performance", "path", "path-chart", a.Paths},
		{"hostname", "hostnames", "hostname", "", a.Hostnames},
		{"browser", "browsers", "type", "browser-chart", a.Browsers},
		{"os", "operating_systems", "type", "os-chart", a.OperatingSystems},
		{"country", "countries_regions", "country", "", a.Countries},
		{"city", "cities", "city", "", a.Cities},
	}
}
