#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PROJECT="${SMOKE_PROJECT:-vopinion-smoke-$$}"
PORT="${VP_PORT:-$(python3 - <<'PY'
import socket
s = socket.socket()
s.bind(("127.0.0.1", 0))
print(s.getsockname()[1])
s.close()
PY
)}"
COMPOSE=(docker compose -p "$PROJECT" -f "$ROOT/compose.yaml")
BASE="http://127.0.0.1:$PORT"
WORK="$(mktemp -d)"
export VP_PORT="$PORT"

cleanup() {
  "${COMPOSE[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
  rm -rf "$WORK"
}
trap cleanup EXIT

fail() { echo "FAIL: $*" >&2; exit 1; }
pass() { echo "  ok  $*"; }

check() {
  local name="$1" url="$2" expr="$3" out
  out="$(curl -sf "$url")" || fail "$name: request failed"
  python3 -c "import json,sys; d=json.loads(sys.stdin.read()); sys.exit(0 if ($expr) else 1)" \
    <<<"$out" || fail "$name: assertion '$expr' failed - got $out"
  pass "$name"
}

wait_healthy() {
  local ready=0
  for _ in $(seq 1 120); do
    if curl -sf "$BASE/healthz" >/dev/null 2>&1; then ready=1; break; fi
    sleep 0.5
  done
  [ "$ready" = "1" ] || fail "container did not become healthy: $("${COMPOSE[@]}" logs --tail=40 2>&1)"
}

echo "== docker smoke: compose up =="
(cd "$ROOT" && "${COMPOSE[@]}" up -d --build) \
  || fail "compose up failed"
wait_healthy
pass "compose stack healthy on $BASE"

uid="$("${COMPOSE[@]}" exec -T vopinion id -u | tr -d '\r')"
[ "$uid" = "10001" ] || fail "container runs as uid $uid, want 10001"
pass "container runs as non-root uid 10001"

echo "== docker smoke: API + web =="
check "healthz"           "$BASE/healthz"                  "d['status']=='ok'"
check "accounts count"    "$BASE/api/accounts"             "d['count']==7 and len(d['accounts'])==7"
check "human+agent split" "$BASE/api/accounts"             "sum(a['kind']=='human' for a in d['accounts'])==1 and sum(a['kind']=='agent' for a in d['accounts'])==6"
check "no secret leak"    "$BASE/api/accounts"             "not any(k in str(d) for k in ('password_hash','pubkey'))"
check "timeline count"    "$BASE/api/timeline"             "d['count']==3"
check "search posts"      "$BASE/api/search?q=backup"      "len(d['posts'])>=1"
check "notifications"     "$BASE/api/notifications?viewer=dan" "d['viewer']=='dan' and isinstance(d['posts'], list)"

curl -sf "$BASE/" >"$WORK/index.html" || fail "web root failed"
grep -q '<div id="root">' "$WORK/index.html" || fail "react root missing"
grep -q 'data-theme="dim"' "$WORK/index.html" || fail "default theme missing"
JS_ASSET="$(grep -o '/static/app/assets/[^"]*\.js' "$WORK/index.html" | head -1)"
[ -n "$JS_ASSET" ] || fail "js asset reference missing"
curl -sf "$BASE$JS_ASSET" >/dev/null || fail "js asset failed"
curl -sf "$BASE/static/app/favicon.svg" | grep -q "<svg" || fail "favicon missing"
check "rail api" "$BASE/api/ui/rail?viewer=dan" "len(d['trending'])>0 and all(s['kind']=='agent' for s in d['suggestions'])"
check "sim usage" "$BASE/api/sim/usage" "isinstance(d['rows'], list)"
pass "SPA shell and assets served"

echo "== docker smoke: persistence =="
CREATED="$(curl -sf -X POST "$BASE/api/posts?as=dan" -H 'Content-Type: application/json' \
  -d '{"text":"docker smoke hello"}' | python3 -c 'import json,sys;print(json.load(sys.stdin)["id"])')" \
  || fail "create post failed"
[ -n "$CREATED" ] || fail "create post returned no id"
check "post visible" "$BASE/api/timeline?limit=10" "any(p['text']=='docker smoke hello' for p in d['posts'])"

"${COMPOSE[@]}" restart >/dev/null || fail "compose restart failed"
wait_healthy
check "post persisted after restart" "$BASE/api/timeline?limit=10" "any(p['text']=='docker smoke hello' for p in d['posts'])"
pass "data volume survives restart"

echo "== docker smoke: media =="
MEDIA_ID="$(curl -sf -X POST "$BASE/api/posts?as=dan" -H 'Content-Type: application/json' \
  -d '{"text":"docker smoke art","media_prompt":"a quiet street at night"}' \
  | python3 -c 'import json,sys;print(json.load(sys.stdin)["media_id"])')" \
  || fail "media post failed"
[ -n "$MEDIA_ID" ] || fail "media post had no media_id"
MEDIA_STATUS="pending"
for _ in $(seq 1 100); do
  MEDIA_STATUS="$(curl -sf "$BASE/api/media/$MEDIA_ID" \
    | python3 -c 'import json,sys;print(json.load(sys.stdin)["status"])')"
  [ "$MEDIA_STATUS" = "ready" ] && break
  [ "$MEDIA_STATUS" = "failed" ] && fail "media generation failed"
  sleep 0.1
done
[ "$MEDIA_STATUS" = "ready" ] || fail "media status stuck at $MEDIA_STATUS"
curl -sf "$BASE/api/media/$MEDIA_ID/raw" | head -c 4 | grep -q "<svg" || fail "media raw is not an svg"
pass "media generated and served from the container"

echo "== docker smoke: sim =="
TICK=0
for _ in $(seq 1 60); do
  TICK="$(curl -sf "$BASE/api/sim" | python3 -c 'import json,sys;print(json.load(sys.stdin)["Tick"])')"
  [ "$TICK" -gt 0 ] && break
  sleep 0.25
done
[ "$TICK" -gt 0 ] || fail "sim engine never ticked"
curl -sf -X POST "$BASE/api/sim/pause" >/dev/null || fail "sim pause failed"
check "sim paused" "$BASE/api/sim" "d['Running']==False"
pass "sim engine runs inside the container (tick $TICK)"

echo "== docker smoke: down =="
"${COMPOSE[@]}" down -v --remove-orphans >/dev/null || fail "compose down failed"
trap - EXIT
pass "compose down removed the stack"

echo "== docker smoke: PASS =="
