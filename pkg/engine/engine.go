package engine

import (
	"context"

	"serp-proxy/internal/domain"
)

// Engine performs search and returns unified items.
type Engine interface {
	// Search executes search for the given request and returns items (no unified_rank yet).
	Search(ctx context.Context, req domain.SearchRequest) ([]domain.SearchResultItem, error)
	// Name returns the engine identifier (e.g. "google", "baidu").
	Name() string
}
