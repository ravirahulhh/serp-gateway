package api

// SearchRequestDTO is the HTTP request body (serp.md).
type SearchRequestDTO struct {
	Query         string   `json:"query" binding:"required"`
	Language      string   `json:"language,omitempty"`
	Country       string   `json:"country,omitempty"`
	TopK          int      `json:"top_k,omitempty"`
	SearchEngines []string `json:"search_engines,omitempty"`
}

// SearchResponseDTO is the HTTP response (serp.md).
type SearchResponseDTO struct {
	Query       string          `json:"query"`
	UsedEngines []string        `json:"used_engines"`
	Items       []SearchItemDTO `json:"items"`
}

// SearchItemDTO is a single result item (serp.md item).
type SearchItemDTO struct {
	Title        string                 `json:"title"`
	URL          string                 `json:"url"`
	Snippet      string                 `json:"snippet"`
	SourceEngine string                 `json:"source_engine"`
	RankInEngine int                    `json:"rank_in_engine"`
	UnifiedRank  int                    `json:"unified_rank"`
	Language     string                 `json:"language,omitempty"`
	PublishTime  string                 `json:"publish_time,omitempty"`
	Extra        map[string]interface{} `json:"extra,omitempty"`
}
