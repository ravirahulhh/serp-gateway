package domain

// SearchRequest is the unified search request (serp.md).
type SearchRequest struct {
	Query         string   `json:"query"`
	Language      string   `json:"language,omitempty"`       // zh-CN, en-US
	Country       string   `json:"country,omitempty"`        // CN, US
	TopK          int      `json:"top_k,omitempty"`          // default 10, range 1-50
	SearchEngines []string `json:"search_engines,omitempty"` // e.g. ["google", "baidu"], default ["baidu"]
}

// DefaultTopK is the default number of results when top_k is not set.
const DefaultTopK = 10

// DefaultSearchEngines is the default search engines when not specified.
var DefaultSearchEngines = []string{"google", "yandex"}
