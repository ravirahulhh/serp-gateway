#!/usr/bin/env bash
# 冒烟测试：与正式服务一致，编译并启动网关，仅依赖本地 Redis，发送少量请求。
# 需先启动 Redis：docker-compose up -d；.env 中配置 SERPER_API_KEY 和/或 QIANFAN_API_KEY。
# 失败时查看服务端日志定位问题（TLS/网络/API 等）。

set -e
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
cd "$ROOT"

if [ -f .env ]; then
  set -a
  source .env
  set +a
  echo "[smoke] Loaded .env"
fi

PORT="${HTTP_PORT:-8080}"
BASE="http://127.0.0.1:$PORT"

GATEWAY_LOG="$ROOT/gateway.log"
: > "$GATEWAY_LOG"

echo "[smoke] Building gateway ..."
go build -o gateway ./cmd/gateway/main.go

# 若端口已被占用（如旧版 gateway 未退出），提示并退出，避免请求打到旧进程
if command -v lsof >/dev/null 2>&1; then
  if lsof -i ":$PORT" -sTCP:LISTEN -t >/dev/null 2>&1; then
    echo "[smoke] Port $PORT is in use (e.g. old gateway process). Kill it first:"
    lsof -i ":$PORT" -sTCP:LISTEN 2>/dev/null || true
    exit 1
  fi
fi

echo "[smoke] Starting gateway on port $PORT ..."
./gateway >> "$GATEWAY_LOG" 2>&1 &
PID=$!
trap "kill $PID 2>/dev/null || true; rm -f gateway" EXIT

for i in $(seq 1 20); do
  if curl -sf -o /dev/null "$BASE/health" 2>/dev/null; then
    echo "[smoke] Gateway ready"
    echo "[smoke] Gateway logs (startup):"
    cat "$GATEWAY_LOG" | head -30
    break
  fi
  if [ $i -eq 20 ]; then
    echo "[smoke] Timeout waiting for gateway (check Redis and .env)"
    exit 1
  fi
  sleep 1
done

FAIL=0

echo -n "[smoke] GET /health ... "
code=$(curl -sf -o /dev/null -w "%{http_code}" "$BASE/health" 2>/dev/null) || true
if [ "$code" = "200" ]; then
  echo "OK ($code)"
else
  echo "FAIL ($code)"
  FAIL=1
fi

echo -n "[smoke] GET /ready ... "
code=$(curl -sf -o /dev/null -w "%{http_code}" "$BASE/ready" 2>/dev/null) || true
if [ "$code" = "200" ]; then
  echo "OK ($code)"
else
  echo "FAIL ($code)"
  FAIL=1
fi

echo -n "[smoke] POST /search (top_k=2) ... "
resp=$(curl -s -w "\n%{http_code}" -X POST "$BASE/search" \
  -H "Content-Type: application/json" \
  -d '{"query":"smoke test","top_k":2}')
code=$(echo "$resp" | tail -n1)
body=$(echo "$resp" | sed '$d')
if [ "$code" = "200" ]; then
  if echo "$body" | grep -q '"query"'; then
    echo "OK ($code)"
  else
    echo "FAIL (invalid JSON)"
    FAIL=1
  fi
else
  echo "FAIL ($code)"
  echo "[smoke] response body: ${body:0:300}"
  FAIL=1
fi

# 双引擎聚合测试：请求 google + baidu，验证 used_engines 与 items
echo -n "[smoke] POST /search (dual-engine aggregation, google+baidu) ... "
resp=$(curl -s -w "\n%{http_code}" -X POST "$BASE/search" \
  -H "Content-Type: application/json" \
  -d '{"query":"aggregation smoke test","top_k":4,"search_engines":["google","baidu"]}')
code=$(echo "$resp" | tail -n1)
body=$(echo "$resp" | sed '$d')
if [ "$code" != "200" ]; then
  echo "FAIL ($code)"
  echo "[smoke] response body: ${body:0:300}"
  FAIL=1
elif ! echo "$body" | grep -q '"query"'; then
  echo "FAIL (invalid JSON)"
  FAIL=1
elif ! echo "$body" | grep -q '"used_engines"'; then
  echo "FAIL (missing used_engines)"
  FAIL=1
else
  ue_section=$(echo "$body" | grep -o '"used_engines":\[[^]]*\]' | head -1)
  has_google=$(echo "$ue_section" | grep -q '"google"' && echo 1 || echo 0)
  has_baidu=$(echo "$ue_section" | grep -q '"baidu"' && echo 1 || echo 0)
  if [ -n "$SERPER_API_KEY" ] && [ -n "$QIANFAN_API_KEY" ]; then
    if [ "$has_google" = "1" ] && [ "$has_baidu" = "1" ]; then
      echo "OK ($code) used_engines=google,baidu"
    else
      echo "FAIL (expected both engines, got used_engines in response)"
      echo "[smoke] used_engines section: $ue_section"
      FAIL=1
    fi
  else
    if [ "$has_google" = "1" ] || [ "$has_baidu" = "1" ]; then
      echo "OK ($code) (one engine configured)"
    else
      echo "FAIL (no engine in used_engines)"
      FAIL=1
    fi
  fi
fi

if [ $FAIL -eq 0 ]; then
  echo "[smoke] All checks passed."
else
  echo "[smoke] One or more checks failed. Gateway logs:"
  cat "$GATEWAY_LOG"
  exit 1
fi
