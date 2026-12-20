package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

type AnalyticsMetric struct {
	Value          string `json:"value"`
	Pageviews      int64  `json:"pageviews"`
	UniqueVisitors int64  `json:"unique_visitors"`
}

type DailyMetric struct {
	Date           string `json:"date"`
	Pageviews      int64  `json:"pageviews"`
	UniqueVisitors int64  `json:"unique_visitors"`
}

type DeduplicationRuleChange struct {
	EffectiveDate string `json:"effective_date"`
	WindowDays    int    `json:"window_days"`
}

type PublicAnalyticsData struct {
	SiteID                             string
	SiteName                           string
	StartDate                          string
	EndDate                            string
	Pageviews                          int64
	UniqueVisitors                     int64
	CityCount, CountryCount, PathCount int
	CountryPV, CityPV, MappedPV        int64
	MaxDailyPV                         int64
	ActiveDays                         int
	WindowDays                         int
	Daily                              []DailyMetric
	Previous                           []DailyMetric
	Hostnames                          []AnalyticsMetric
	Countries                          []AnalyticsMetric
	Cities                             []AnalyticsMetric
	Browsers                           []AnalyticsMetric
	OperatingSystems                   []AnalyticsMetric
	Paths                              []AnalyticsMetric
	MapPoints                          []MapPoint
	DeduplicationRules                 []DeduplicationRuleChange
}

func (a PublicAnalyticsData) UnknownPV() int64 { return a.Pageviews - a.CountryPV }

type SiteOverview struct {
	Latest          string
	Pageviews       int64
	UniqueVisitors  int64
	PageviewRecords int64
}

func (s *Store) SiteOverview(ctx context.Context, siteID string) (SiteOverview, error) {
	var result SiteOverview
	if err := s.DB.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(pageviews), 0), COALESCE(SUM(unique_visitors), 0)
		FROM daily_aggregates
		WHERE site_id = ? AND dimension_kind = 'overall' AND dimension_value = '*'
	`, siteID).Scan(&result.Pageviews, &result.UniqueVisitors); err != nil {
		return SiteOverview{}, fmt.Errorf("read Site overview: %w", err)
	}
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM pageviews WHERE site_id = ?`, siteID).Scan(&result.PageviewRecords); err != nil {
		return SiteOverview{}, fmt.Errorf("count Pageview Records: %w", err)
	}
	return result, nil
}

func (s *Store) AnalyticsBounds(ctx context.Context, siteID string) (string, string, error) {
	var start, end sql.NullString
	if err := s.DB.QueryRowContext(ctx, `
		SELECT MIN(local_date), MAX(local_date)
		FROM daily_aggregates
		WHERE site_id = ? AND dimension_kind = 'overall' AND dimension_value = '*'
	`, siteID).Scan(&start, &end); err != nil {
		return "", "", fmt.Errorf("read Analytics date bounds: %w", err)
	}
	if !start.Valid || !end.Valid {
		return "", "", nil
	}
	return start.String, end.String, nil
}

func (s *Store) PublicAnalytics(ctx context.Context, siteID, startDate, endDate string) (PublicAnalyticsData, error) {
	site, err := s.GetSite(ctx, siteID)
	if err != nil {
		return PublicAnalyticsData{}, err
	}
	if !site.PublishPublic {
		return PublicAnalyticsData{}, ErrPublicationDisabled
	}
	return s.analyticsData(ctx, site, startDate, endDate, false)
}

func (s *Store) AdminAnalytics(ctx context.Context, siteID, startDate, endDate string) (PublicAnalyticsData, error) {
	site, err := s.GetSite(ctx, siteID)
	if err != nil {
		return PublicAnalyticsData{}, err
	}
	return s.analyticsData(ctx, site, startDate, endDate, true)
}

// PreviousPeriod only reads daily totals. All date arithmetic is on local
// calendar keys, so an offset change never shortens or lengthens the range.
func (s *Store) PreviousPeriod(ctx context.Context, a PublicAnalyticsData) ([]DailyMetric, error) {
	start, err := time.Parse(time.DateOnly, a.StartDate)
	if err != nil {
		return nil, err
	}
	first := start.AddDate(0, 0, -len(a.Daily))
	if first.Year() < 1 {
		return nil, nil
	}
	from, to := first.Format(time.DateOnly), start.AddDate(0, 0, -1).Format(time.DateOnly)
	rows, err := s.readDailyMetrics(ctx, a.SiteID, from, to)
	if err != nil {
		return nil, err
	}
	return calendarDays(from, to, rows), nil
}

func (s *Store) analyticsData(ctx context.Context, site Site, startDate, endDate string, admin bool) (PublicAnalyticsData, error) {
	siteID := site.ID
	var err error
	startDate, endDate, err = analyticsDates(site.Timezone, startDate, endDate)
	if err != nil {
		return PublicAnalyticsData{}, err
	}
	result := PublicAnalyticsData{SiteID: site.ID, SiteName: site.Name, StartDate: startDate, EndDate: endDate}
	// Summary counts cover the entire range, independently of the top lists.
	if err := s.DB.QueryRowContext(ctx, `
		SELECT COUNT(DISTINCT CASE WHEN dimension_kind='country' AND dimension_value != 'unknown' THEN dimension_value END),
		       COALESCE(SUM(CASE WHEN dimension_kind='country' AND dimension_value != 'unknown' THEN pageviews END),0),
		       COUNT(DISTINCT CASE WHEN dimension_kind='path' THEN dimension_value END)
		FROM daily_aggregates WHERE site_id=? AND local_date BETWEEN ? AND ?
		  AND (dimension_kind='country' OR (? AND dimension_kind='path'))
	`, siteID, startDate, endDate, admin).Scan(&result.CountryCount, &result.CountryPV, &result.PathCount); err != nil {
		return PublicAnalyticsData{}, fmt.Errorf("read Analytics coverage: %w", err)
	}
	if err := s.DB.QueryRowContext(ctx, `SELECT window_days FROM site_deduplication_rules
		WHERE site_id=? AND effective_date<=? ORDER BY effective_date DESC LIMIT 1`, siteID, endDate).Scan(&result.WindowDays); err != nil && err != sql.ErrNoRows {
		return PublicAnalyticsData{}, fmt.Errorf("read visitor window: %w", err)
	}
	daily, err := s.readDailyMetrics(ctx, siteID, startDate, endDate)
	if err != nil {
		return PublicAnalyticsData{}, err
	}
	result.ActiveDays = len(daily)
	result.Daily = calendarDays(startDate, endDate, daily)
	for _, day := range daily {
		result.MaxDailyPV = max(result.MaxDailyPV, day.Pageviews)
		result.Pageviews += day.Pageviews
		result.UniqueVisitors += day.UniqueVisitors
	}
	for _, target := range []struct {
		kind string
		out  *[]AnalyticsMetric
	}{
		{kind: "hostname", out: &result.Hostnames},
		{kind: "country", out: &result.Countries},
		{kind: "browser", out: &result.Browsers},
		{kind: "os", out: &result.OperatingSystems},
	} {
		if !admin && target.kind != "country" {
			continue
		}
		items, err := s.readDimensionMetrics(ctx, siteID, startDate, endDate, target.kind)
		if err != nil {
			return PublicAnalyticsData{}, err
		}
		*target.out = items
	}
	observations, err := s.rangeCities(ctx, siteID, startDate, endDate)
	if err != nil {
		return PublicAnalyticsData{}, err
	}
	cities := mergeCities(observations, false)
	result.CityCount = len(cities)
	for _, point := range cities {
		result.CityPV += point.Pageviews
		if len(result.Cities) < 12 {
			result.Cities = append(result.Cities, AnalyticsMetric{Value: point.CountryCode + "|" + point.RegionCode + "|" + point.City, Pageviews: point.Pageviews, UniqueVisitors: point.UniqueVisitors})
		}
	}
	result.MapPoints = mergeCities(observations, true)
	for _, point := range result.MapPoints {
		result.MappedPV += point.Pageviews
	}
	if admin {
		result.Paths, err = s.readDimensionMetrics(ctx, siteID, startDate, endDate, "path")
		if err != nil {
			return PublicAnalyticsData{}, err
		}
		result.DeduplicationRules, err = s.readDeduplicationRuleChanges(ctx, siteID, startDate, endDate)
		if err != nil {
			return PublicAnalyticsData{}, err
		}
	}
	return result, nil
}

func (s *Store) readDeduplicationRuleChanges(ctx context.Context, siteID, startDate, endDate string) ([]DeduplicationRuleChange, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT effective_date, window_days
		FROM site_deduplication_rules
		WHERE site_id = ? AND effective_date != '1970-01-01' AND effective_date BETWEEN ? AND ?
		ORDER BY effective_date
	`, siteID, startDate, endDate)
	if err != nil {
		return nil, fmt.Errorf("read deduplication rule changes: %w", err)
	}
	defer rows.Close()
	var result []DeduplicationRuleChange
	for rows.Next() {
		var change DeduplicationRuleChange
		if err := rows.Scan(&change.EffectiveDate, &change.WindowDays); err != nil {
			return nil, fmt.Errorf("scan deduplication rule change: %w", err)
		}
		result = append(result, change)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate deduplication rule changes: %w", err)
	}
	return result, nil
}

func (s *Store) readRangeMapPoints(ctx context.Context, siteID, startDate, endDate string) ([]MapPoint, error) {
	observations, err := s.rangeCities(ctx, siteID, startDate, endDate)
	if err != nil {
		return nil, err
	}
	return mergeCities(observations, true), nil
}

func (s *Store) rangeCities(ctx context.Context, siteID, startDate, endDate string) ([]cityObservation, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT a.dimension_value, g.latitude, g.longitude, SUM(a.pageviews), SUM(a.unique_visitors)
		FROM daily_aggregates AS a
		LEFT JOIN geo_locations AS g
		  ON g.site_id = a.site_id
		 AND g.dimension_kind = a.dimension_kind
		 AND g.dimension_value = a.dimension_value
		WHERE a.site_id = ? AND a.local_date BETWEEN ? AND ? AND a.dimension_kind = 'city'
		GROUP BY a.dimension_value, g.latitude, g.longitude
		ORDER BY SUM(a.pageviews) DESC, a.dimension_value
	`, siteID, startDate, endDate)
	if err != nil {
		return nil, fmt.Errorf("read date-range map points: %w", err)
	}
	defer rows.Close()
	observations, err := scanCityObservations(rows)
	if err != nil {
		return nil, fmt.Errorf("read date-range map points: %w", err)
	}
	return observations, nil
}

func analyticsDates(timezone, startDate, endDate string) (string, string, error) {
	location, err := time.LoadLocation(timezone)
	if err != nil {
		return "", "", fmt.Errorf("load Site timezone: %w", err)
	}
	now := time.Now().In(location)
	if startDate == "" && endDate == "" {
		return now.AddDate(0, 0, -29).Format(time.DateOnly), now.Format(time.DateOnly), nil
	}
	if startDate == "" || endDate == "" {
		return "", "", fmt.Errorf("analytics start and end dates must be provided together")
	}
	if _, err := time.Parse(time.DateOnly, startDate); err != nil {
		return "", "", fmt.Errorf("invalid analytics start date")
	}
	if _, err := time.Parse(time.DateOnly, endDate); err != nil {
		return "", "", fmt.Errorf("invalid analytics end date")
	}
	if startDate > endDate {
		return "", "", fmt.Errorf("analytics start date must not be after end date")
	}
	return startDate, endDate, nil
}

func (s *Store) readDailyMetrics(ctx context.Context, siteID, startDate, endDate string) ([]DailyMetric, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT local_date, pageviews, unique_visitors
		FROM daily_aggregates
		WHERE site_id = ? AND local_date BETWEEN ? AND ?
		  AND dimension_kind = 'overall' AND dimension_value = '*'
		ORDER BY local_date
	`, siteID, startDate, endDate)
	if err != nil {
		return nil, fmt.Errorf("read daily Analytics metrics: %w", err)
	}
	defer rows.Close()
	result := make([]DailyMetric, 0)
	for rows.Next() {
		var item DailyMetric
		if err := rows.Scan(&item.Date, &item.Pageviews, &item.UniqueVisitors); err != nil {
			return nil, fmt.Errorf("scan daily Analytics metric: %w", err)
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate daily Analytics metrics: %w", err)
	}
	return result, nil
}

func (s *Store) readDimensionMetrics(ctx context.Context, siteID, startDate, endDate, kind string) ([]AnalyticsMetric, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT dimension_value, SUM(pageviews), SUM(unique_visitors)
		FROM daily_aggregates
		WHERE site_id = ? AND local_date BETWEEN ? AND ? AND dimension_kind = ?
		GROUP BY dimension_value
		ORDER BY SUM(pageviews) DESC, dimension_value
		LIMIT 12
	`, siteID, startDate, endDate, kind)
	if err != nil {
		return nil, fmt.Errorf("read %s Analytics metrics: %w", kind, err)
	}
	defer rows.Close()
	result := make([]AnalyticsMetric, 0)
	for rows.Next() {
		var item AnalyticsMetric
		if err := rows.Scan(&item.Value, &item.Pageviews, &item.UniqueVisitors); err != nil {
			return nil, fmt.Errorf("scan %s Analytics metric: %w", kind, err)
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate %s Analytics metrics: %w", kind, err)
	}
	return result, nil
}

// The aggregate keys are already calendar dates in the site's time zone.
func calendarDays(start, end string, rows []DailyMetric) []DailyMetric {
	first, _ := time.Parse(time.DateOnly, start)
	last, _ := time.Parse(time.DateOnly, end)
	days := make([]DailyMetric, 0, len(rows))
	for date := first; !date.After(last); date = date.AddDate(0, 0, 1) {
		day := DailyMetric{Date: date.Format(time.DateOnly)}
		if len(rows) > 0 && rows[0].Date == day.Date {
			day = rows[0]
			rows = rows[1:]
		}
		days = append(days, day)
	}
	return days
}

type PageviewRecord struct {
	ID               int64
	SiteID           string
	SiteName         string
	SiteTimezone     string
	OccurredAt       time.Time
	LocalDate        string
	Hostname         string
	Path             string
	CountryCode      string
	RegionCode       string
	City             string
	Latitude         sql.NullFloat64
	Longitude        sql.NullFloat64
	VisitorDigest    string
	OriginalIP       string
	OperatingSystem  string
	Browser          string
	CollectionMethod string
}

func (s *Store) RecentPageviewRecords(ctx context.Context, siteID string, limit int) ([]PageviewRecord, error) {
	if limit < 1 || limit > 200 {
		limit = 50
	}
	page, err := s.PageviewRecords(ctx, PageviewFilters{SiteID: siteID}, nil, "older", limit)
	if err != nil {
		return nil, err
	}
	return page.Records, nil
}
