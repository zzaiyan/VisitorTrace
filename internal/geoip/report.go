package geoip

import (
	"context"
	"errors"
	"net/netip"
	"time"
)

const onlineTimeout = 2 * time.Second

// A LookupReport is ephemeral. Never include addresses, locations, response
// bodies or error strings (which may contain the request URL and key).
type LookupReport struct {
	Sources  []SourceResult
	Fallback FallbackReason
}

type FallbackReason uint8

const (
	NoFallback FallbackReason = iota
	InsufficientEvidence
	CountryConflict
	RegionConflict
	CityConflict
)

type SourceResult struct {
	Provider string
	Status   SourceStatus
	Cached   bool
}

type SourceStatus uint8

const (
	EmptyAnswer SourceStatus = iota
	CityAnswer
	CoarseAnswer
	Timeout
	Failure
)

type cachedLookup interface {
	LookupWithCache(context.Context, netip.Addr) (Location, bool, error)
}

// Lookup queries a single selected source. Cache hits count as observations
// but can be distinguished from requests to an external service.
func (b *ChainBackend) Lookup(ctx context.Context, address netip.Addr, report *LookupReport) Location {
	var l Location
	var err error
	result := SourceResult{Provider: b.Name}
	switch {
	case b.Online != nil:
		lookupCtx, cancel := context.WithTimeout(ctx, onlineTimeout)
		defer cancel()
		if client, ok := b.Online.(cachedLookup); ok {
			l, result.Cached, err = client.LookupWithCache(lookupCtx, address)
		} else {
			l, err = b.Online.Lookup(lookupCtx, address)
		}
	case b.Offline != nil:
		l = b.Offline.Lookup(address)
	default:
		return Location{}
	}
	if err != nil {
		l = Location{}
		result.Status = Failure
		if errors.Is(err, context.DeadlineExceeded) {
			result.Status = Timeout
		}
	} else if report != nil {
		normalized := normalizeEvidence(l)
		if normalized.City != "" {
			result.Status = CityAnswer
		} else if normalized.CountryCode != "" {
			result.Status = CoarseAnswer
		}
	}
	if report != nil {
		report.Sources = append(report.Sources, result)
	}
	return l
}
