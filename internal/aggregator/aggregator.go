package aggregator

import (
	"context"
	"net/url"
	"sort"
	"strings"
	"sync"

	"serp-proxy/internal/domain"
	"serp-proxy/pkg/engine"
)

// EngineRegistry returns an engine by name (e.g. "google", "baidu").
type EngineRegistry interface {
	GetEngine(name string) engine.Engine
}

// Aggregator aggregates results from multiple engines: dedup by URL, score, sort, truncate.
type Aggregator struct {
	registry EngineRegistry
	// Weights: engine name -> w_engine (base weight). Optional; default 1.0.
	EngineWeights map[string]float64
	// WRank is the multiplier for rank score; f(rank) = 1/rank. Optional; default 1.0.
	WRank float64
}

// New creates an Aggregator.
func New(registry EngineRegistry, opts ...Option) *Aggregator {
	a := &Aggregator{
		registry:      registry,
		EngineWeights: map[string]float64{"google": 1.0, "baidu": 1.0, "yandex": 1.0},
		WRank:         1.0,
	}
	for _, o := range opts {
		o(a)
	}
	return a
}

// Option configures the Aggregator.
type Option func(*Aggregator)

// WithEngineWeight sets base weight for an engine.
func WithEngineWeight(name string, w float64) Option {
	return func(a *Aggregator) {
		if a.EngineWeights == nil {
			a.EngineWeights = map[string]float64{}
		}
		a.EngineWeights[name] = w
	}
}

// WithWRank sets the rank score multiplier.
func WithWRank(w float64) Option {
	return func(a *Aggregator) {
		a.WRank = w
	}
}

// Search runs search on requested engines, aggregates, dedups, scores, and returns response.
func (a *Aggregator) Search(ctx context.Context, req domain.SearchRequest) (domain.SearchResponse, error) {
	engines := req.SearchEngines
	if len(engines) == 0 {
		engines = domain.DefaultSearchEngines
	}
	topK := req.TopK
	if topK <= 0 {
		topK = domain.DefaultTopK
	}
	if topK > 50 {
		topK = 50
	}

	// Concurrent search per engine
	type result struct {
		engine string
		items  []domain.SearchResultItem
	}
	var results []result
	var resultsMu sync.Mutex
	var wg sync.WaitGroup
	var firstErr error
	var errMu sync.Mutex
	for _, name := range engines {
		eng := a.registry.GetEngine(name)
		if eng == nil {
			continue
		}
		name := name
		wg.Add(1)
		go func() {
			defer wg.Done()
			items, err := eng.Search(ctx, req)
			if err != nil {
				errMu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				errMu.Unlock()
				return
			}
			resultsMu.Lock()
			results = append(results, result{engine: name, items: items})
			resultsMu.Unlock()
		}()
	}
	wg.Wait()
	if firstErr != nil {
		return domain.SearchResponse{}, firstErr
	}

	// Collect all items with source engine
	var all []domain.SearchResultItem
	usedEngines := make(map[string]bool)
	for _, r := range results {
		usedEngines[r.engine] = true
		all = append(all, r.items...)
	}
	usedList := make([]string, 0, len(usedEngines))
	for _, name := range engines {
		if usedEngines[name] {
			usedList = append(usedList, name)
		}
	}

	// Dedup by normalized URL; keep best snippet/title by engine weight
	byURL := make(map[string]*domain.SearchResultItem)
	for i := range all {
		item := &all[i]
		norm := normalizeURL(item.URL)
		existing, ok := byURL[norm]
		if !ok {
			byURL[norm] = item
			continue
		}
		// Prefer higher engine weight for title/snippet
		wNew := a.EngineWeights[item.SourceEngine]
		wOld := a.EngineWeights[existing.SourceEngine]
		if wNew > wOld {
			byURL[norm] = item
		}
	}
	deduped := make([]*domain.SearchResultItem, 0, len(byURL))
	for _, item := range byURL {
		deduped = append(deduped, item)
	}

	// Score = w_engine + w_rank * f(rank_in_engine), f(rank)=1/rank
	for _, item := range deduped {
		wEngine := a.EngineWeights[item.SourceEngine]
		if wEngine == 0 {
			wEngine = 1.0
		}
		rankScore := 0.0
		if item.RankInEngine > 0 {
			rankScore = 1.0 / float64(item.RankInEngine)
		}
		score := wEngine + a.WRank*rankScore
		if item.Extra == nil {
			item.Extra = map[string]interface{}{"_score": score}
		} else {
			item.Extra["_score"] = score
		}
	}
	// Sort by score desc
	sort.Slice(deduped, func(i, j int) bool {
		si, _ := deduped[i].Extra["_score"].(float64)
		sj, _ := deduped[j].Extra["_score"].(float64)
		return si > sj
	})
	// Truncate to topK and assign unified_rank
	if len(deduped) > topK {
		deduped = deduped[:topK]
	}
	items := make([]domain.SearchResultItem, len(deduped))
	for i, p := range deduped {
		items[i] = *p
		items[i].UnifiedRank = i + 1
	}

	return domain.SearchResponse{
		Query:       req.Query,
		UsedEngines: usedList,
		Items:       items,
	}, nil
}

// normalizeURL strips fragment and normalizes for dedup.
func normalizeURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return strings.TrimSpace(strings.ToLower(raw))
	}
	u.Fragment = ""
	u.RawQuery = strings.TrimSpace(u.RawQuery)
	return strings.ToLower(u.String())
}
