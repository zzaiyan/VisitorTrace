package server

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestMapCacheEnforcesPerSiteAndGlobalLimits(t *testing.T) {
	cache := newMapCache()
	for index := 0; index <= mapCacheMaxSiteEntries; index++ {
		key := fmt.Sprintf("site-a|%03d", index)
		cache.putLocked(mapCacheItem{key: key, siteID: "site-a", body: []byte{byte(index)}})
	}
	cache.putLocked(mapCacheItem{key: "site-b|only", siteID: "site-b", body: []byte("b")})
	if cache.sites["site-a"].entries != mapCacheMaxSiteEntries || cache.sites["site-b"].entries != 1 {
		t.Fatalf("site entry counts = %#v", cache.sites)
	}
	if _, ok := cache.entries["site-a|000"]; ok {
		t.Fatal("oldest Site variant was not evicted")
	}
	if _, ok := cache.entries["site-b|only"]; !ok {
		t.Fatal("another Site was evicted by the per-Site limit")
	}

	large := newMapCache()
	body := make([]byte, 1024*1024)
	for index := 0; index < 33; index++ {
		key := fmt.Sprintf("site-%02d|map", index)
		large.putLocked(mapCacheItem{key: key, siteID: fmt.Sprintf("site-%02d", index), body: body})
	}
	if large.bytes > mapCacheMaxBytes || large.order.Len() != 32 || len(large.sites) != 32 {
		t.Fatalf("global cache = %d bytes, %d entries", large.bytes, large.order.Len())
	}
}

func TestMapCacheExpiresAndCoalescesConcurrentMisses(t *testing.T) {
	cache := newMapCache()
	cache.putLocked(mapCacheItem{key: "site|shared", siteID: "site", body: []byte("expired"), renderedAt: time.Now().Add(-svgCacheTTL)})

	var calls atomic.Int32
	renderStarted := make(chan struct{})
	release := make(chan struct{})
	start := make(chan struct{})
	const workers = 24
	errors := make(chan error, workers)
	var wait sync.WaitGroup
	for index := 0; index < workers; index++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			<-start
			item, err := cache.getOrRender(context.Background(), "site|shared", "site", svgCacheTTL, func() (mapCacheItem, error) {
				if calls.Add(1) == 1 {
					close(renderStarted)
				}
				<-release
				return mapCacheItem{body: []byte("rendered")}, nil
			})
			if err != nil {
				errors <- err
				return
			}
			if string(item.body) != "rendered" {
				errors <- fmt.Errorf("body = %q", item.body)
			}
		}()
	}
	close(start)
	<-renderStarted
	close(release)
	wait.Wait()
	close(errors)
	for err := range errors {
		t.Error(err)
	}
	if calls.Load() != 1 {
		t.Fatalf("render calls = %d, want 1", calls.Load())
	}
}

func TestMapCacheInvalidationRejectsInFlightResult(t *testing.T) {
	cache := newMapCache()
	started := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		_, err := cache.getOrRender(context.Background(), "site|map", "site", svgCacheTTL, func() (mapCacheItem, error) {
			close(started)
			<-release
			return mapCacheItem{body: []byte("stale")}, nil
		})
		done <- err
	}()
	<-started
	cache.deleteSite("site")
	fresh, err := cache.getOrRender(t.Context(), "site|map", "site", widgetCacheTTL, func() (mapCacheItem, error) {
		return mapCacheItem{body: []byte("fresh")}, nil
	})
	if err != nil || string(fresh.body) != "fresh" {
		t.Fatalf("replacement = %q, %v", fresh.body, err)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if string(cache.entries["site|map"].Value.(mapCacheItem).body) != "fresh" {
		t.Fatal("an in-flight result survived Site invalidation")
	}
}

func TestMapCacheSharedTTLAndWriteDuringRender(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newMapCache()
		c.markDirty("no-map")
		if len(c.sites) != 0 {
			t.Fatal("tracking-only site allocated cache state")
		}
		read := func(ttl time.Duration, label string) string {
			item, err := c.getOrRender(t.Context(), "a|map", "a", ttl, func() (mapCacheItem, error) {
				return mapCacheItem{body: []byte(label)}, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			return string(item.body)
		}
		read(svgCacheTTL, "initial")
		time.Sleep(29 * time.Second)
		if read(widgetCacheTTL, "early") != "initial" {
			t.Fatal("widget did not reuse a fresh SVG")
		}
		time.Sleep(time.Second)
		if read(svgCacheTTL, "early") != "initial" || read(widgetCacheTTL, "widget") != "widget" {
			t.Fatal("expected 30s widget TTL, longer SVG TTL")
		}
		time.Sleep(59 * time.Second)
		if read(svgCacheTTL, "early") != "widget" {
			t.Fatal("SVG expired before 60s")
		}
		time.Sleep(time.Second)
		if read(svgCacheTTL, "svg") != "svg" {
			t.Fatal("SVG did not expire at 60s")
		}

		started, release := make(chan struct{}), make(chan struct{})
		go func() {
			_, _ = c.getOrRender(t.Context(), "a|race", "a", widgetCacheTTL, func() (mapCacheItem, error) {
				close(started)
				<-release
				return mapCacheItem{body: []byte("before")}, nil
			})
		}()
		<-started
		c.markDirty("a")
		go func() { time.Sleep(time.Millisecond); close(release) }()
		got, err := c.getOrRender(t.Context(), "a|race", "a", widgetCacheTTL, func() (mapCacheItem, error) {
			return mapCacheItem{body: []byte("after")}, nil
		})
		if err != nil || string(got.body) != "after" {
			t.Fatalf("post-write reader joined stale render: %q, %v", got.body, err)
		}
	})
}

func TestMapCacheSustainedWritesRefreshAtFixedIntervals(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newMapCache()
		var calls atomic.Int32
		read := func(ctx context.Context) (mapCacheItem, error) {
			return c.getOrRender(ctx, "a|map", "a", widgetCacheTTL, func() (mapCacheItem, error) {
				calls.Add(1)
				return mapCacheItem{body: []byte("snapshot")}, nil
			})
		}
		_, _ = read(t.Context())
		c.markDirty("a")
		start := time.Now()
		if item, err := read(t.Context()); err != nil || item.version != 1 || time.Since(start) != 0 {
			t.Fatalf("first refresh was delayed: %v", err)
		}
		c.markDirty("a")
		ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond)
		defer cancel()
		if _, err := read(ctx); err != context.DeadlineExceeded {
			t.Fatalf("waiting reader cancellation: %v", err)
		}
		go func() {
			for range 74 {
				time.Sleep(20 * time.Millisecond)
				c.markDirty("a")
			}
		}()
		for round := 1; round <= 3; round++ {
			for range 24 {
				go func() {
					if _, err := read(t.Context()); err != nil {
						t.Error(err)
					}
				}()
			}
			time.Sleep(mapRefreshInterval)
			synctest.Wait()
			if calls.Load() != int32(2+round) {
				t.Fatalf("round %d: renders = %d", round, calls.Load())
			}
			c.markDirty("a")
		}
	})
}
