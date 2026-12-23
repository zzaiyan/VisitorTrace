package server

import (
	"strings"

	"github.com/zzaiyan/VisitorTrace/internal/geoip"
	"github.com/zzaiyan/VisitorTrace/internal/store"
)

func recordLocation(r store.PageviewRecord) geoip.Place {
	return geoip.EnglishPlace(r.CountryCode, r.RegionCode, r.City)
}

func geoLabel(lang, value string) string {
	unknown := translate(lang, "unknown")
	if parts := strings.SplitN(value, "|", 3); len(parts) == 3 {
		return geoip.EnglishPlace(parts[0], parts[1], parts[2]).CityLabel(unknown)
	}
	if name := geoip.EnglishCountry(value); name != "" {
		return name
	}
	return unknown
}
