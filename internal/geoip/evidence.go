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
		scope, namedScope := territory(l.RegionCode), territory(l.RegionName)
		if scope != "" && namedScope != "" && scope != namedScope {
			return Location{CountryCode: cc}
		}
		if scope == "" {
			scope = namedScope
		}
		if scope != "" {
			l.CountryCode = scope
			l.RegionCode = ""
			l.RegionName = ""
		}
	}
	if l.CountryCode == "HK" || l.CountryCode == "MO" {
		for _, value := range []string{l.RegionCode, l.RegionName, l.City} {
			if other := territory(value); other != "" && other != l.CountryCode {
				return Location{CountryCode: l.CountryCode}
			}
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
	// Hong Kong and Macao may have a district or the SAR itself as
	// subdivision. Only collapse it for the explicit, territory-wide city.
	// Preserve all other localities and never infer a city from a region.
	if (l.CountryCode == "HK" || l.CountryCode == "MO") && territory(l.City) == l.CountryCode {
		l.RegionCode, l.RegionName = "", ""
		if l.CountryCode == "HK" {
			l.City = "Hong Kong"
		} else {
			l.City = "Macau"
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

// Each observation comes from a distinct provider. Country and province
// boundaries use independent source counts. Weights only adjudicate cities.
type observation struct {
	Location
	weight float64
}

func resolveEvidence(sources []observation) (Location, FallbackReason) {
	primary := sources[0].Location
	country := primary.CountryCode
	countryKey := func(l Location) string { return l.CountryCode }
	consensus, disputed := scopeMajority(sources, countryKey)
	if country == "" {
		country = consensus
		if country == "" {
			if disputed {
				return Location{}, CountryConflict
			}
			for _, l := range sources {
				if l.CountryCode != "" {
					return Location{CountryCode: l.CountryCode}, InsufficientEvidence
				}
			}
			return Location{}, InsufficientEvidence
		}
	}
	fallback := Location{CountryCode: country, CountryName: primary.CountryName}
	// Keep mainland China and HK/MO/TW separate. District-level answers
	// and differences in provider conventions must not move those boundaries.
	if disputed && country != consensus {
		if !territoryBoundary(country, consensus) {
			if city, ok := scopeCorrection(sources, countryKey, consensus); ok {
				return city, NoFallback
			}
		}
		return fallback, CountryConflict
	}
	var same []observation
	for _, l := range sources {
		if l.CountryCode == country {
			same = append(same, l)
		}
	}

	region, regionDispute := scopeMajority(same, regionKey)
	// Keep an explicit province if the primary supplied no city. Correct
	// a different primary region only with strong, city-level corroboration.
	anchor := regionKey(primary)
	if anchor != "" && primary.City == "" {
		fallback.RegionCode, fallback.RegionName = primary.RegionCode, primary.RegionName
	}
	if regionDispute && (region == "" || (anchor != "" && region != anchor)) {
		if city, ok := scopeCorrection(same, regionKey, region); ok {
			return city, NoFallback
		}
		return fallback, RegionConflict
	}
	if anchor != "" && primary.City == "" {
		region = anchor
	}
	if region != "" {
		for _, l := range same {
			if regionKey(l.Location) == region {
				fallback.RegionCode, fallback.RegionName = l.RegionCode, l.RegionName
				break
			}
		}
	}

	group, cityDispute := cityMajority(same, false)
	if len(group) == 0 && region != "" && provinceBound(sources) == region {
		group = boundedCity(same, region)
	}
	if len(group) > 0 {
		city := group[0]
		if region != "" && regionKey(city) != region {
			return fallback, RegionConflict
		}
		if country == "CN" && (primary.City == "" || cityKey(city) != cityKey(primary)) && ChineseCity(city.RegionCode, city.City) == "" {
			return fallback, InsufficientEvidence
		}
		return consensusLocation(group), NoFallback
	}
	if regionDispute || (region != "" && primary.City != "" && regionKey(primary) != region) {
		return fallback, RegionConflict
	}
	if cityDispute {
		return fallback, CityConflict
	}
	if disputed {
		return fallback, CountryConflict
	}
	// One unchallenged primary remains usable. A lone alternate never
	// supplies a missing city, however high its weight.
	if primary.City != "" {
		return primary, NoFallback
	}
	return fallback, InsufficientEvidence
}

func territoryBoundary(a, b string) bool {
	isChina := func(code string) bool { return code == "CN" || code == "HK" || code == "MO" || code == "TW" }
	return isChina(a) && isChina(b)
}

// Missing fields abstain at that level. A disputed scope must be supported
// by more than half of the sources that identify a scope.
func scopeMajority(sources []observation, key func(Location) string) (string, bool) {
	counts := make(map[string]int)
	total := 0
	for _, l := range sources {
		if k := key(l.Location); k != "" {
			counts[k]++
			total++
		}
	}
	for k, n := range counts {
		if n >= 2 && 2*n > total {
			return k, len(counts) > 1
		}
	}
	return "", len(counts) > 1
}

// City votes are grouped by country, subdivision and city. A close split
// should not be decided by iteration order or by a single heavy vote.
type cityBallot struct {
	group  []Location
	weight float64
}

const voteEpsilon = 1e-9

// A scope correction requires stronger support than a vote inside one scope.
func cityMajority(sources []observation, correctingScope bool) ([]Location, bool) {
	votes := make(map[string]cityBallot)
	var total float64
	count := 0
	for _, s := range sources {
		k := cityKey(s.Location)
		if k == "" {
			continue
		}
		v := votes[k]
		v.group = append(v.group, s.Location)
		v.weight += s.weight
		votes[k] = v
		total += s.weight
		count++
	}
	var best cityBallot
	for _, v := range votes {
		if v.weight > best.weight {
			best = v
		}
	}
	if correctingScope && (len(best.group) < 3 || 2*len(best.group) <= count || 2*best.weight <= total+voteEpsilon) {
		return nil, len(votes) > 1
	}
	if len(best.group) < 2 {
		return nil, len(votes) > 1
	}
	if 2*best.weight > total+voteEpsilon {
		return best.group, len(votes) > 1
	}

	// A fragmented field can hide a clear plurality. Require a unique lead
	// by count, at least 40% of the weight and a 50% lead over every rival.
	if len(best.group) >= 3 && best.weight+voteEpsilon >= 0.4*total {
		winner := cityKey(best.group[0])
		for k, rival := range votes {
			if k != winner && (len(rival.group) >= len(best.group) || best.weight+voteEpsilon < 1.5*rival.weight) {
				return nil, true
			}
		}
		return best.group, true
	}
	return nil, len(votes) > 1
}

// Reversing a primary's scope needs an outright majority, never a plurality.
// Count every city, even those across the disputed boundary. Do not use
// a province-only observation as support for a particular city.
func scopeCorrection(sources []observation, scope func(Location) string, target string) (Location, bool) {
	if target == "" {
		return Location{}, false
	}
	group, _ := cityMajority(sources, true)
	if len(group) == 0 || scope(group[0]) != target {
		return Location{}, false
	}
	city := group[0]
	if city.CountryCode == "CN" && ChineseCity(city.RegionCode, city.City) == "" {
		return Location{}, false
	}
	return consensusLocation(group), true
}

// Only the designated primaries may establish a joint province constraint.
func provinceBound(sources []observation) string {
	if len(sources) < 2 {
		return ""
	}
	a, b := sources[0].Location, sources[1].Location
	if a.City != "" || b.City != "" || a.CountryCode == "" || a.CountryCode != b.CountryCode || regionKey(a) != regionKey(b) {
		return ""
	}
	return regionKey(a)
}

// A matching pair of province-only answers permits refinement by two
// unanimous local city answers, even if outside votes are fragmented.
func boundedCity(sources []observation, region string) []Location {
	var group []Location
	for _, s := range sources {
		if s.City == "" || regionKey(s.Location) != region {
			continue
		}
		if len(group) > 0 && cityKey(s.Location) != cityKey(group[0]) {
			return nil
		}
		group = append(group, s.Location)
	}
	if len(group) < 2 {
		return nil
	}
	return group
}
