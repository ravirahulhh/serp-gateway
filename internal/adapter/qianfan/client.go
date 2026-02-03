package qianfan

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"serp-proxy/internal/domain"
	"serp-proxy/pkg/engine"
)

const (
	defaultBaseURL = "https://qianfan.baidubce.com"
	engineName     = "baidu"
)

// Client implements engine.Engine for Baidu Qianfan web_search (Baidu entry).
type Client struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

// ClientOption configures the Qianfan client.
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

// NewClient creates a Qianfan client.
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

// Search executes search via Qianfan web_search and returns unified items.
func (c *Client) Search(ctx context.Context, req domain.SearchRequest) ([]domain.SearchResultItem, error) {
	topK := req.TopK
	if topK <= 0 {
		topK = domain.DefaultTopK
	}
	if topK > 50 {
		topK = 50
	}
	body := qianfanRequest{
		Messages: []qianfanMessage{
			{Role: "user", Content: req.Query},
		},
		SearchSource: "baidu_search_v2",
		ResourceTypeFilter: []qianfanResource{
			{Type: "web", TopK: topK},
		},
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("qianfan: marshal request: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v2/ai_search/web_search", bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("qianfan: new request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("X-Appbuilder-Authorization", "Bearer "+c.apiKey)
	url := httpReq.URL.String()
	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		log.Printf("[qianfan] request failed: url=%s err=%v", url, err)
		return nil, fmt.Errorf("qianfan: do request: %w", err)
	}
	defer resp.Body.Close()
	bs, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("qianfan: read body: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		log.Printf("[qianfan] non-OK status: url=%s status=%d body=%s", url, resp.StatusCode, string(bs))
		return nil, fmt.Errorf("qianfan: status %d: %s", resp.StatusCode, string(bs))
	}
	var out qianfanResponse
	if err := json.Unmarshal(bs, &out); err != nil {
		return nil, fmt.Errorf("qianfan: decode response: %w", err)
	}
	if out.Code != nil && *out.Code != 0 {
		return nil, fmt.Errorf("qianfan: api error code %v: %s", *out.Code, out.Message)
	}
	return mapReferencesToItems(out.References), nil
}

// Ensure Client implements engine.Engine.
var _ engine.Engine = (*Client)(nil)

type qianfanMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type qianfanResource struct {
	Type string `json:"type"`
	TopK int    `json:"top_k"`
}

type qianfanRequest struct {
	Messages           []qianfanMessage  `json:"messages"`
	SearchSource       string            `json:"search_source"`
	ResourceTypeFilter []qianfanResource `json:"resource_type_filter"`
}

type qianfanReference struct {
	ID      int    `json:"id"`
	Title   string `json:"title"`
	URL     string `json:"url"`
	Content string `json:"content"`
	Date    string `json:"date"`
	Type    string `json:"type"`
}

type qianfanResponse struct {
	Code       *int               `json:"code"`
	Message    string             `json:"message"`
	References []qianfanReference `json:"references"`
}

func mapReferencesToItems(refs []qianfanReference) []domain.SearchResultItem {
	items := make([]domain.SearchResultItem, 0, len(refs))
	for i, r := range refs {
		if r.Type != "web" {
			continue
		}
		rank := r.ID
		if rank <= 0 {
			rank = i + 1
		}
		items = append(items, domain.SearchResultItem{
			Title:        r.Title,
			URL:          r.URL,
			Snippet:      r.Content,
			SourceEngine: engineName,
			RankInEngine: rank,
			PublishTime:  r.Date,
		})
	}
	return items
}
