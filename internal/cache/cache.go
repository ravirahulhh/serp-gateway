package cache

import (
	"context"
	"time"

	"serp-proxy/internal/domain"
)

// Cache stores and retrieves search responses by key.
type Cache interface {
	Get(ctx context.Context, key string) (domain.SearchResponse, bool, error)
	Set(ctx context.Context, key string, resp domain.SearchResponse, ttl time.Duration) error
}
