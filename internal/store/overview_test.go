package store

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func overviewStore(t *testing.T) (*Store, Site) {
	t.Helper()
	st, err := Initialize(t.Context(), filepath.Join(t.TempDir(), "demo.sqlite3"), "hash")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	site, err := st.CreateSite(t.Context(), CreateSiteParams{Name: "Test", Timezone: "Asia/Shanghai", AllowedOrigins: []string{"https://example.org"}})
	if err != nil {
		t.Fatal(err)
	}
	return st, site
}

func TestEveryConnectionEnforcesCascade(t *testing.T) {
	st, site := overviewStore(t)
	ctx := t.Context()
	_, err := st.RecordPageview(ctx, PageviewObservation{SiteID: site.ID, Path: "/", OriginalIP: "192.0.2.1", VisitorDigest: bytes.Repeat([]byte{17}, 32)})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		conn, err := st.DB.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var fk, timeout int
		if err := conn.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fk); err != nil {
			t.Fatal(err)
		}
		if err := conn.QueryRowContext(ctx, "PRAGMA busy_timeout").Scan(&timeout); err != nil {
			t.Fatal(err)
		}
		if fk != 1 || timeout != 5000 {
			t.Fatalf("connection %d: foreign_keys=%d busy_timeout=%d", i, fk, timeout)
		}
		if i < 3 {
			defer conn.Close()
		} else {
			conn.Close()
		}
	}
	if err := st.DeleteSite(ctx, site.ID); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"pageviews", "daily_aggregates", "visitor_registrations", "site_deduplication_rules"} {
		var count int
		if err := st.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table).Scan(&count); err != nil || count != 0 {
			t.Fatalf("%s remaining %d: %v", table, count, err)
		}
	}
}

func TestAnalyticsCoverageAndPagination(t *testing.T) {
	st, site := overviewStore(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 15, 18, 0, 0, 123000000, time.UTC)
	for i := 0; i < 16; i++ {
		stamp := now.Add(time.Duration(i) * 10 * time.Microsecond)
		if i == 15 {
			stamp = now.AddDate(0, 0, 4)
		}
		row := PageviewObservation{SiteID: site.ID, Hostname: "example.org", Path: fmt.Sprintf("/p/%d", i), OccurredAt: stamp, OriginalIP: "192.0.2.1", VisitorDigest: bytes.Repeat([]byte{17}, 32), CountryCode: []string{"US", "FR", "JP", "GB", "CN", "DE", "NL", "ES", "AU", "KR", "FI", "PL", "AT", "IT", "CA", ""}[i], City: fmt.Sprintf("Example%d", i)}
		if i == 15 {
			row.City = ""
		}
		if i < 7 {
			// Use nonzero synthetic points. Providers use (0, 0) for missing coordinates.
			lat, lon := float64(i+1), float64(i+2)
			row.Latitude, row.Longitude = &lat, &lon
		}
		if _, err := st.RecordPageview(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	a, err := st.AdminAnalytics(ctx, site.ID, "2026-12-14", "2026-12-20")
	if err != nil {
		t.Fatal(err)
	}
	if a.CountryCount != 15 || a.CityCount != 15 || a.PathCount != 16 || len(a.Cities) != 12 || len(a.Paths) != 12 || len(a.Countries) != 12 || a.MappedPV != 7 || a.CountryPV != 15 || a.CityPV != 15 {
		t.Fatalf("bad analytics: %+v", a)
	}
	if a.Pageviews != 16 || a.UniqueVisitors != 2 || a.ActiveDays != 2 || len(a.Daily) != 7 || a.Daily[2].Pageviews != 15 || a.Daily[3].Pageviews != 0 || a.Daily[6].Pageviews != 1 {
		t.Fatalf("%+v", a.Daily)
	}
	public, err := st.PublicAnalytics(ctx, site.ID, a.StartDate, a.EndDate)
	if err != nil || public.PathCount != 0 || len(public.Paths) != 0 {
		t.Fatalf("public paths %v %v", public.Paths, err)
	}
	sites, err := st.Activity(ctx, now.AddDate(0, 0, 4))
	if err != nil || len(sites) != 1 || sites[0].Days[6].Pageviews != 1 || sites[0].Days[2].Pageviews != 15 {
		t.Fatalf("dashboard %+v %v", sites, err)
	}
	for _, direction := range []string{"older", "newer"} {
		var cursor *PageviewCursor
		seen := map[int64]bool{}
		for {
			page, err := st.PageviewRecords(ctx, PageviewFilters{SiteID: site.ID}, cursor, direction, 5)
			if err != nil {
				t.Fatal(err)
			}
			for _, item := range page.Records {
				if seen[item.ID] {
					t.Fatalf("duplicate %d", item.ID)
				}
				seen[item.ID] = true
			}
			if !page.More {
				break
			}
			edge := page.Records[len(page.Records)-1]
			if direction == "newer" {
				edge = page.Records[0]
			}
			cursor = &PageviewCursor{OccurredAt: edge.OccurredAt, ID: edge.ID}
		}
		if len(seen) != 16 {
			t.Fatalf("%s found %d records", direction, len(seen))
		}
	}
}

func TestPreviousPeriodAndLocalRecordDates(t *testing.T) {
	st, site := overviewStore(t)
	ctx := t.Context()
	// 16:00 UTC is midnight in Asia/Shanghai. Both sides can round to the
	// same SQLite julianday value, but they belong to different daily reports.
	midnight := time.Date(2026, 3, 1, 16, 0, 0, 0, time.UTC)
	for index, stamp := range []time.Time{midnight.Add(-time.Microsecond), midnight, midnight.Add(time.Hour)} {
		_, err := st.RecordPageview(ctx, PageviewObservation{SiteID: site.ID, OccurredAt: stamp, Hostname: "example.org", Path: "/docs", VisitorDigest: bytes.Repeat([]byte{byte(index)}, 32), OriginalIP: "192.0.2.10"})
		if err != nil {
			t.Fatal(err)
		}
	}
	current, err := st.AdminAnalytics(ctx, site.ID, "2026-03-02", "2026-03-03")
	if err != nil {
		t.Fatal(err)
	}
	prior, err := st.PreviousPeriod(ctx, current)
	if err != nil || len(prior) != 2 || prior[0].Date != "2026-02-28" || prior[0].Pageviews != 0 || prior[1].Date != "2026-03-01" || prior[1].Pageviews != 1 || current.Pageviews != 2 {
		t.Fatalf("prior=%+v current=%+v err=%v", prior, current.Daily, err)
	}
	filters := PageviewFilters{SiteID: site.ID, LocalStart: current.StartDate, LocalEnd: current.EndDate, Path: "/docs"}
	first, err := st.PageviewRecords(ctx, filters, nil, "older", 1)
	if err != nil || len(first.Records) != 1 || !first.More {
		t.Fatalf("first page %+v %v", first, err)
	}
	rec := first.Records[0]
	second, err := st.PageviewRecords(ctx, filters, &PageviewCursor{ID: rec.ID, OccurredAt: rec.OccurredAt}, "older", 1)
	if err != nil || len(second.Records) != 1 || second.More || !second.Records[0].OccurredAt.Equal(midnight) {
		t.Fatalf("second page %+v %v", second, err)
	}
	count := 0
	err = st.ExportPageviewRecords(ctx, filters, func(row PageviewRecord) error {
		if row.LocalDate != "2026-03-02" {
			t.Fatal(row.LocalDate)
		}
		count++
		return nil
	})
	if err != nil || count != 2 {
		t.Fatal(count, err)
	}
}
