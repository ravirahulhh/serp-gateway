package api

import (
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"serp-proxy/internal/aggregator"
	"serp-proxy/internal/cache"
	"serp-proxy/internal/domain"
)

// Handler holds cache, aggregator, and cache TTL for search.
type Handler struct {
	Cache      cache.Cache
	Aggregator *aggregator.Aggregator
	CacheTTL   time.Duration
}

// NewHandler creates a search API handler.
func NewHandler(c cache.Cache, agg *aggregator.Aggregator, cacheTTL time.Duration) *Handler {
	return &Handler{Cache: c, Aggregator: agg, CacheTTL: cacheTTL}
}

// Health godoc
//
//	@Summary		Health check
//	@Description	Returns service health status.
//	@Tags			health
//	@Produce		json
//	@Success		200	{object}	map[string]string	"status: ok"
//	@Router			/health [get]
func (h *Handler) Health(c *gin.Context) {
	c.JSON(200, gin.H{"status": "ok"})
}

// Ready godoc
//
//	@Summary		Readiness check
//	@Description	Returns service readiness status.
//	@Tags			health
//	@Produce		json
//	@Success		200	{object}	map[string]string	"status: ready"
//	@Router			/ready [get]
func (h *Handler) Ready(c *gin.Context) {
	c.JSON(200, gin.H{"status": "ready"})
}

// Search godoc
//
//	@Summary		Search
//	@Description	Unified search across configured engines. Optional cache and top_k (1-50).
//	@Tags			search
//	@Accept			json
//	@Produce		json
//	@Param			body	body		SearchRequestDTO	true	"Search request"
//	@Success		200		{object}	SearchResponseDTO	"Search results"
//	@Failure		400		{object}	map[string]string	"Invalid request"
//	@Failure		500		{object}	map[string]string	"Server error"
//	@Router			/search [post]
func (h *Handler) Search(c *gin.Context) {
	var body SearchRequestDTO
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request: " + err.Error()})
		return
	}
	req := domain.SearchRequest{
		Query:         body.Query,
		Language:      body.Language,
		Country:       body.Country,
		TopK:          body.TopK,
		SearchEngines: body.SearchEngines,
	}
	if req.TopK <= 0 {
		req.TopK = domain.DefaultTopK
	}
	if req.TopK > 50 {
		req.TopK = 50
	}
	if req.TopK < 1 {
		req.TopK = 1
	}
	log.Printf("[search] request: query=%q top_k=%d search_engines=%v", req.Query, req.TopK, req.SearchEngines)

	key := cache.Key(req)
	if h.Cache != nil {
		if resp, ok, err := h.Cache.Get(c.Request.Context(), key); err == nil && ok {
			dto := toResponseDTO(resp)
			log.Printf("[search] response: status=200 cache_hit=true used_engines=%v items=%d body=%s", dto.UsedEngines, len(dto.Items), mustJSON(dto))
			c.JSON(http.StatusOK, dto)
			return
		}
	}

	resp, err := h.Aggregator.Search(c.Request.Context(), req)
	if err != nil {
		log.Printf("[search] response: status=500 query=%q err=%v", req.Query, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if h.Cache != nil && h.CacheTTL > 0 {
		_ = h.Cache.Set(c.Request.Context(), key, resp, h.CacheTTL)
	}
	dto := toResponseDTO(resp)
	log.Printf("[search] response: status=200 cache_hit=false used_engines=%v items=%d body=%s", dto.UsedEngines, len(dto.Items), mustJSON(dto))
	c.JSON(http.StatusOK, dto)
}

func mustJSON(v interface{}) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func toResponseDTO(resp domain.SearchResponse) SearchResponseDTO {
	items := make([]SearchItemDTO, len(resp.Items))
	for i, it := range resp.Items {
		items[i] = SearchItemDTO{
			Title:        it.Title,
			URL:          it.URL,
			Snippet:      it.Snippet,
			SourceEngine: it.SourceEngine,
			RankInEngine: it.RankInEngine,
			UnifiedRank:  it.UnifiedRank,
			Language:     it.Language,
			PublishTime:  it.PublishTime,
			Extra:        it.Extra,
		}
	}
	return SearchResponseDTO{
		Query:       resp.Query,
		UsedEngines: resp.UsedEngines,
		Items:       items,
	}
}
