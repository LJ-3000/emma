// Package cache provides a caching layer for route lookups.
package cache

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/LJ-3000/emma/internal/domain"
)

// cacheKey is the key for a cached route lookup.
type cacheKey struct {
	method   string
	path     string
	bodyHash string // hex-encoded body hash, or empty for catch-all
}

type cacheEntry struct {
	route     *domain.Route
	fetchedAt time.Time
}

// CachedRepository wraps a RouteRepository with an in-memory cache for route lookups.
type CachedRepository struct {
	inner domain.RouteRepository
	ttl   time.Duration
	mu    sync.RWMutex
	cache map[cacheKey]*cacheEntry
}

// NewCached creates a new cached repository wrapper.
func NewCached(inner domain.RouteRepository, ttl time.Duration) *CachedRepository {
	return &CachedRepository{
		inner: inner,
		ttl:   ttl,
		cache: make(map[cacheKey]*cacheEntry),
	}
}

func makeKey(method, path string, bodyHash []byte) cacheKey {
	return cacheKey{
		method:   method,
		path:     path,
		bodyHash: fmt.Sprintf("%x", bodyHash),
	}
}

// FindRouteByKey looks up a route, using the cache if available.
func (c *CachedRepository) FindRouteByKey(ctx context.Context, method, path string, bodyHash []byte) (*domain.Route, error) {
	key := makeKey(method, path, bodyHash)

	c.mu.RLock()
	entry, ok := c.cache[key]
	c.mu.RUnlock()

	if ok && time.Since(entry.fetchedAt) < c.ttl {
		return entry.route, nil
	}

	route, err := c.inner.FindRouteByKey(ctx, method, path, bodyHash)
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	c.cache[key] = &cacheEntry{route: route, fetchedAt: time.Now()}
	c.mu.Unlock()

	return route, nil
}

// InvalidateRoute removes cache entries for the given method+path (both body-specific and catch-all).
func (c *CachedRepository) InvalidateRoute(method, path string, bodyHash []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()

	// Invalidate the specific key
	delete(c.cache, makeKey(method, path, bodyHash))
	// Also invalidate the catch-all for this method+path
	delete(c.cache, makeKey(method, path, nil))
}

// InvalidateAll clears the entire cache.
func (c *CachedRepository) InvalidateAll() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cache = make(map[cacheKey]*cacheEntry)
}

// Delegated methods pass through to the inner repository.

func (c *CachedRepository) CreateRoute(ctx context.Context, route *domain.Route) (*domain.Route, error) {
	return c.inner.CreateRoute(ctx, route)
}

func (c *CachedRepository) GetRoute(ctx context.Context, id string) (*domain.Route, error) {
	return c.inner.GetRoute(ctx, id)
}

func (c *CachedRepository) ListRoutes(ctx context.Context, filter domain.RouteFilter) ([]domain.Route, error) {
	return c.inner.ListRoutes(ctx, filter)
}

func (c *CachedRepository) UpdateRoute(ctx context.Context, id string, route *domain.Route) (*domain.Route, error) {
	return c.inner.UpdateRoute(ctx, id, route)
}

func (c *CachedRepository) DeleteRoute(ctx context.Context, id string) error {
	return c.inner.DeleteRoute(ctx, id)
}

func (c *CachedRepository) FindDisabledRouteByKey(ctx context.Context, method, path string, bodyHash []byte) (*domain.Route, error) {
	return c.inner.FindDisabledRouteByKey(ctx, method, path, bodyHash)
}

func (c *CachedRepository) CreateRequestLog(ctx context.Context, log *domain.RequestLog) error {
	return c.inner.CreateRequestLog(ctx, log)
}

func (c *CachedRepository) ListRequestLogs(ctx context.Context, filter domain.LogFilter) ([]domain.RequestLog, error) {
	return c.inner.ListRequestLogs(ctx, filter)
}

func (c *CachedRepository) GetRequestLog(ctx context.Context, id string) (*domain.RequestLog, error) {
	return c.inner.GetRequestLog(ctx, id)
}

func (c *CachedRepository) BeginTx(ctx context.Context) (domain.TxRouteRepository, error) {
	return c.inner.BeginTx(ctx)
}
