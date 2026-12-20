package store

import (
	"context"
	"time"
)

// Activity uses each site's own calendar. Index 6 is today, index 5 yesterday.
type SiteActivity struct {
	ID, Name string
	Days     [7]DailyMetric
	Latest   string
}

func (s *Store) Activity(ctx context.Context, now time.Time) ([]SiteActivity, error) {
	// Include both sides of the date line. Filter the exact seven local days below.
	rows, err := s.DB.QueryContext(ctx, `
        SELECT s.id, s.name, s.timezone, a.local_date, a.pageviews, a.unique_visitors,
               (SELECT MAX(p.occurred_at) FROM pageviews p WHERE p.site_id=s.id)
        FROM sites s LEFT JOIN daily_aggregates a ON a.site_id=s.id AND a.dimension_kind='overall'
          AND a.dimension_value='*' AND a.local_date BETWEEN ? AND ?
        ORDER BY s.created_at,s.id,a.local_date`, now.UTC().AddDate(0, 0, -7).Format(time.DateOnly), now.UTC().AddDate(0, 0, 1).Format(time.DateOnly))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var sites []SiteActivity
	for rows.Next() {
		var id, name, zone string
		var date, latest *string
		var pv, uv *int64
		if err := rows.Scan(&id, &name, &zone, &date, &pv, &uv, &latest); err != nil {
			return nil, err
		}
		if len(sites) == 0 || sites[len(sites)-1].ID != id {
			loc, err := time.LoadLocation(zone)
			if err != nil {
				return nil, err
			}
			site := SiteActivity{ID: id, Name: name}
			for i := range site.Days {
				site.Days[i].Date = now.In(loc).AddDate(0, 0, i-6).Format(time.DateOnly)
			}
			if latest != nil {
				stamp, err := time.Parse(time.RFC3339Nano, *latest)
				if err != nil {
					return nil, err
				}
				site.Latest = stamp.In(loc).Format("2006-01-02 15:04 MST")
			}
			sites = append(sites, site)
		}
		if date != nil {
			site := &sites[len(sites)-1]
			for i, day := range site.Days {
				if day.Date == *date {
					site.Days[i].Pageviews = *pv
					site.Days[i].UniqueVisitors = *uv
					break
				}
			}
		}
	}
	return sites, rows.Err()
}

func (s *Store) SiteOverviews(ctx context.Context) (map[string]SiteOverview, error) {
	rows, err := s.DB.QueryContext(ctx, `
        SELECT s.id, COALESCE(SUM(a.pageviews),0), COALESCE(SUM(a.unique_visitors),0),
               (SELECT COUNT(*) FROM pageviews p WHERE p.site_id=s.id),
               (SELECT MAX(p.occurred_at) FROM pageviews p WHERE p.site_id=s.id), s.timezone
        FROM sites s LEFT JOIN daily_aggregates a ON a.site_id=s.id
          AND a.dimension_kind='overall' AND a.dimension_value='*'
        GROUP BY s.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]SiteOverview)
	for rows.Next() {
		var id, zone string
		var latest *string
		var v SiteOverview
		if err := rows.Scan(&id, &v.Pageviews, &v.UniqueVisitors, &v.PageviewRecords, &latest, &zone); err != nil {
			return nil, err
		}
		if latest != nil {
			loc, err := time.LoadLocation(zone)
			if err != nil {
				return nil, err
			}
			stamp, err := time.Parse(time.RFC3339Nano, *latest)
			if err != nil {
				return nil, err
			}
			v.Latest = stamp.In(loc).Format("2006-01-02 15:04 MST")
		}
		out[id] = v
	}
	return out, rows.Err()
}
