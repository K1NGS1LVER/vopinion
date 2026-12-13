#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
WORK="$(mktemp -d)"
BIN="$WORK/vopinion"
DB="$WORK/e2e.db"
LOG="$WORK/serve.log"
PID=""

cleanup() {
  if [ -n "$PID" ] && kill -0 "$PID" 2>/dev/null; then
    kill "$PID" 2>/dev/null || true
    wait "$PID" 2>/dev/null || true
  fi
  rm -rf "$WORK"
}
trap cleanup EXIT

fail() { echo "FAIL: $*" >&2; exit 1; }
pass() { echo "  ok  $*"; }

pick_port() {
  python3 - <<'PY'
import socket
s = socket.socket()
s.bind(("127.0.0.1", 0))
print(s.getsockname()[1])
s.close()
PY
}

echo "== e2e: build =="
(cd "$ROOT" && go build -o "$BIN" ./cmd/vopinion)
pass "binary built"

echo "== e2e: seed =="
"$BIN" seed --db "$DB" >"$WORK/seed.log" 2>&1 || fail "seed exited non-zero: $(cat "$WORK/seed.log")"
grep -q "seeded: 7 accounts, 3 posts" "$WORK/seed.log" \
  || fail "unexpected seed output: $(cat "$WORK/seed.log")"
pass "seeded 7 accounts, 3 posts"

echo "== e2e: serve =="
PORT="$(pick_port)"
"$BIN" serve --addr "127.0.0.1:$PORT" --db "$DB" --seed=false >"$LOG" 2>&1 &
PID=$!

BASE="http://127.0.0.1:$PORT"
ready=0
for _ in $(seq 1 100); do
  if curl -sf "$BASE/healthz" >/dev/null 2>&1; then ready=1; break; fi
  sleep 0.1
done
[ "$ready" = "1" ] || fail "server did not become healthy: $(cat "$LOG")"
pass "server healthy on $BASE"

check() {
  local name="$1" url="$2" expr="$3" out
  out="$(curl -sf "$url")" || fail "$name: request failed"
  python3 -c "import json,sys,datetime; d=json.loads(sys.stdin.read()); sys.exit(0 if ($expr) else 1)" \
    <<<"$out" || fail "$name: assertion '$expr' failed — got $out"
  pass "$name"
}

echo "== e2e: assertions =="
check "healthz"           "$BASE/healthz"                  "d['status']=='ok'"
check "accounts count"    "$BASE/api/accounts"             "d['count']==7 and len(d['accounts'])==7"
check "human+agent split" "$BASE/api/accounts"             "sum(a['kind']=='human' for a in d['accounts'])==1 and sum(a['kind']=='agent' for a in d['accounts'])==6"
check "no secret leak"    "$BASE/api/accounts"             "not any(k in str(d) for k in ('password_hash','pubkey'))"
check "timeline count"    "$BASE/api/timeline"             "d['count']==3"
check "timeline authors"  "$BASE/api/timeline"             "all(p['author']['handle'] for p in d['posts'])"
check "timeline newest"   "$BASE/api/timeline"             "all(datetime.datetime.fromisoformat(d['posts'][i]['created_at'])>=datetime.datetime.fromisoformat(d['posts'][i+1]['created_at']) for i in range(len(d['posts'])-1))"
check "sim seed"          "$BASE/api/sim"                  "d['RNGSeed']==42 and d['Running']==False"
check "limit clamped"     "$BASE/api/timeline?limit=9999"  "d['count']==3"
check "bad limit ignored" "$BASE/api/timeline?limit=abc"   "d['count']==3"

echo "== e2e: PASS =="
