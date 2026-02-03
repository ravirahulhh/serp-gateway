# 代理大搜服务 (serp-proxy)

代理大搜服务作为自建检索库的补充，为 Agent 提供大搜能力，以统一 API 对接不同 SERP 服务和搜索引擎。

**Phase 1**：单进程、Gin 暴露 HTTP API，支持 **Serper.dev（Google 入口）** 与 **百度千帆（Baidu 入口）**；支持缓存与多引擎结果聚合排序。

## 构建与运行

**使用 .env 配置（推荐）**：在项目根目录创建 `.env`（可参考 `configs/env.example`），服务启动时会自动加载。

```bash
go run ./cmd/gateway
# 或
go build -o gateway ./cmd/gateway
./gateway
```

默认监听 `:8080`，可通过环境变量 `HTTP_PORT` 修改。

### 冒烟测试

与正式服务一致：**编译并启动网关**，仅依赖本地 Redis，发送少量请求（GET `/health`、GET `/ready`、POST `/search`，`top_k=2`）。需先启动 Redis（`docker-compose up -d`），并在 `.env` 中配置 `SERPER_API_KEY` 和/或 `QIANFAN_API_KEY`。失败时查看服务端日志（含 `[qianfan]`、`[serper]`、`[search]`）定位 TLS/网络/API 等问题。在项目根目录执行：

```bash
./scripts/smoke-test.sh
```

## 环境变量

| 变量 | 说明 | 默认 |
|------|------|------|
| `HTTP_PORT` | HTTP 服务端口 | `8080` |
| `SERPER_API_KEY` | Serper.dev API Key（Google 入口） | 必填其一 |
| `QIANFAN_API_KEY` | 百度千帆 AppBuilder API Key（Baidu 入口） | 必填其一 |
| `SERPER_BASE_URL` | Serper API 基地址 | `https://google.serper.dev` |
| `QIANFAN_BASE_URL` | 千帆 API 基地址 | `https://qianfan.baidubce.com` |
| `QIANFAN_INSECURE_SKIP_VERIFY` | 设为 `1`/`true` 时跳过千帆请求的 TLS 证书校验（仅本地/开发遇 x509 错误时使用） | 否 |
| `REDIS_ADDR` | Redis 地址（如 `localhost:6379`）；不设则使用内存缓存 | 空 |
| `CACHE_TTL_MINUTES` | 缓存 TTL（分钟） | `10` |
| `WEIGHT_GOOGLE` | Google 引擎基础权重（聚合打分） | `1.0` |
| `WEIGHT_BAIDU` | Baidu 引擎基础权重（聚合打分） | `1.0` |

至少配置 `SERPER_API_KEY` 或 `QIANFAN_API_KEY` 之一；多引擎时可同时配置，请求中通过 `search_engines` 指定。

## API 说明

### 搜索（与 serp.md 一致）

- **POST** `/search`
- **Content-Type**: `application/json`

**请求体：**

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `query` | string | 是 | 搜索引擎友好的关键词串，空格分隔 |
| `language` | string | 否 | `zh-CN`、`en-US` |
| `country` | string | 否 | `CN`、`US` |
| `top_k` | integer | 否 | 返回结果数量，默认 10，范围 1–50 |
| `search_engines` | string[] | 否 | 如 `["google", "baidu"]`，不传默认 `["baidu"]` |

**响应：** `query`、`used_engines`、`items`（每项含 `title`、`url`、`snippet`、`source_engine`、`rank_in_engine`、`unified_rank` 等）。

**示例：**

```bash
curl -X POST http://localhost:8080/search \
  -H "Content-Type: application/json" \
  -d '{"query": "北京旅游景区", "top_k": 5, "search_engines": ["baidu"]}'
```

### 健康检查

- **GET** `/health`：存活探测
- **GET** `/ready`：就绪探测

## 缓存

按 `query + language + country + top_k + search_engines` 生成缓存键；命中则直接返回，未命中则调用引擎并回写缓存。设置 `REDIS_ADDR` 使用 Redis，否则使用进程内内存缓存。

## 项目结构

```
design/
  cmd/gateway/          # 入口：Gin HTTP 服务
  internal/
    api/                # Gin 路由、请求/响应 DTO、Handler
    domain/             # SearchRequest、SearchResultItem、SearchResponse
    aggregator/         # 多引擎并发、URL 去重、打分、top_k 截断
    cache/              # 缓存键、Redis / 内存实现
    config/             # 环境变量配置（Load）
    adapter/
      serper/           # Serper.dev 客户端（Google）
      qianfan/          # 千帆 web_search 客户端（Baidu）
  pkg/engine/           # Engine 接口定义
  configs/
  go.mod
```

## 扩展

后续可增加更多引擎（如 SearchAPI），在 `cmd/gateway/main.go` 中注册到 `engines` 并实现 `engine.Engine` 即可。
