package geoip

import (
	"context"
	"net/netip"
	"strings"
)

// OnlineLookup is the minimal query interface online GeoIP clients satisfy.
type OnlineLookup interface {
	Lookup(context.Context, netip.Addr) (Location, error)
}

// ChainBackend is one queryable backend with branch-specific city weights.
// A positive weight enables a source for that branch. Each enabled source
// contributes at most one observation to a decision.
type ChainBackend struct {
	Name           string
	Offline        *Resolver
	Online         OnlineLookup
	DomesticWeight float64
	ForeignWeight  float64
}

// DefaultChainWeights retains the per-branch weights calibrated on the
// 285-address cross-validation and the 13 authoritatively verified samples.
// Domestic weights apply to the CN/HK/TW/MO branch; zero excludes a backend
// from additional queries for that branch (for example Amap abroad).
func DefaultChainWeights(name string) (domestic, foreign float64) {
	switch name {
	case "ipinfo":
		return 1.2, 1.2
	case "tencent":
		return 1.2, 0
	case "ip2region":
		return 1.1, 0.3
	case "ip2location":
		return 1.0, 1.0
	case "bigdatacloud":
		return 1.0, 0.3
	case "amap":
		return 1.0, 0
	case "dbip":
		return 0.5, 0.5
	default:
		return 1.0, 1.0
	}
}

// Chain routes addresses through domestic and foreign primaries. With a
// second primary in each branch it cross-checks cities and votes on conflicts.
// Numeric ISO codes and HK/TW/MO are normalized at the output.
type Chain struct {
	backends             []*ChainBackend
	domesticID           string
	foreignID            string
	domesticCrossID      string
	foreignCrossID       string
	crossConfigured      bool
	greaterChinaDomestic bool
}

// NewChain builds the resolution chain. domestic and foreign name the
// primary backends for each branch. When greaterChinaDomestic is true,
// addresses that the domestic library labels CN and the foreign library
// labels HK/TW/MO stay on the domestic branch; otherwise they route to
// the foreign branch for ISO-accurate handling.
func NewChain(backends []*ChainBackend, domestic, foreign string, greaterChinaDomestic bool) *Chain {
	return &Chain{backends: backends, domesticID: domestic, foreignID: foreign, greaterChinaDomestic: greaterChinaDomestic}
}

// SetCross selects the second backend used to check each branch's primary.
// An empty name means that branch has no cross-checking backend.
func (c *Chain) SetCross(domestic, foreign string) {
	c.domesticCrossID, c.foreignCrossID = domestic, foreign
	c.crossConfigured = true
}

// SetDomestic attaches or replaces the domestic-branch offline resolver.
func (c *Chain) SetDomestic(resolver *Resolver) {
	if backend := c.backend(c.domesticID); backend != nil {
		backend.Offline = resolver
		return
	}
	domestic, foreign := DefaultChainWeights(c.domesticID)
	c.backends = append(c.backends, &ChainBackend{Name: c.domesticID, Offline: resolver, DomesticWeight: domestic, ForeignWeight: foreign})
}

// SetForeign attaches or replaces the foreign-branch offline resolver.
func (c *Chain) SetForeign(resolver *Resolver) {
	if backend := c.backend(c.foreignID); backend != nil {
		backend.Offline = resolver
		return
	}
	domestic, foreign := DefaultChainWeights(c.foreignID)
	c.backends = append(c.backends, &ChainBackend{Name: c.foreignID, Offline: resolver, DomesticWeight: domestic, ForeignWeight: foreign})
}

// SetBackup attaches an offline resolver that participates in conflict votes.
func (c *Chain) SetBackup(name string, resolver *Resolver) {
	if backend := c.backend(name); backend != nil {
		backend.Offline = resolver
		return
	}
	domestic, foreign := DefaultChainWeights(name)
	c.backends = append(c.backends, &ChainBackend{Name: name, Offline: resolver, DomesticWeight: domestic, ForeignWeight: foreign})
}

func (c *Chain) backend(name string) *ChainBackend {
	for _, backend := range c.backends {
		if backend.Name == name {
			return backend
		}
	}
	return nil
}

// Available reports whether any selected backend can currently answer a lookup.
func (c *Chain) Available() bool {
	if c == nil {
		return false
	}
	for _, backend := range c.backends {
		if backend.Offline != nil || backend.Online != nil {
			return true
		}
	}
	return false
}

// routeDomestic decides the branch from the two primaries: when
// both indicate China (or the foreign library has no data), the address
// goes to the domestic branch. When the domestic library labels an address
// CN but the foreign library labels it HK/TW/MO, the greaterChinaDomestic
// flag decides. Any other disagreement trusts the foreign library's ISO
// code, which our cross-validation showed is more reliable for non-CN
// routing than the domestic library's country field.
func (c *Chain) routeDomestic(domestic, foreign Location) bool {
	domesticCN := NormalizeCountryCode(domestic.CountryCode) == "CN"
	foreignCC := NormalizeCountryCode(foreign.CountryCode)
	switch {
	case domesticCN && foreignCC == "":
		return true
	case domesticCN && foreignCC == "CN":
		return true
	case domesticCN && (foreignCC == "HK" || foreignCC == "TW" || foreignCC == "MO"):
		return c.greaterChinaDomestic
	case domesticCN:
		return false
	case foreignCC == "CN":
		return true
	default:
		return false
	}
}

// Lookup resolves one address through the selected branch and, where
// configured, cross-checks it against a second primary.
func (c *Chain) Lookup(ctx context.Context, address netip.Addr) Location {
	return c.LookupWithReport(ctx, address, nil)
}

// LookupWithReport runs the same lookup and optionally records its outcomes.
func (c *Chain) LookupWithReport(ctx context.Context, address netip.Addr, report *LookupReport) Location {
	if report != nil {
		*report = LookupReport{Sources: report.Sources[:0]}
	}
	// A timeout or miss is also a result for this lookup. Never send the same
	// address to a backend twice while routing, cross-checking and voting.
	answers := make(map[string]Location)
	query := func(ctx context.Context, name string) Location {
		if l, ok := answers[name]; ok {
			return l
		}
		var l Location
		if b := c.backend(name); b != nil && (b.Online == nil || ctx.Err() == nil) {
			l = b.Lookup(ctx, address, report)
		}
		answers[name] = l
		return l
	}
	foreign := query(ctx, c.foreignID)
	single := c.crossConfigured && c.domesticCrossID == "" && c.foreignCrossID == ""
	if single {
		switch NormalizeCountryCode(foreign.CountryCode) {
		case "", "CN", "HK", "MO", "TW":
		default:
			return PostprocessLocation(foreign)
		}
	}
	local := query(ctx, c.domesticID)
	domestic := c.routeDomestic(local, foreign)
	primaryID, crossID := c.foreignID, c.foreignCrossID
	other := local
	if domestic {
		primaryID, crossID, other = c.domesticID, c.domesticCrossID, foreign
	}
	rawPrimary := query(ctx, primaryID)
	primary := normalizeEvidence(rawPrimary)
	if single {
		if primary.CountryCode == "" {
			return PostprocessLocation(other)
		}
		return storageLocation(primary)
	}
	if !c.crossConfigured {
		for _, b := range c.backends {
			if b.Name != primaryID && b.Online != nil && b.weight(domestic) > 0 {
				crossID = b.Name
				break
			}
		}
	}
	rawCross := query(ctx, crossID)
	cross := normalizeEvidence(rawCross)
	if crossID != primaryID && primary.City != "" && cityKey(primary) == cityKey(cross) {
		return storageLocation(consensusLocation([]Location{primary, cross}))
	}

	// Use all eligible local databases and routing answers before making
	// additional network requests. Keep the configured order for online sources.
	vote := func(id string, l Location) observation {
		w := 1.0
		if b := c.backend(id); b != nil && b.weight(domestic) > 0 {
			w = b.weight(domestic)
		}
		return observation{l, w}
	}
	// Preserve both primary slots even when the cross-check is absent.
	// A backup must never count as a second primary.
	sources := []observation{vote(primaryID, primary), {}}
	if crossID != primaryID {
		sources[1] = vote(crossID, cross)
	}
	seen := map[string]bool{primaryID: true, crossID: true}
	var pending []*ChainBackend
	for _, b := range c.backends {
		if seen[b.Name] || b.weight(domestic) <= 0 {
			continue
		}
		seen[b.Name] = true
		if _, asked := answers[b.Name]; !asked && b.Online != nil {
			pending = append(pending, b)
			continue
		}
		sources = append(sources, observation{normalizeEvidence(query(ctx, b.Name)), b.weight(domestic)})
	}

	location, reason := resolveEvidence(sources)
	for i, b := range pending {
		if ctx.Err() != nil || enoughEvidence(location, sources, pending[i:], domestic) {
			break
		}
		if i == 0 {
			// Bound the entire backup stage to two full timeout windows.
			// Fast lookups can use all remaining providers within this budget.
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, 2*onlineTimeout)
			defer cancel()
		}
		sources = append(sources, observation{normalizeEvidence(query(ctx, b.Name)), b.weight(domestic)})
		location, reason = resolveEvidence(sources)
	}
	if report != nil {
		report.Fallback = reason
	}
	return storageLocation(location)
}

// A provisional winner may lose the next vote. Stop early on agreement,
// or on a bounded city only once the strongest remaining provider has
// less weight than a source supporting that city.
func enoughEvidence(city Location, sources []observation, pending []*ChainBackend, domestic bool) bool {
	if city.City == "" {
		return false
	}
	bound := provinceBound(sources)
	region, key := regionKey(city), cityKey(city)
	support := 0
	var strongest float64
	outside := false
	for _, s := range sources {
		if s.CountryCode == "" {
			continue
		}
		if s.CountryCode != city.CountryCode {
			return false
		}
		if k := regionKey(s.Location); k != "" && k != region {
			if bound == "" || bound != region {
				return false
			}
			outside = true
			continue
		}
		if s.City == "" {
			continue
		}
		if cityKey(s.Location) != key {
			return false
		}
		support++
		strongest = max(strongest, s.weight)
	}
	if outside {
		for _, b := range pending {
			if b.weight(domestic) >= strongest {
				return false
			}
		}
	}
	return support >= 2
}

func (b *ChainBackend) weight(domestic bool) float64 {
	if domestic {
		return b.DomesticWeight
	}
	return b.ForeignWeight
}

// isoNumericCountries maps the numeric ISO 3166-1 codes some services
// return onto the alpha-2 codes VisitorTrace stores.
var isoNumericCountries = map[string]string{
	"156": "CN", "840": "US", "392": "JP", "410": "KR", "826": "GB", "276": "DE",
	"250": "FR", "036": "AU", "36": "AU", "124": "CA", "643": "RU", "356": "IN",
	"158": "TW", "344": "HK", "446": "MO", "702": "SG", "458": "MY", "360": "ID",
	"608": "PH", "764": "TH", "398": "KZ", "104": "MM", "524": "NP", "144": "LK",
	"116": "KH", "418": "LA", "496": "MN", "364": "IR", "400": "JO", "634": "QA",
	"414": "KW", "484": "MX", "032": "AR", "076": "BR", "710": "ZA", "818": "EG",
}

// NormalizeCountryCode maps numeric ISO codes to alpha-2 and upper-cases
// the result; anything unrecognized is returned unchanged.
func NormalizeCountryCode(value string) string {
	value = strings.TrimSpace(value)
	if code, ok := isoNumericCountries[value]; ok {
		return code
	}
	return strings.ToUpper(value)
}

// PostprocessLocation unifies country and city labels before they are stored.
func PostprocessLocation(location Location) Location {
	return storageLocation(normalizeEvidence(location))
}
