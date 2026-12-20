package main

import (
	"context"
	"crypto/sha256"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/zzaiyan/VisitorTrace/internal/config"
	"github.com/zzaiyan/VisitorTrace/internal/store"
)

type demoCity struct {
	country string
	region  string
	city    string
	lat     float64
	lon     float64
	os      string
	browser string
}

var demoCities = []demoCity{
	{country: "CN", region: "BJ", city: "Beijing", lat: 39.9042, lon: 116.4074, os: "Windows", browser: "Chrome"},
	{country: "CN", region: "SH", city: "Shanghai", lat: 31.2304, lon: 121.4737, os: "macOS", browser: "Safari"},
	{country: "CN", region: "GD", city: "Guangzhou", lat: 23.1291, lon: 113.2644, os: "Android", browser: "Chrome Mobile"},
	{country: "JP", region: "13", city: "Tokyo", lat: 35.6762, lon: 139.6503, os: "iOS", browser: "Safari Mobile"},
	{country: "KR", region: "11", city: "Seoul", lat: 37.5665, lon: 126.9780, os: "Windows", browser: "Edge"},
	{country: "SG", region: "SG", city: "Singapore", lat: 1.3521, lon: 103.8198, os: "Linux", browser: "Firefox"},
	{country: "GB", region: "ENG", city: "London", lat: 51.5074, lon: -0.1278, os: "macOS", browser: "Safari"},
	{country: "FR", region: "IDF", city: "Paris", lat: 48.8566, lon: 2.3522, os: "Windows", browser: "Chrome"},
	{country: "US", region: "NY", city: "New York", lat: 40.7128, lon: -74.0060, os: "Windows", browser: "Chrome"},
	{country: "US", region: "CA", city: "San Francisco", lat: 37.7749, lon: -122.4194, os: "macOS", browser: "Firefox"},
	{country: "CA", region: "ON", city: "Toronto", lat: 43.6532, lon: -79.3832, os: "Windows", browser: "Edge"},
	{country: "AU", region: "NSW", city: "Sydney", lat: -33.8688, lon: 151.2093, os: "iOS", browser: "Safari Mobile"},
	{"BR", "SP", "São Paulo", -23.55, -46.63, "Android", "Chrome"},
	{"ZA", "WC", "Cape Town", -33.92, 18.42, "Linux", "Firefox"},
	{"KE", "30", "Nairobi", -1.28, 36.82, "Android", "Chrome"},
	{"IN", "KA", "Bengaluru", 12.97, 77.59, "Windows", "Chrome"},
	{"MX", "CMX", "Mexico City", 19.43, -99.13, "iOS", "Safari"},
	{"DE", "BE", "Berlin", 52.52, 13.41, "Linux", "Firefox"},
	{"TR", "34", "Istanbul", 41.01, 28.98, "Windows", "Edge"},
	{"ID", "JK", "Jakarta", -6.2, 106.85, "Android", "Chrome"},
	{"CN", "SC", "Chengdu", 30.57, 104.07, "macOS", "Safari"},
	{"US", "TX", "Austin", 30.27, -97.74, "macOS", "Chrome"},
}

func main() {
	fs := flag.NewFlagSet("seed-demo", flag.ExitOnError)
	configPath := fs.String("config", config.DefaultConfigPath(), "protected config path")
	siteID := fs.String("site-id", "", "Site ID to seed")
	fs.Parse(os.Args[1:])

	cfg, err := config.Load(*configPath)
	if err != nil {
		fail(err)
	}
	ctx := context.Background()
	st, err := store.OpenExisting(ctx, cfg.DatabasePath)
	if err != nil {
		fail(err)
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		fail(err)
	}
	id := *siteID
	if id == "" {
		sites, err := st.ListSites(ctx)
		if err != nil {
			fail(err)
		}
		if len(sites) != 1 {
			fail(fmt.Errorf("--site-id is required when the database contains %d Sites", len(sites)))
		}
		id = sites[0].ID
	}
	site, err := st.GetSite(ctx, id)
	if err != nil {
		fail(err)
	}
	zone, err := time.LoadLocation(site.Timezone)
	if err != nil {
		fail(err)
	}
	now := time.Now().In(zone)
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, zone)
	// A stable mix of first visits and repeat views makes both series visible.
	counts := []int{8, 12, 9, 14, 17, 13, 18, 21, 16, 12, 15, 18, 15, 22, 29, 24, 17, 21, 20, 25, 19, 18, 23, 25, 20, 27, 32, 24, 31, 28}
	seeded := 0
	for day, views := range counts {
		start := midnight.AddDate(0, 0, day-len(counts)+1)
		end := start.AddDate(0, 0, 1)
		if end.After(now) {
			end = now
		}
		unique := views * (54 + day*11%25) / 100
		for repeat := 0; repeat < views; repeat++ {
			index := (day*7 + repeat%unique) % len(demoCities)
			city := demoCities[index]
			digest := sha256.Sum256([]byte(fmt.Sprintf("visitortrace-demo-%s-%d", id, index)))
			occurredAt := start.Add(end.Sub(start) * time.Duration(repeat+1) / time.Duration(views+1))
			observation := store.PageviewObservation{
				SiteID:          id,
				Hostname:        []string{"www.example.com", "blog.example.com"}[index%2],
				OccurredAt:      occurredAt,
				Path:            demoPath(index, repeat),
				CountryCode:     city.country,
				RegionCode:      city.region,
				City:            city.city,
				Latitude:        floatPointer(city.lat),
				Longitude:       floatPointer(city.lon),
				VisitorDigest:   digest[:],
				OriginalIP:      demoIP(index),
				OperatingSystem: city.os,
				Browser:         city.browser,
			}
			if _, err := st.RecordPageview(ctx, observation); err != nil {
				fail(err)
			}
			seeded++
		}
	}
	fmt.Printf("seeded %d demo Pageviews into Site %s\n", seeded, id)
}

func demoPath(cityIndex, repeat int) string {
	paths := []string{"/", "/research", "/blog/visitortrace", "/about"}
	return paths[(cityIndex+repeat)%len(paths)]
}

func demoIP(cityIndex int) string {
	return fmt.Sprintf("192.0.2.%d", cityIndex+1)
}

func floatPointer(value float64) *float64 {
	return &value
}

func fail(err error) {
	_, _ = fmt.Fprintf(os.Stderr, "seed-demo: %v\n", err)
	os.Exit(1)
}
