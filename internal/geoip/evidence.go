package geoip

import (
	"math"
	"strings"
)

// Keep HK, MO and TW distinct during comparison. Only the final storage
// representation uses the application's common CN country code.
func territory(value string) string {
	switch cityNameKey(value) {
	case "香港", "香港特别行政区", "香港特別行政區", "hong kong", "hk":
		return "HK"
	case "澳门", "澳門", "澳门特别行政区", "澳門特別行政區", "macau", "macao", "mo":
		return "MO"
	case "台湾", "台灣", "臺灣", "台湾省", "taiwan", "tw":
		return "TW"
	}
	return ""
}

func normalizeEvidence(l Location) Location {
	cc := NormalizeCountryCode(l.CountryCode)
	if !looksLikeISOCountryCode(cc) || cc == "ZZ" || cc == "XX" {
		return Location{}
	}
	l.CountryCode = cc
	l.RegionCode = strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(l.RegionCode)), cc+"-")
	l.RegionName = strings.TrimSpace(l.RegionName)
	l.City = strings.TrimSpace(l.City)
	switch strings.ToLower(l.City) {
	case "-", "0", "unknown", "n/a", "未知", "市辖区":
		l.City = ""
	}
	if cc == "CN" {
		scope := territory(l.RegionCode)
		if scope == "" {
			scope = territory(l.RegionName)
		}
		if scope != "" {
			l.CountryCode = scope
			l.RegionCode = ""
			l.RegionName = ""
		}
	}
	// Early records sometimes stored the full province in the code column.
	if len(l.RegionCode) > 3 {
		if code, name, ok := normalizeRegion(l.CountryCode, l.RegionCode); ok {
			l.RegionCode = code
			if l.RegionName == "" {
				l.RegionName = name
			}
		}
	}
	if code, name, ok := normalizeRegion(l.CountryCode, l.RegionName); ok {
		if l.RegionCode != "" && l.RegionCode != code {
			return Location{CountryCode: l.CountryCode, CountryName: l.CountryName}
		}
		l.RegionCode, l.RegionName = code, name
	}
	// Some providers repeat a province in the city field. Preserve real
	// municipalities and explicitly labelled 吉林市, but never geocode a province.
	if territory(l.City) == "TW" && (l.CountryCode == "CN" || l.CountryCode == "TW") {
		if l.RegionCode == "" && l.RegionName == "" {
			l.CountryCode = "TW"
		}
		l.City = ""
	}
	if l.CountryCode == "CN" {
		if code, name, ok := normalizeRegion("CN", l.City); ok && !isDBIPChinaMunicipality(name) && l.City != "吉林市" && !strings.EqualFold(l.City, "Jilin") {
			if l.RegionCode == "" && l.RegionName == "" {
				l.RegionCode, l.RegionName = code, name
			}
			l.City = ""
		}
		if looksLikeDBIPFinePlace(l.City) && territory(l.City) == "" && !strings.HasSuffix(l.City, "地区") {
			l.City = ""
		}
	}
	if alias, ok := cityAliasFor(l.CountryCode, l.City); ok {
		switch {
		case l.CountryCode == "CN" && alias.CountryCode != "CN":
			if (l.RegionCode != "" && !(alias.CountryCode == "TW" && len(l.RegionCode) == 3)) || l.RegionName != "" {
				l.City = ""
			} else {
				l.CountryCode = alias.CountryCode
				l.City = alias.City
			}
		case l.RegionCode != "" && alias.RegionCode != "" && alias.RegionCode != l.RegionCode:
			// A namesake in another state must not lend its coordinates or region.
			if cc == "CN" && ChineseCity(l.RegionCode, l.City) == "" {
				l.City = ""
			}
		default:
			l.City = alias.City
			if l.RegionCode == "" && alias.RegionCode != "" && l.RegionName == "" {
				l.RegionCode, l.RegionName = alias.RegionCode, alias.RegionName
			}
		}
	} else if l.CountryCode == "HK" || l.CountryCode == "MO" || l.CountryCode == "TW" {
		if a, known := cityAliasFor("CN", l.City); known && a.CountryCode != l.CountryCode {
			l.City = ""
		}
	}
	if cityNameKey(l.City) == "" {
		l.City = ""
	}
	if l.City == "" || !validPoint(l) {
		l.Latitude, l.Longitude = nil, nil
	}
	return l
}

func validPoint(l Location) bool {
	return l.Latitude != nil && l.Longitude != nil && math.Abs(*l.Latitude) <= 90 && math.Abs(*l.Longitude) <= 180 && (*l.Latitude != 0 || *l.Longitude != 0)
}

func storageLocation(l Location) Location {
	switch l.CountryCode {
	case "HK", "MO", "TW":
		if l.RegionCode == "" && l.City == "" {
			l.RegionCode = l.CountryCode
		}
		l.CountryCode = "CN"
	}
	return l
}

func regionKey(l Location) string {
	if l.RegionCode != "" {
		return l.RegionCode
	}
	return cityNameKey(l.RegionName)
}

func cityKey(l Location) string {
	if l.City == "" {
		return ""
	}
	return l.CountryCode + "|" + regionKey(l) + "|" + cityNameKey(l.City)
}

// Coordinates must be a complete pair from the winning group. Use the
// same 80 km limit as the map; disagreeing points leave the city unpinned.
func consensusLocation(group []Location) Location {
	result := group[0]
	for i, l := range group {
		if l.Latitude == nil {
			continue
		}
		for _, other := range group[:i] {
			if other.Latitude != nil && GreatCircleDistanceKm(*l.Latitude, *l.Longitude, *other.Latitude, *other.Longitude) > CityMergeDistanceKm {
				result.Latitude, result.Longitude = nil, nil
				return result
			}
		}
		if result.Latitude == nil {
			result.Latitude, result.Longitude = l.Latitude, l.Longitude
		}
	}
	return result
}

// CityMergeDistanceKm bounds the spread of points identified as one city.
const CityMergeDistanceKm = 80

// GreatCircleDistanceKm measures the distance between two points in degrees.
func GreatCircleDistanceKm(lat1, lon1, lat2, lon2 float64) float64 {
	const earthRadiusKm = 6371.0088
	lat1, lat2 = lat1*math.Pi/180, lat2*math.Pi/180
	dLat := lat2 - lat1
	dLon := (lon2 - lon1) * math.Pi / 180
	sinLat, sinLon := math.Sin(dLat/2), math.Sin(dLon/2)
	a := sinLat*sinLat + math.Cos(lat1)*math.Cos(lat2)*sinLon*sinLon
	return 2 * earthRadiusKm * math.Asin(math.Sqrt(math.Min(1, a)))
}

// resolveEvidence receives one normalized observation per selected provider,
// with the branch primary first. Missing fields abstain at that level.
func resolveEvidence(sources []Location) Location {
	primary := sources[0]
	country := primary.CountryCode
	if country == "" {
		country = majority(sources, func(l Location) string { return l.CountryCode })
		if country == "" {
			// A lone answer can supply a country, but a tie cannot.
			for _, l := range sources {
				if l.CountryCode == "" {
					continue
				}
				if country != "" && country != l.CountryCode {
					return Location{}
				}
				country = l.CountryCode
			}
			return Location{CountryCode: country}
		}
	}
	fallback := Location{CountryCode: country, CountryName: primary.CountryName}
	var same []Location
	conflict := false
	for _, l := range sources {
		if l.CountryCode == "" {
			continue
		}
		if l.CountryCode != country {
			conflict = true
			continue
		}
		same = append(same, l)
	}
	// An explicit province without a city constrains any proposed refinement.
	region := regionKey(primary)
	if primary.City != "" || region == "" {
		region = majority(same, regionKey)
	}
	if region != "" {
		for _, l := range same {
			if regionKey(l) == region {
				fallback.RegionCode, fallback.RegionName = l.RegionCode, l.RegionName
				break
			}
		}
	}
	winner := majority(same, cityKey)
	var group []Location
	for _, l := range same {
		differentCity := l.City != "" && cityKey(l) != cityKey(primary)
		differentRegion := regionKey(l) != "" && regionKey(primary) != "" && regionKey(l) != regionKey(primary)
		if differentCity || differentRegion {
			conflict = true
		}
		if winner != "" && cityKey(l) == winner {
			group = append(group, l)
		}
	}
	if len(group) > 0 {
		city := group[0]
		if region != "" && regionKey(city) != region {
			return fallback
		}
		// Unknown CN locality strings may describe a district or a township.
		if country == "CN" && primary.City == "" && ChineseCity(city.RegionCode, city.City) == "" {
			return fallback
		}
		return consensusLocation(group)
	}
	if primary.City != "" && !conflict {
		return primary
	}
	return fallback
}

// Require corroboration and a strict majority of non-empty observations.
// A large weight from a single provider cannot manufacture agreement.
func majority(sources []Location, key func(Location) string) string {
	counts := map[string]int{}
	total := 0
	for _, l := range sources {
		if k := key(l); k != "" {
			counts[k]++
			total++
		}
	}
	for k, n := range counts {
		if n >= 2 && 2*n > total {
			return k
		}
	}
	return ""
}
