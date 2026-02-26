package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"

	"serp-proxy/internal/adapter/qianfan"
	"serp-proxy/internal/adapter/serpapi"
	"serp-proxy/internal/adapter/serper"
	"serp-proxy/internal/aggregator"
	"serp-proxy/internal/api"
	"serp-proxy/internal/cache"
	"serp-proxy/internal/config"
	"serp-proxy/pkg/engine"
)

// flushWriter wraps w and calls Sync() after each Write so logs appear immediately when redirected to a file.
type flushWriter struct{ w *os.File }

func (f *flushWriter) Write(p []byte) (n int, err error) {
	n, err = f.w.Write(p)
	if err == nil {
		_ = f.w.Sync()
	}
	return n, err
}

func main() {
	// Flush log after each line so gateway.log is populated when stdout/stderr are redirected (e.g. smoke-test.sh).
	log.SetOutput(&flushWriter{w: os.Stderr})
	_ = godotenv.Load(".env")
	cfg := config.Load()

	// Engines: google -> Serper, baidu -> Qianfan
	engines := make(map[string]engine.Engine)
	if cfg.SerperAPIKey != "" {
		engines["google"] = serper.NewClient(cfg.SerperAPIKey, serper.WithBaseURL(cfg.SerperBaseURL))
	}
	if cfg.QianfanAPIKey != "" {
		opts := []qianfan.ClientOption{qianfan.WithBaseURL(cfg.QianfanBaseURL)}
		if cfg.QianfanInsecureSkipVerify {
			opts = append(opts, qianfan.WithInsecureSkipVerify(true))
		}
		engines["baidu"] = qianfan.NewClient(cfg.QianfanAPIKey, opts...)
	}
	if cfg.SerpAPIKey != "" {
		opts := []serpapi.ClientOption{serpapi.WithBaseURL(cfg.SerpAPIBaseURL)}
		if cfg.SerpAPIInsecureSkipVerify {
			opts = append(opts, serpapi.WithInsecureSkipVerify(true))
		}
		engines["yandex"] = serpapi.NewClient(cfg.SerpAPIKey, opts...)
	}
	if len(engines) == 0 {
		log.Fatal("at least one of SERPER_API_KEY, QIANFAN_API_KEY, or SERPAPI_API_KEY must be set")
	}

	registry := aggregator.NewMapRegistry(engines)
	agg := aggregator.New(registry,
		aggregator.WithEngineWeight("google", cfg.WeightGoogle),
		aggregator.WithEngineWeight("baidu", cfg.WeightBaidu),
		aggregator.WithEngineWeight("yandex", cfg.WeightYandex),
	)

	var c cache.Cache
	if cfg.RedisAddr != "" {
		rdb := redis.NewClient(&redis.Options{Addr: cfg.RedisAddr})
		c = cache.NewRedis(rdb)
	} else {
		c = cache.NewMemory()
	}

	handler := api.NewHandler(c, agg, cfg.CacheTTL)
	router := api.Router(handler)

	srv := &http.Server{
		Addr:    ":" + cfg.HTTPPort,
		Handler: router,
	}
	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("shutting down...")
	if err := srv.Shutdown(context.Background()); err != nil {
		log.Fatal("server shutdown: ", err)
	}
	log.Println("server exited")
}
