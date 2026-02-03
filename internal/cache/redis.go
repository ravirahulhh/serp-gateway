package cache

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"serp-proxy/internal/domain"

	"github.com/redis/go-redis/v9"
)

// Redis implements Cache using Redis.
type Redis struct {
	client *redis.Client
}

// NewRedis creates a Redis cache.
func NewRedis(client *redis.Client) *Redis {
	return &Redis{client: client}
}

// Get returns the cached response if present.
func (r *Redis) Get(ctx context.Context, key string) (domain.SearchResponse, bool, error) {
	val, err := r.client.Get(ctx, key).Bytes()
	if err == redis.Nil {
		return domain.SearchResponse{}, false, nil
	}
	if err != nil {
		return domain.SearchResponse{}, false, fmt.Errorf("cache get: %w", err)
	}
	var resp domain.SearchResponse
	if err := json.Unmarshal(val, &resp); err != nil {
		return domain.SearchResponse{}, false, fmt.Errorf("cache decode: %w", err)
	}
	return resp, true, nil
}

// Set stores the response with the given TTL.
func (r *Redis) Set(ctx context.Context, key string, resp domain.SearchResponse, ttl time.Duration) error {
	val, err := json.Marshal(resp)
	if err != nil {
		return fmt.Errorf("cache encode: %w", err)
	}
	if err := r.client.Set(ctx, key, val, ttl).Err(); err != nil {
		return fmt.Errorf("cache set: %w", err)
	}
	return nil
}

// Ensure Redis implements Cache.
var _ Cache = (*Redis)(nil)
