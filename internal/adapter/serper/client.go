package serper

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"serp-proxy/internal/domain"
	"serp-proxy/pkg/engine"
)

const (
	// API host: https://google.serper.dev (serper.dev returns 405 for POST /search)
	defaultBaseURL = "https://google.serper.dev"
	engineName     = "google"
)

// Client implements engine.Engine for Serper.dev (Google entry).
type Client struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

// ClientOption configures the Serper client.
type ClientOption func(*Client)

// WithBaseURL sets the API base URL.
func WithBaseURL(url string) ClientOption {
	return func(c *Client) {
		c.baseURL = url
	}
}

// WithHTTPClient sets the HTTP client.
func WithHTTPClient(client *http.Client) ClientOption {
	return func(c *Client) {
		c.httpClient = client
	}
}

// NewClient creates a Serper client.
func NewClient(apiKey string, opts ...ClientOption) *Client {
	c := &Client{
		baseURL: defaultBaseURL,
		apiKey:  apiKey,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

// Name returns the engine identifier.
func (c *Client) Name() string {
	return engineName
}

// Search executes search via Serper API (https://google.serper.dev/search).
// Request: POST JSON with "q" required; optional "num", "gl", "hl" per serperapi.md.
func (c *Client) Search(ctx context.Context, req domain.SearchRequest) ([]domain.SearchResultItem, error) {
	num := req.TopK
	if num <= 0 {
		num = domain.DefaultTopK
	}
	if num > 50 {
		num = 50
	}
	body := map[string]interface{}{
		"q":   req.Query,
		"num": num,
	}
	if req.Country != "" {
		body["gl"] = countryToGl(req.Country)
	}
	if req.Language != "" {
		body["hl"] = languageToHl(req.Language)
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("serper: marshal request: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/search", bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("serper: new request: %w", err)
	}
	httpReq.Header.Set("X-API-KEY", c.apiKey)
	httpReq.Header.Set("Content-Type", "application/json")
	url := httpReq.URL.String()
	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		log.Printf("[serper] request failed: url=%s err=%v", url, err)
		return nil, fmt.Errorf("serper: do request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		bs, _ := io.ReadAll(resp.Body)
		log.Printf("[serper] non-OK status: url=%s status=%d body=%s", url, resp.StatusCode, string(bs))
		return nil, fmt.Errorf("serper: status %d: %s", resp.StatusCode, string(bs))
	}
	var out serperResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("serper: decode response: %w", err)
	}
	return mapOrganicToItems(out.Organic), nil
}

// Ensure Client implements engine.Engine.
var _ engine.Engine = (*Client)(nil)

type serperOrganicItem struct {
	Title    string `json:"title"`
	Link     string `json:"link"`
	Snippet  string `json:"snippet"`
	Position int    `json:"position"`
}

type serperResponse struct {
	Organic []serperOrganicItem `json:"organic"`
}

func mapOrganicToItems(organic []serperOrganicItem) []domain.SearchResultItem {
	items := make([]domain.SearchResultItem, 0, len(organic))
	for _, o := range organic {
		rank := o.Position
		if rank <= 0 {
			rank = len(items) + 1
		}
		items = append(items, domain.SearchResultItem{
			Title:        o.Title,
			URL:          o.Link,
			Snippet:      o.Snippet,
			SourceEngine: engineName,
			RankInEngine: rank,
		})
	}
	return items
}

// countryToGl maps domain country (e.g. "CN", "US") to Serper gl (e.g. "cn", "us").
func countryToGl(country string) string {
	switch {
	case len(country) == 0:
		return ""
	case len(country) == 2:
		return strings.ToLower(country)
	default:
		return strings.ToLower(country)
	}
}

// languageToHl maps domain language (e.g. "zh-CN", "en-US") to Serper hl (e.g. "zh-cn", "en").
func languageToHl(lang string) string {
	lang = strings.TrimSpace(lang)
	if lang == "" {
		return ""
	}
	// serperapi.md example: "hl": "en"; "en-US" -> "en", "zh-CN" -> "zh-cn"
	if idx := strings.Index(lang, "-"); idx > 0 {
		return strings.ToLower(lang[:idx]) + strings.ToLower(lang[idx:])
	}
	return strings.ToLower(lang)
}
