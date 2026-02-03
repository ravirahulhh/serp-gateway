package cache

import (
	"context"
	"sync"
	"time"

	"serp-proxy/internal/domain"
)

type memoryEntry struct {
	resp    domain.SearchResponse
	expires time.Time
}

// Memory implements Cache with an in-memory map (for testing or when Redis is disabled).
type Memory struct {
	mu    sync.RWMutex
	store map[string]memoryEntry
}

// NewMemory creates an in-memory cache.
func NewMemory() *Memory {
	return &Memory{store: make(map[string]memoryEntry)}
}

// Get returns the cached response if present and not expired.
func (m *Memory) Get(ctx context.Context, key string) (domain.SearchResponse, bool, error) {
	m.mu.RLock()
	ent, ok := m.store[key]
	m.mu.RUnlock()
	if !ok || time.Now().After(ent.expires) {
		if ok {
			m.mu.Lock()
			delete(m.store, key)
			m.mu.Unlock()
		}
		return domain.SearchResponse{}, false, nil
	}
	return ent.resp, true, nil
}

// Set stores the response with the given TTL.
func (m *Memory) Set(ctx context.Context, key string, resp domain.SearchResponse, ttl time.Duration) error {
	m.mu.Lock()
	m.store[key] = memoryEntry{resp: resp, expires: time.Now().Add(ttl)}
	m.mu.Unlock()
	return nil
}

// Ensure Memory implements Cache.
var _ Cache = (*Memory)(nil)
