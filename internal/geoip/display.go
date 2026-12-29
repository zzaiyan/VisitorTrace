package geoip

import (
	_ "embed"
	"encoding/json"
	"strings"
	"unicode"
)

//go:generate node ../../tools/generate-country-names.mjs
//go:embed countries.en.json
var countryData []byte

var countryNames map[string]string
var subdivisionNames = map[string]string{}
var namesakes = map[string]bool{}

func indexDisplayNames() {
	if err := json.Unmarshal(countryData, &countryNames); err != nil {
		panic(err)
	}
	for _, aliases := range regionAliases {
		for _, a := range aliases {
			subdivisionNames[a.CountryCode+"-"+a.RegionCode] = latinName(a.RegionName)
		}
	}
	// The most popular alias alone cannot distinguish Suzhou in Jiangsu
	// from Suzhou in Anhui. Keep the existing keys and qualify their labels.
	first := map[string]string{}
	for _, aliases := range cityAliases {
		for _, a := range aliases {
			key := a.CountryCode + "-" + a.RegionCode
			if a.RegionCode != "" && subdivisionNames[key] == "" {
				subdivisionNames[key] = latinName(a.RegionName)
			}
			if prior, ok := first[a.City]; ok && prior != key {
				namesakes[a.City] = true
			}
			first[a.City] = key
		}
	}
}

// Latin-script provider spellings may contain accents. Do not strip them
// or attempt to transliterate names missing from the alias index.
func latinName(s string) string {
	hasLetter := false
	for _, r := range s {
		if unicode.IsLetter(r) {
			if !unicode.Is(unicode.Latin, r) {
				return ""
			}
			hasLetter = true
		}
	}
	if !hasLetter {
		return ""
	}
	return strings.TrimSpace(s)
}

func EnglishCountry(code string) string { return countryNames[NormalizeCountryCode(code)] }

// Place contains presentation labels only. Never use it to key aggregates,
// update stored records or select a provider in the resolution chain.
type Place struct{ City, Region, Country string }

func EnglishPlace(country, region, city string) Place {
	cc := NormalizeCountryCode(country)
	if cc == "" {
		// No country means no safe province inference.
		return Place{City: latinName(NormalizeCityForCountry("", city))}
	}
	loc := normalizeEvidence(Location{CountryCode: cc, RegionCode: region, City: city})
	p := Place{City: latinName(loc.City), Country: EnglishCountry(cc)}
	if loc.CountryCode != cc && cc == "CN" {
		p.Region = map[string]string{"HK": "Hong Kong", "MO": "Macao", "TW": "Taiwan"}[loc.CountryCode]
	} else if loc.RegionCode != "" {
		p.Region = subdivisionNames[loc.CountryCode+"-"+loc.RegionCode]
	}
	if region == "" && namesakes[p.City] && latinName(city) != "" && cc == loc.CountryCode {
		p.Region = ""
	}
	if p.Region == p.City {
		p.Region = ""
	}
	return p
}

// MapLabels always puts the city on the first line. Keep parent names on
// a separate line and omit repeated levels, including known spelling variants.
func (p Place) MapLabels(unknown string) (city, area string) {
	if p.City == "" {
		return p.CityLabel(unknown), ""
	}
	parts := make([]string, 0, 2)
	if p.Region != "" && !strings.EqualFold(p.Region, p.City) && !strings.EqualFold(NormalizeCityForCountry("", p.Region), p.City) {
		parts = append(parts, p.Region)
	}
	if p.Country != "" && !strings.EqualFold(p.Country, p.City) && !strings.EqualFold(p.Country, p.Region) {
		parts = append(parts, p.Country)
	}
	return p.City, strings.Join(parts, ", ")
}

// CityLabel keeps rankings and filter chips compact while disambiguating namesakes.
func (p Place) CityLabel(unknown string) string {
	if p.City == "" {
		parent := p.Region
		if parent == "" {
			parent = p.Country
		}
		if unknown == "" {
			return parent
		}
		if parent != "" {
			return unknown + " · " + parent
		}
		return unknown
	}
	if namesakes[p.City] {
		if p.Region != "" {
			return p.City + ", " + p.Region
		}
		if p.Country != "" {
			return p.City + ", " + p.Country
		}
	}
	return p.City
}
