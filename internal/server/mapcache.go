package server

import (
	"container/list"
	"context"
	"errors"
	"strings"
	"sync"
	"time"
)

const (
	widgetCacheTTL         = 30 * time.Second
	svgCacheTTL            = time.Minute
	mapRefreshInterval     = 500 * time.Millisecond
	mapCacheMaxBytes       = 32 * 1024 * 1024
	mapCacheMaxSiteEntries = 256
	publicMapCacheControl  = "public, no-cache, must-revalidate"
)

type mapCache struct {
	mu      sync.Mutex
	entries map[string]*list.Element
	order   *list.List
	sites   map[string]*mapCacheSite
	bytes   int
	flights map[string]*mapCacheFlight
}

type mapCacheSite struct {
	version uint64
	entries int
	flights int
}

// Writes never scan the LRU or allocate state for sites with no maps.
func (c *mapCache) markDirty(siteID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if site := c.sites[siteID]; site != nil {
		site.version++
	}
}

// Administrative changes invalidate even pending renders. New requests
// must neither join an old flight nor let it publish over its replacement.
func (c *mapCache) deleteSite(siteID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, element := range c.entries {
		if element.Value.(mapCacheItem).siteID == siteID {
			c.remove(element)
		}
	}
	for key := range c.flights {
		if strings.HasPrefix(key, siteID+"|") {
			delete(c.flights, key)
		}
	}
	delete(c.sites, siteID)
}

type mapCacheItem struct {
	key          string
	siteID       string
	body         []byte
	etag         string
	renderedAt   time.Time
	refreshAfter time.Time
	version      uint64
}

type mapCacheFlight struct {
	done chan struct{}
	item mapCacheItem
	err  error
}

func newMapCache() *mapCache {
	return &mapCache{
		entries: make(map[string]*list.Element), order: list.New(), sites: make(map[string]*mapCacheSite),
		flights: make(map[string]*mapCacheFlight),
	}
}

func (c *mapCache) siteLocked(siteID string) *mapCacheSite {
	if c.sites[siteID] == nil {
		c.sites[siteID] = &mapCacheSite{}
	}
	return c.sites[siteID]
}

func (c *mapCache) putLocked(item mapCacheItem) {
	if old := c.entries[item.key]; old != nil {
		c.remove(old)
	}
	if len(item.body) > mapCacheMaxBytes {
		return
	}
	c.entries[item.key] = c.order.PushFront(item)
	c.bytes += len(item.body)
	site := c.siteLocked(item.siteID)
	site.entries++
	for site.entries > mapCacheMaxSiteEntries {
		c.remove(c.oldestForSite(item.siteID))
	}
	for c.bytes > mapCacheMaxBytes {
		c.remove(c.order.Back())
	}
}

func (c *mapCache) getOrRender(ctx context.Context, key, siteID string, ttl time.Duration, render func() (mapCacheItem, error)) (mapCacheItem, error) {
	c.mu.Lock()
	site := c.siteLocked(siteID)
	// Wait only for writes committed before this request. Chasing the
	// latest write on every wakeup would starve readers on busy sites.
	required := site.version
	for flight := c.flights[key]; flight != nil; flight = c.flights[key] {
		c.mu.Unlock()
		select {
		case <-ctx.Done():
			return mapCacheItem{}, ctx.Err()
		case <-flight.done:
		}
		if flight.err == nil && flight.item.version >= required {
			return flight.item, nil
		}
		if flight.err != nil && !errors.Is(flight.err, context.Canceled) && !errors.Is(flight.err, context.DeadlineExceeded) {
			return mapCacheItem{}, flight.err
		}
		c.mu.Lock()
		if c.sites[siteID] != site {
			c.mu.Unlock()
			return mapCacheItem{}, context.Canceled
		}
	}

	element := c.entries[key]
	var delay time.Duration
	if element != nil {
		item := element.Value.(mapCacheItem)
		if item.version >= required && time.Since(item.renderedAt) < ttl {
			c.order.MoveToFront(element)
			c.mu.Unlock()
			return item, nil
		}
		delay = time.Until(item.refreshAfter)
	}

	flight := &mapCacheFlight{done: make(chan struct{})}
	c.flights[key] = flight
	site.flights++
	// The first refresh is immediate. Later writes share one timer and
	// a fixed deadline, which cannot be pushed out by more traffic.
	if delay > 0 {
		c.mu.Unlock()
		select {
		case <-ctx.Done():
		case <-time.After(delay):
		}
		c.mu.Lock()
	}
	version := site.version
	current := c.flights[key] == flight
	c.mu.Unlock()

	var item mapCacheItem
	err := ctx.Err()
	if !current {
		err = context.Canceled
	} else if err == nil {
		start := time.Now()
		item, err = render()
		item.key, item.siteID = key, siteID
		item.version, item.renderedAt = version, start
		if element != nil {
			item.refreshAfter = start.Add(mapRefreshInterval)
		}
	}

	c.mu.Lock()
	if c.flights[key] == flight {
		// A write during render leaves this snapshot dirty. It can
		// satisfy older readers only, never a post-write request.
		if err == nil {
			c.putLocked(item)
		}
		delete(c.flights, key)
		site.flights--
		if site.entries == 0 && site.flights == 0 {
			delete(c.sites, siteID)
		}
	}
	flight.item, flight.err = item, err
	close(flight.done)
	c.mu.Unlock()
	return item, err
}

func (c *mapCache) oldestForSite(siteID string) *list.Element {
	for element := c.order.Back(); element != nil; element = element.Prev() {
		if element.Value.(mapCacheItem).siteID == siteID {
			return element
		}
	}
	return nil
}

func (c *mapCache) remove(element *list.Element) {
	item := element.Value.(mapCacheItem)
	delete(c.entries, item.key)
	c.order.Remove(element)
	c.bytes -= len(item.body)
	site := c.sites[item.siteID]
	site.entries--
	if site.entries == 0 && site.flights == 0 {
		delete(c.sites, item.siteID)
	}
}
