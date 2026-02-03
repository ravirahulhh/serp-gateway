package domain

// SearchResultItem is a single search result (serp.md item).
type SearchResultItem struct {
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
