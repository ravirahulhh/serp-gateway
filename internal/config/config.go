package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds server and engine configuration.
type Config struct {
	// HTTP
	HTTPPort string

	// Serper (Google)
	SerperAPIKey  string
	SerperBaseURL string

	// Qianfan (Baidu)
	QianfanAPIKey             string
	QianfanBaseURL            string
	QianfanInsecureSkipVerify bool

	// SerpApi (Yandex Search)
	SerpAPIKey                 string
	SerpAPIBaseURL             string
	SerpAPIInsecureSkipVerify bool

	// Cache
	RedisAddr string
	CacheTTL  time.Duration

	// Engine weights (optional)
	WeightGoogle float64
	WeightBaidu  float64
	WeightYandex float64
}

// Load reads config from environment.
func Load() *Config {
	c := &Config{
		HTTPPort:                  getEnv("HTTP_PORT", "8080"),
		SerperAPIKey:              os.Getenv("SERPER_API_KEY"),
		SerperBaseURL:             getEnv("SERPER_BASE_URL", "https://google.serper.dev"),
		QianfanAPIKey:             os.Getenv("QIANFAN_API_KEY"),
		QianfanBaseURL:             getEnv("QIANFAN_BASE_URL", "https://qianfan.baidubce.com"),
		QianfanInsecureSkipVerify:  getEnvBool("QIANFAN_INSECURE_SKIP_VERIFY"),
		SerpAPIKey:                 os.Getenv("SERPAPI_API_KEY"),
		SerpAPIBaseURL:             getEnv("SERPAPI_BASE_URL", "https://serpapi.com"),
		SerpAPIInsecureSkipVerify:   getEnvBool("SERPAPI_INSECURE_SKIP_VERIFY"),
		RedisAddr:                  os.Getenv("REDIS_ADDR"),
		WeightGoogle:              1.0,
		WeightBaidu:               1.0,
		WeightYandex:              1.0,
	}
	if s := os.Getenv("CACHE_TTL_MINUTES"); s != "" {
		if m, err := strconv.Atoi(s); err == nil && m > 0 {
			c.CacheTTL = time.Duration(m) * time.Minute
		}
	}
	if c.CacheTTL == 0 {
		c.CacheTTL = 10 * time.Minute
	}
	if s := os.Getenv("WEIGHT_GOOGLE"); s != "" {
		if w, err := strconv.ParseFloat(s, 64); err == nil {
			c.WeightGoogle = w
		}
	}
	if s := os.Getenv("WEIGHT_BAIDU"); s != "" {
		if w, err := strconv.ParseFloat(s, 64); err == nil {
			c.WeightBaidu = w
		}
	}
	if s := os.Getenv("WEIGHT_YANDEX"); s != "" {
		if w, err := strconv.ParseFloat(s, 64); err == nil {
			c.WeightYandex = w
		}
	}
	return c
}

func getEnv(key, defaultVal string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultVal
}

func getEnvBool(key string) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	switch v {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
