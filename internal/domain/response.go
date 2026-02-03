package domain

// SearchResponse is the unified search response (serp.md).
type SearchResponse struct {
	Query       string             `json:"query"`
	UsedEngines []string           `json:"used_engines"`
	Items       []SearchResultItem `json:"items"`
}
