package serpapi

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"serp-proxy/internal/domain"
	"serp-proxy/pkg/engine"
)

const (
	defaultBaseURL = "https://serpapi.com"
	engineName     = "yandex"
)

// Client implements engine.Engine for SerpApi Yandex Search API.
// API docs: https://serpapi.com/yandex-search-api
type Client struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

// ClientOption configures the SerpApi client.
type ClientOption func(*Client)

// WithBaseURL sets the API base URL.
func WithBaseURL(u string) ClientOption {
	return func(c *Client) {
		c.baseURL = strings.TrimSuffix(u, "/")
	}
}

// WithHTTPClient sets the HTTP client.
func WithHTTPClient(client *http.Client) ClientOption {
	return func(c *Client) {
		c.httpClient = client
	}
}

// WithInsecureSkipVerify sets the HTTP client to skip TLS certificate verification.
// Only use in dev/local when facing x509 errors (e.g. macOS OSStatus -26276).
func WithInsecureSkipVerify(skip bool) ClientOption {
	return func(c *Client) {
		if !skip {
			return
		}
		c.httpClient = &http.Client{
			Timeout: 30 * time.Second,
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
			},
		}
	}
}

// NewClient creates a SerpApi Yandex client.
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

// Search executes search via SerpApi Yandex API (GET /search?engine=yandex).
// Parameters: text, lang, lr, yandex_domain per https://serpapi.com/yandex-search-api
func (c *Client) Search(ctx context.Context, req domain.SearchRequest) ([]domain.SearchResultItem, error) {
	params := url.Values{}
	params.Set("engine", "yandex")
	params.Set("text", req.Query)
	params.Set("api_key", c.apiKey)

	num := req.TopK
	if num <= 0 {
		num = domain.DefaultTopK
	}
	if num > 20 {
		num = 20 // SerpApi groups_on_page max
	}
	params.Set("groups_on_page", fmt.Sprintf("%d", num))

	if req.Language != "" {
		params.Set("lang", languageToLang(req.Language))
	}
	if req.Country != "" {
		if lr := countryToLr(req.Country); lr != "" {
			params.Set("lr", lr)
		}
	}

	rawURL := c.baseURL + "/search?" + params.Encode()
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("serpapi: new request: %w", err)
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		log.Printf("[serpapi] request failed: url=%s err=%v", rawURL, err)
		return nil, fmt.Errorf("serpapi: do request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bs, _ := io.ReadAll(resp.Body)
		log.Printf("[serpapi] non-OK status: url=%s status=%d body=%s", rawURL, resp.StatusCode, string(bs))
		return nil, fmt.Errorf("serpapi: status %d: %s", resp.StatusCode, string(bs))
	}

	var out serpapiResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("serpapi: decode response: %w", err)
	}
	if out.Error != "" {
		return nil, fmt.Errorf("serpapi: %s", out.Error)
	}
	return mapOrganicToItems(out.Organic), nil
}

// Ensure Client implements engine.Engine.
var _ engine.Engine = (*Client)(nil)

type serpapiOrganicItem struct {
	Position int    `json:"position"`
	Title    string `json:"title"`
	Link     string `json:"link"`
	Snippet  string `json:"snippet"`
}

type serpapiResponse struct {
	Organic []serpapiOrganicItem `json:"organic_results"`
	Error   string              `json:"error"`
}

func mapOrganicToItems(organic []serpapiOrganicItem) []domain.SearchResultItem {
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

// countryToLr maps domain country (e.g. "CN", "US") to Yandex lr (location ID).
// See https://serpapi.com/yandex-locations for full list.
func countryToLr(country string) string {
	switch strings.ToUpper(strings.TrimSpace(country)) {
	case "US":
		return "84"
	case "RU":
		return "225"
	case "UA":
		return "187"
	case "BY":
		return "149"
	case "KZ":
		return "159"
	case "CN":
		return "134"
	case "GB", "UK":
		return "102"
	case "DE":
		return "96"
	case "FR":
		return "124"
	case "TR":
		return "983"
	case "JP":
		return "137"
	case "KR":
		return "135"
	case "IN":
		return "994"
	default:
		return ""
	}
}

// languageToLang maps domain language (e.g. "zh-CN", "en-US") to SerpApi lang (e.g. "en", "zh").
func languageToLang(lang string) string {
	lang = strings.TrimSpace(lang)
	if lang == "" {
		return ""
	}
	if idx := strings.Index(lang, "-"); idx > 0 {
		return strings.ToLower(lang[:idx])
	}
	return strings.ToLower(lang)
}
