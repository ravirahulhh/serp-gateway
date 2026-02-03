package cache

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strconv"
	"strings"

	"serp-proxy/internal/domain"
)

// Key builds a cache key from query + language + country + top_k + search_engines.
func Key(req domain.SearchRequest) string {
	engines := make([]string, len(req.SearchEngines))
	copy(engines, req.SearchEngines)
	sort.Strings(engines)
	parts := []string{
		strings.TrimSpace(req.Query),
		strings.TrimSpace(req.Language),
		strings.TrimSpace(req.Country),
		strconv.Itoa(req.TopK),
		strings.Join(engines, ","),
	}
	h := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return "serp:" + hex.EncodeToString(h[:])
}
