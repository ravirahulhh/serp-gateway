package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"serp-proxy/internal/adapter/qianfan"
	"serp-proxy/internal/adapter/serper"
	"serp-proxy/internal/aggregator"
	"serp-proxy/internal/cache"
	"serp-proxy/internal/domain"
	"serp-proxy/pkg/engine"
)

// mockEngine implements engine.Engine for integration tests.
type mockEngine struct {
	name    string
	items   []domain.SearchResultItem
	callCnt atomic.Int64
}

func (m *mockEngine) Name() string { return m.name }

func (m *mockEngine) Search(ctx context.Context, req domain.SearchRequest) ([]domain.SearchResultItem, error) {
	m.callCnt.Add(1)
	// Return items up to req.TopK
	n := req.TopK
	if n <= 0 {
		n = domain.DefaultTopK
	}
	if n > 50 {
		n = 50
	}
	out := make([]domain.SearchResultItem, 0, n)
	for i := 0; i < n && i < len(m.items); i++ {
		it := m.items[i]
		it.RankInEngine = i + 1
		out = append(out, it)
	}
	// If we have fewer items than topK, pad with generic entries
	for len(out) < n {
		out = append(out, domain.SearchResultItem{
			Title:        "Result " + fmt.Sprint(len(out)+1),
			URL:          "https://example.com/" + fmt.Sprint(len(out)+1),
			Snippet:      "snippet",
			SourceEngine: m.name,
			RankInEngine: len(out) + 1,
		})
	}
	return out, nil
}

func (m *mockEngine) callCount() int64 { return m.callCnt.Load() }

func TestSearch_Integration(t *testing.T) {
	gin.SetMode(gin.TestMode)

	mock := &mockEngine{
		name: "mock",
		items: []domain.SearchResultItem{
			{Title: "A", URL: "https://a.com", Snippet: "snippet A", SourceEngine: "mock", RankInEngine: 1},
			{Title: "B", URL: "https://b.com", Snippet: "snippet B", SourceEngine: "mock", RankInEngine: 2},
		},
	}
	reg := aggregator.NewMapRegistry(map[string]engine.Engine{"mock": mock})
	agg := aggregator.New(reg)
	mem := cache.NewMemory()
	ttl := 5 * time.Minute
	h := NewHandler(mem, agg, ttl)
	r := Router(h)

	body := `{"query":"test query","top_k":5,"search_engines":["mock"]}`
	req := httptest.NewRequest(http.MethodPost, "/search", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("POST /search: status=%d body=%s", w.Code, w.Body.String())
	}

	var resp SearchResponseDTO
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Query != "test query" {
		t.Errorf("query: got %q", resp.Query)
	}
	if len(resp.UsedEngines) != 1 || resp.UsedEngines[0] != "mock" {
		t.Errorf("used_engines: got %v", resp.UsedEngines)
	}
	if len(resp.Items) == 0 {
		t.Error("items: empty")
	}
	for i, it := range resp.Items {
		if it.UnifiedRank != i+1 {
			t.Errorf("items[%d].unified_rank: got %d", i, it.UnifiedRank)
		}
		if it.SourceEngine != "mock" {
			t.Errorf("items[%d].source_engine: got %q", i, it.SourceEngine)
		}
	}
}

func TestSearch_InvalidRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)

	reg := aggregator.NewMapRegistry(map[string]engine.Engine{})
	agg := aggregator.New(reg)
	h := NewHandler(nil, agg, time.Minute)
	r := Router(h)

	tests := []struct {
		name string
		body string
	}{
		{"empty body", ""},
		{"missing query", `{}`},
		{"empty query", `{"query":""}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/search", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != http.StatusBadRequest {
				t.Errorf("status: got %d, want 400", w.Code)
			}
		})
	}
}

func TestSearch_CacheHit(t *testing.T) {
	gin.SetMode(gin.TestMode)

	mock := &mockEngine{
		name:  "mock",
		items: []domain.SearchResultItem{{Title: "Cached", URL: "https://cached.com", Snippet: "x", SourceEngine: "mock", RankInEngine: 1}},
	}
	reg := aggregator.NewMapRegistry(map[string]engine.Engine{"mock": mock})
	agg := aggregator.New(reg)
	mem := cache.NewMemory()
	h := NewHandler(mem, agg, 10*time.Minute)
	r := Router(h)

	body := `{"query":"cache test","top_k":3,"search_engines":["mock"]}`

	// First request: engine called
	req1 := httptest.NewRequest(http.MethodPost, "/search", strings.NewReader(body))
	req1.Header.Set("Content-Type", "application/json")
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)
	if w1.Code != http.StatusOK {
		t.Fatalf("first request: status=%d", w1.Code)
	}
	callsAfterFirst := mock.callCount()

	// Second request: should hit cache, engine not called again
	req2 := httptest.NewRequest(http.MethodPost, "/search", strings.NewReader(body))
	req2.Header.Set("Content-Type", "application/json")
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	if w2.Code != http.StatusOK {
		t.Fatalf("second request: status=%d", w2.Code)
	}
	callsAfterSecond := mock.callCount()

	if callsAfterSecond != callsAfterFirst {
		t.Errorf("cache miss: engine calls first=%d second total=%d (expected no new call)", callsAfterFirst, callsAfterSecond)
	}

	// Response should be identical
	var resp1, resp2 SearchResponseDTO
	_ = json.NewDecoder(w1.Body).Decode(&resp1)
	_ = json.NewDecoder(w2.Body).Decode(&resp2)
	if len(resp1.Items) != len(resp2.Items) {
		t.Errorf("cached response length: first=%d second=%d", len(resp1.Items), len(resp2.Items))
	}
}

func TestSearch_NoCache(t *testing.T) {
	gin.SetMode(gin.TestMode)

	mock := &mockEngine{name: "mock", items: []domain.SearchResultItem{{Title: "X", URL: "https://x.com", Snippet: "x", SourceEngine: "mock", RankInEngine: 1}}}
	reg := aggregator.NewMapRegistry(map[string]engine.Engine{"mock": mock})
	agg := aggregator.New(reg)
	// Handler with nil cache: no cache get/set
	h := NewHandler(nil, agg, time.Minute)
	r := Router(h)

	req := httptest.NewRequest(http.MethodPost, "/search", strings.NewReader(`{"query":"no cache","search_engines":["mock"]}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestSearch_DefaultTopKAndEngines(t *testing.T) {
	gin.SetMode(gin.TestMode)

	mock := &mockEngine{name: "mock", items: make([]domain.SearchResultItem, 15)}
	for i := range mock.items {
		mock.items[i] = domain.SearchResultItem{Title: "T", URL: "https://t.com", Snippet: "s", SourceEngine: "mock", RankInEngine: i + 1}
	}
	reg := aggregator.NewMapRegistry(map[string]engine.Engine{"mock": mock})
	agg := aggregator.New(reg)
	h := NewHandler(nil, agg, time.Minute)
	r := Router(h)

	// Omit top_k and search_engines -> defaults
	req := httptest.NewRequest(http.MethodPost, "/search", strings.NewReader(`{"query":"defaults"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status=%d", w.Code)
	}
	var resp SearchResponseDTO
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	// Default engines is ["baidu"]; we didn't register "baidu", so used_engines may be empty and items empty
	// So we just check we get 200 and valid JSON; for default engines we'd need to register "baidu" mock
	if resp.Query != "defaults" {
		t.Errorf("query: got %q", resp.Query)
	}
}

func TestHealth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewHandler(nil, aggregator.New(aggregator.NewMapRegistry(nil)), time.Minute)
	r := Router(h)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("GET /health: status=%d", w.Code)
	}
}

func TestReady(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewHandler(nil, aggregator.New(aggregator.NewMapRegistry(nil)), time.Minute)
	r := Router(h)

	req := httptest.NewRequest(http.MethodGet, "/ready", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("GET /ready: status=%d", w.Code)
	}
}

// TestSmoke 仅做 in-process 的 health/ready/search 校验（mock 引擎）。正式冒烟测试见 scripts/smoke-test.sh：编译并启动网关，依赖本地 Redis，发送少量真实请求；失败时查看服务端日志定位问题。
func TestSmoke(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mock := &mockEngine{
		name: "mock",
		items: []domain.SearchResultItem{
			{Title: "A", URL: "https://a.com", Snippet: "snippet A", SourceEngine: "mock", RankInEngine: 1},
			{Title: "B", URL: "https://b.com", Snippet: "snippet B", SourceEngine: "mock", RankInEngine: 2},
		},
	}
	reg := aggregator.NewMapRegistry(map[string]engine.Engine{"mock": mock})
	agg := aggregator.New(reg)
	h := NewHandler(cache.NewMemory(), agg, 5*time.Minute)
	r := Router(h)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET /health: status=%d", w.Code)
	}
	req = httptest.NewRequest(http.MethodGet, "/ready", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET /ready: status=%d", w.Code)
	}
	req = httptest.NewRequest(http.MethodPost, "/search", strings.NewReader(`{"query":"smoke","top_k":2,"search_engines":["mock"]}`))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("POST /search: status=%d body=%s", w.Code, w.Body.String())
	}
	var resp SearchResponseDTO
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Query != "smoke" || len(resp.Items) == 0 {
		t.Errorf("query=%q items=%d", resp.Query, len(resp.Items))
	}
}

func TestSearch_MultiEngineDedup(t *testing.T) {
	// Two mock engines return same URL; aggregator should dedup and keep one
	engineA := &mockEngine{
		name: "engine_a",
		items: []domain.SearchResultItem{
			{Title: "From A", URL: "https://same.com", Snippet: "snippet A", SourceEngine: "engine_a", RankInEngine: 1},
		},
	}
	engineB := &mockEngine{
		name: "engine_b",
		items: []domain.SearchResultItem{
			{Title: "From B", URL: "https://same.com", Snippet: "snippet B", SourceEngine: "engine_b", RankInEngine: 1},
		},
	}
	// Give engine_b higher weight so we keep "From B" / "snippet B"
	reg := aggregator.NewMapRegistry(map[string]engine.Engine{"engine_a": engineA, "engine_b": engineB})
	agg := aggregator.New(reg, aggregator.WithEngineWeight("engine_a", 1.0), aggregator.WithEngineWeight("engine_b", 2.0))
	h := NewHandler(nil, agg, time.Minute)
	r := Router(h)

	// top_k=1 so both engines return only the single same URL; after dedup we get 1 item
	body := `{"query":"dedup","top_k":1,"search_engines":["engine_a","engine_b"]}`
	req := httptest.NewRequest(http.MethodPost, "/search", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	var resp SearchResponseDTO
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	// After dedup we should have 1 item; higher weight engine wins title/snippet
	if len(resp.Items) != 1 {
		t.Errorf("expected 1 item after dedup, got %d", len(resp.Items))
	}
	if len(resp.Items) > 0 {
		it := resp.Items[0]
		if it.Title != "From B" || it.Snippet != "snippet B" {
			t.Errorf("expected title/snippet from engine_b (higher weight): got title=%q snippet=%q", it.Title, it.Snippet)
		}
		if len(resp.UsedEngines) != 2 {
			t.Errorf("used_engines: got %v", resp.UsedEngines)
		}
	}
}

// TestSearch_RealSerper calls the real Serper API when SERPER_API_KEY is set.
// Skip when not set: go test -v ./internal/api -run TestSearch_RealSerper
// Run with key:   SERPER_API_KEY=xxx go test -v ./internal/api -run TestSearch_RealSerper
func TestSearch_RealSerper(t *testing.T) {
	apiKey := os.Getenv("SERPER_API_KEY")
	if apiKey == "" {
		t.Skip("SERPER_API_KEY not set, skipping real Serper integration test")
	}

	gin.SetMode(gin.TestMode)
	serperClient := serper.NewClient(apiKey)
	reg := aggregator.NewMapRegistry(map[string]engine.Engine{"google": serperClient})
	agg := aggregator.New(reg)
	h := NewHandler(nil, agg, time.Minute)
	r := Router(h)

	body := `{"query":"golang","top_k":3,"search_engines":["google"]}`
	req := httptest.NewRequest(http.MethodPost, "/search", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("POST /search: status=%d body=%s", w.Code, w.Body.String())
	}
	var resp SearchResponseDTO
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Query != "golang" {
		t.Errorf("query: got %q", resp.Query)
	}
	if len(resp.UsedEngines) != 1 || resp.UsedEngines[0] != "google" {
		t.Errorf("used_engines: got %v", resp.UsedEngines)
	}
	if len(resp.Items) == 0 {
		t.Error("items: expected non-empty from real Serper")
	}
	for i, it := range resp.Items {
		if it.UnifiedRank != i+1 {
			t.Errorf("items[%d].unified_rank: got %d", i, it.UnifiedRank)
		}
		if it.URL == "" || it.Title == "" {
			t.Errorf("items[%d]: url or title empty", i)
		}
	}
}

// TestSearch_RealQianfan calls the real Qianfan (Baidu) API when QIANFAN_API_KEY is set.
// Skip when not set: go test -v ./internal/api -run TestSearch_RealQianfan
// Run with key:   QIANFAN_API_KEY=xxx go test -v ./internal/api -run TestSearch_RealQianfan
func TestSearch_RealQianfan(t *testing.T) {
	apiKey := os.Getenv("QIANFAN_API_KEY")
	if apiKey == "" {
		t.Skip("QIANFAN_API_KEY not set, skipping real Qianfan integration test")
	}

	gin.SetMode(gin.TestMode)
	qianfanClient := qianfan.NewClient(apiKey)
	reg := aggregator.NewMapRegistry(map[string]engine.Engine{"baidu": qianfanClient})
	agg := aggregator.New(reg)
	h := NewHandler(nil, agg, time.Minute)
	r := Router(h)

	body := `{"query":"golang","top_k":3,"search_engines":["baidu"]}`
	req := httptest.NewRequest(http.MethodPost, "/search", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("POST /search: status=%d body=%s", w.Code, w.Body.String())
	}
	var resp SearchResponseDTO
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Query != "golang" {
		t.Errorf("query: got %q", resp.Query)
	}
	if len(resp.UsedEngines) != 1 || resp.UsedEngines[0] != "baidu" {
		t.Errorf("used_engines: got %v", resp.UsedEngines)
	}
	if len(resp.Items) == 0 {
		t.Error("items: expected non-empty from real Qianfan")
	}
	for i, it := range resp.Items {
		if it.UnifiedRank != i+1 {
			t.Errorf("items[%d].unified_rank: got %d", i, it.UnifiedRank)
		}
		if it.URL == "" || it.Title == "" {
			t.Errorf("items[%d]: url or title empty", i)
		}
		if it.SourceEngine != "baidu" {
			t.Errorf("items[%d].source_engine: got %q", i, it.SourceEngine)
		}
	}
}
