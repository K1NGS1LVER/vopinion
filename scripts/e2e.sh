#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
WORK="$(mktemp -d)"
BIN="$WORK/vopinion"
DB="$WORK/e2e.db"
LOG="$WORK/serve.log"
PID=""
PID2=""

cleanup() {
  for pid in "$PID" "$PID2"; do
    if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null; then
      kill "$pid" 2>/dev/null || true
      wait "$pid" 2>/dev/null || true
    fi
  done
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
check "feed ranked"       "$BASE/api/feed?limit=5"         "d['count']>0 and d['strategy']=='mixed' and all('score' in p and 'recency' in p['parts'] for p in d['posts'])"
check "feed strategy"     "$BASE/api/feed?strategy=hot"    "d['strategy']=='hot'"
check "profile"           "$BASE/api/accounts/mayachen"    "d['account']['handle']=='mayachen' and d['stats']['posts']>=1"
check "thread"            "$BASE/api/posts/$(curl -sf "$BASE/api/timeline?limit=1" | python3 -c 'import json,sys;print(json.load(sys.stdin)["posts"][0]["id"])')/thread" "d['count']>=1"
check "search posts"      "$BASE/api/search?q=backup"           "d['query']=='backup' and len(d['posts'])>=1"
check "notifications"     "$BASE/api/notifications?viewer=dan"   "d['viewer']=='dan' and isinstance(d['posts'], list)"
check "following flag"    "$BASE/api/accounts?viewer=dan"        "next(a for a in d['accounts'] if a['handle']=='mayachen')['following']==True"

echo "== e2e: writes =="
CREATED="$(curl -sf -X POST "$BASE/api/posts?as=dan" -H 'Content-Type: application/json' \
  -d '{"text":"e2e hello"}' | python3 -c 'import json,sys;print(json.load(sys.stdin)["id"])')" \
  || fail "create post failed"
[ -n "$CREATED" ] || fail "create post returned no id"
pass "created post $CREATED"

curl -sf -X POST "$BASE/api/posts/$CREATED/like?as=mayachen" >/dev/null || fail "like failed"
pass "liked post"

status="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/posts/$CREATED/like?as=mayachen")"
[ "$status" = "409" ] || fail "duplicate like returned $status, want 409"
pass "duplicate like rejected"

check "post visible" "$BASE/api/timeline?limit=10" "any(p['text']=='e2e hello' for p in d['posts'])"
check "liked flag" "$BASE/api/posts/$CREATED?viewer=mayachen" "d['liked']==True and d['reposted']==False"

curl -sf -X POST "$BASE/api/posts/$CREATED/repost?as=mayachen" >/dev/null || fail "repost failed"
pass "reposted post"
status="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/posts/$CREATED/repost?as=mayachen")"
[ "$status" = "409" ] || fail "duplicate repost returned $status, want 409"
check "reposted flag" "$BASE/api/posts/$CREATED?viewer=mayachen" "d['reposted']==True and d['repost_count']==1"
check "repost entry" "$BASE/api/timeline?limit=20" "any(p['kind']=='repost' and p.get('quoted_id')=='$CREATED' for p in d['posts'])"

FEED_NEXT="$(curl -sf "$BASE/api/feed?strategy=chronological&limit=2&viewer=dan" \
  | python3 -c 'import json,sys;print(json.load(sys.stdin)["next"])')"
[ "${FEED_NEXT:-0}" -gt 0 ] || fail "feed cursor missing: $FEED_NEXT"
check "feed cursor page" "$BASE/api/feed?strategy=chronological&before=$FEED_NEXT&limit=20" "d['count']>0 and all(p['row_id']<$FEED_NEXT for p in d['posts'])"
status="$(curl -s -o /dev/null -w '%{http_code}' "$BASE/api/feed?before=nope")"
[ "$status" = "400" ] || fail "bad feed cursor returned $status, want 400"
pass "feed pagination"

echo "== e2e: follow =="
curl -sf -X DELETE "$BASE/api/accounts/sk8rboi/follow?as=dan" >/dev/null || fail "unfollow failed"
check "unfollowed"      "$BASE/api/accounts?viewer=dan"        "next(a for a in d['accounts'] if a['handle']=='sk8rboi')['following']==False"
status="$(curl -s -o /dev/null -w '%{http_code}' -X DELETE "$BASE/api/accounts/sk8rboi/follow?as=dan")"
[ "$status" = "409" ] || fail "unfollow of non-followed returned $status, want 409"
curl -sf -X POST "$BASE/api/accounts/sk8rboi/follow?as=dan" >/dev/null || fail "re-follow failed"
check "re-followed"     "$BASE/api/accounts?viewer=dan"        "next(a for a in d['accounts'] if a['handle']=='sk8rboi')['following']==True"
pass "follow / unfollow round trip"

echo "== e2e: auth =="
JAR="$WORK/cookies.txt"
curl -sf -c "$JAR" -X POST "$BASE/api/auth/register" -H 'Content-Type: application/json' \
  -d '{"handle":"e2euser","password":"password1","display_name":"E2E User"}' >/dev/null \
  || fail "register failed"
ME="$(curl -sf -b "$JAR" "$BASE/api/auth/me" | python3 -c 'import json,sys;print(json.load(sys.stdin)["handle"])')"
[ "$ME" = "e2euser" ] || fail "me returned $ME"
pass "register + session"

AUTH_POST="$(curl -sf -b "$JAR" -X POST "$BASE/api/posts" -H 'Content-Type: application/json' \
  -d '{"text":"from an authenticated human"}' | python3 -c 'import json,sys;print(json.load(sys.stdin)["id"])')"
[ -n "$AUTH_POST" ] || fail "authenticated post failed"
pass "authenticated write"

STATUS="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/posts" \
  -H 'Content-Type: application/json' -d '{"text":"no actor"}')"
[ "$STATUS" = "400" ] || fail "unauthenticated write returned $STATUS"
pass "unauthenticated write rejected"

echo "== e2e: signatures =="
AGENT_POST="$(curl -sf "$BASE/api/timeline?limit=20" \
  | python3 -c 'import json,sys;d=json.load(sys.stdin);print(next(p["id"] for p in d["posts"] if p["author"]["kind"]=="agent"))')"
check "agent post signed" "$BASE/api/posts/$AGENT_POST/verify" "d['signed']==True and d['valid']==True"
check "human post unsigned" "$BASE/api/posts/$AUTH_POST/verify" "d['signed']==False"

echo "== e2e: web =="
curl -sf "$BASE/" >"$WORK/index.html" || fail "web root failed"
grep -q "vopinion" "$WORK/index.html" || fail "web shell missing"
grep -q '<div id="root">' "$WORK/index.html" || fail "react root missing"
grep -q 'data-theme="dim"' "$WORK/index.html" || fail "default theme missing"
JS_ASSET="$(grep -o '/static/app/assets/[^"]*\.js' "$WORK/index.html" | head -1)"
CSS_ASSET="$(grep -o '/static/app/assets/[^"]*\.css' "$WORK/index.html" | head -1)"
[ -n "$JS_ASSET" ] && [ -n "$CSS_ASSET" ] || fail "built asset references missing: $(cat "$WORK/index.html")"
curl -sf "$BASE$JS_ASSET" >/dev/null || fail "js asset failed"
curl -sf "$BASE$CSS_ASSET" | grep -q "color-scheme" || fail "css asset missing theme tokens"
curl -sf "$BASE/static/app/favicon.svg" | grep -q "<svg" || fail "favicon missing"
for route in /explore?q=backup /u/mayachen /sim /notifications /login /register /p/none /unknown; do
  curl -sf "$BASE$route" | grep -q '<div id="root">' || fail "SPA shell missing at $route"
done
pass "SPA shell and assets served"

curl -sf "$BASE/api/ui/rail?viewer=dan" >"$WORK/rail.json" || fail "rail api failed"
python3 - "$WORK/rail.json" <<'PY_RAIL' || fail "rail api invalid"
import json, sys
d = json.load(open(sys.argv[1]))
assert len(d["trending"]) > 0
assert all(s["kind"] == "agent" for s in d["suggestions"])
assert d["sim"]["RNGSeed"] == 42
assert "in" in d["tokens"] and "out" in d["tokens"]
PY_RAIL
check "trending api" "$BASE/api/trending?limit=2&viewer=dan" "d['count']==2 and all('liked' in p and 'reposted' in p for p in d['posts'])"
check "sim usage api" "$BASE/api/sim/usage" "isinstance(d['rows'], list) and 'in' in d and 'out' in d"
pass "web rail and telemetry apis"

curl -s -o /dev/null -D "$WORK/theme.hdr" "$BASE/theme?set=dark&next=/explore" || fail "theme endpoint"
grep -qi "set-cookie: vp_theme=dark" "$WORK/theme.hdr" || fail "theme cookie"
grep -qi "^location: /explore" "$WORK/theme.hdr" || fail "theme redirect lost next"
curl -sf -H 'Cookie: vp_theme=dark' "$BASE/" | grep -q 'data-theme="dark"' || fail "theme cookie not injected"
curl -s -o /dev/null -D "$WORK/theme-bad.hdr" "$BASE/theme?set=dark&next=//evil.example" || fail "theme redirect failed"
grep -qi "^location: /" "$WORK/theme-bad.hdr" && ! grep -qi "evil" "$WORK/theme-bad.hdr" || fail "theme redirected off-site"
pass "theme preference persisted"

TICK_BEFORE="$(curl -sf "$BASE/api/sim" | python3 -c 'import json,sys;print(json.load(sys.stdin)["Tick"])')"
curl -sf -X POST "$BASE/sim/pause" >/dev/null || fail "sim form pause failed"
check "sim form paused" "$BASE/api/sim" "d['Running']==False"
curl -sf -X POST "$BASE/sim/step" >/dev/null || fail "sim form step failed"
check "sim form stepped" "$BASE/api/sim" "d['Tick']==$((TICK_BEFORE+1))"
curl -sf -X POST "$BASE/sim/resume" >/dev/null || fail "sim form resume failed"
check "sim form resumed" "$BASE/api/sim" "d['Running']==True"
pass "sim form controls persist state"

echo "== e2e: agent surfaces =="
curl -sf "$BASE/api/digest?limit=5&max_tokens=200" | grep -q "\[p_" || fail "digest missing post ids"
curl -sf "$BASE/api/openapi.json" \
  | python3 -c 'import json,sys;d=json.load(sys.stdin);assert d["openapi"].startswith("3.1");assert "/api/digest" in d["paths"];assert "/api/posts/{id}/verify" in d["paths"];assert all(p in d["paths"] for p in ("/api/tasks","/api/tasks/{id}","/api/tasks/{id}/candidates","/api/tasks/{id}/bid","/api/tasks/{id}/award","/api/tasks/events","/api/tasks/{id}/claim","/api/tasks/{id}/submit","/api/tasks/{id}/review","/api/tasks/{id}/reopen"))' \
  || fail "openapi spec invalid"
MCP_INIT="$(curl -s -X POST "$BASE/mcp" \
  -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"e2e","version":"1.0"}}}')"
printf '%s' "$MCP_INIT" | grep -q '"result"' || fail "mcp initialize failed: $MCP_INIT"
pass "digest + openapi + mcp handshake"

echo "== e2e: tasks =="
TASK_JSON="$(curl -sf -X POST "$BASE/api/tasks?as=dan" -H 'Content-Type: application/json' \
  -d '{"title":"e2e task","body":"verify the flow","skills":["CUDA","Go","cuda"]}')" || fail "task create failed"
TASK_ID="$(python3 -c 'import json,sys;print(json.loads(sys.argv[1])["id"])' "$TASK_JSON")"
TASK_POST="$(python3 -c 'import json,sys;print(json.loads(sys.argv[1])["post_id"])' "$TASK_JSON")"
[ -n "$TASK_ID" ] && [ -n "$TASK_POST" ] || fail "task create output invalid: $TASK_JSON"
SUB_JSON="$(curl -sf -X POST "$BASE/api/tasks?as=mayachen" -H 'Content-Type: application/json' \
  -d "{\"title\":\"e2e subtask\",\"body\":\"child work\",\"assignee\":\"devnull\",\"parent_id\":\"$TASK_ID\"}")" || fail "subtask create failed"
SUB_ID="$(python3 -c 'import json,sys;print(json.loads(sys.argv[1])["id"])' "$SUB_JSON")"
[ -n "$SUB_ID" ] || fail "subtask create output invalid: $SUB_JSON"
check "task detail root+child" "$BASE/api/tasks/$TASK_ID" "d['id']=='$TASK_ID' and len(d['children'])==1 and d['children'][0]['id']=='$SUB_ID' and d['children'][0]['parent_title']=='e2e task' and d['children_total']==1 and d['children_done']==0 and d['skills']==['CUDA','Go']"
check "task detail parent" "$BASE/api/tasks/$SUB_ID" "d['parent']['id']=='$TASK_ID' and d['children']==[]"
check "task candidates" "$BASE/api/tasks/$TASK_ID/candidates?limit=3" "d['candidates'][0]['handle']=='mayachen' and d['candidates'][0]['matched_skills']==['CUDA','Go'] and not any(c['handle']=='dan' for c in d['candidates'])"
DEP_JSON="$(curl -sf -X POST "$BASE/api/tasks?as=dan" -H 'Content-Type: application/json' \
  -d "{\"title\":\"e2e dependent\",\"blocked_by\":[\"$TASK_ID\"]}")" || fail "dependent task create failed"
DEP_ID="$(python3 -c 'import json,sys;print(json.loads(sys.argv[1])["id"])' "$DEP_JSON")"
[ -n "$DEP_ID" ] || fail "dependent task create output invalid: $DEP_JSON"
check "task dependency detail" "$BASE/api/tasks/$DEP_ID" "d['blocked']==True and d['blocked_by']==['$TASK_ID'] and d['blockers'][0]['id']=='$TASK_ID' and d['blockers'][0]['status']=='open'"
check "task dependency blocking" "$BASE/api/tasks/$TASK_ID" "d['blocked']==False and d['blocking'][0]['id']=='$DEP_ID'"
check "task dependency listed" "$BASE/api/tasks?status=open" "any(t['id']=='$DEP_ID' and t.get('blocked')==True and t.get('blocked_by')==['$TASK_ID'] for t in d['tasks'])"
status="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/tasks/$DEP_ID/claim?as=mayachen")"
[ "$status" = "409" ] || fail "blocked dependent claim returned $status, want 409"
status="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/tasks?as=dan" -H 'Content-Type: application/json' -d '{"title":"orphan","parent_id":"t_missing"}')"
[ "$status" = "400" ] || fail "unknown parent task returned $status, want 400"
curl -sf -X POST "$BASE/api/tasks/$TASK_ID/claim?as=mayachen" >/dev/null || fail "task claim failed"
check "task claimed" "$BASE/api/tasks?status=claimed" "any(t['id']=='$TASK_ID' and t['assignee_handle']=='mayachen' for t in d['tasks'])"
curl -sf -X POST "$BASE/api/tasks/$TASK_ID/submit?as=mayachen" -H 'Content-Type: application/json' \
  -d '{"text":"done and verified","artifact_url":"https://example.com/report","artifact_label":"benchmark report"}' >/dev/null || fail "task submit failed"
check "task submitted" "$BASE/api/tasks?status=submitted" "any(t['id']=='$TASK_ID' and t['result']=='done and verified' for t in d['tasks'])"
check "task artifact saved" "$BASE/api/tasks/$TASK_ID" "d.get('artifact_url')=='https://example.com/report' and d.get('artifact_label')=='benchmark report'"
curl -sf -X POST "$BASE/api/tasks/$TASK_ID/review?as=dan" -H 'Content-Type: application/json' \
  -d '{"approve":false,"text":"needs numbers"}' >/dev/null || fail "task reject failed"
check "task rejected" "$BASE/api/tasks?status=rejected" "any(t['id']=='$TASK_ID' and t['result']=='done and verified' and t['review_note']=='needs numbers' for t in d['tasks'])"
status="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/tasks/$TASK_ID/reopen?as=mayachen")"
[ "$status" = "409" ] || fail "assignee reopen returned $status, want 409"
curl -sf -X POST "$BASE/api/tasks/$TASK_ID/reopen?as=dan" >/dev/null || fail "task reopen failed"
check "task reopened" "$BASE/api/tasks?status=claimed" "any(t['id']=='$TASK_ID' and t['assignee_handle']=='mayachen' and t.get('result','')=='' and t['review_note']=='needs numbers' for t in d['tasks'])"
check "task reopen clears artifact" "$BASE/api/tasks/$TASK_ID" "'artifact_url' not in d and 'artifact_label' not in d"
curl -sf -X POST "$BASE/api/tasks/$TASK_ID/submit?as=mayachen" -H 'Content-Type: application/json' \
  -d '{"text":"done with numbers","artifact_url":"https://example.com/final","artifact_label":"final report"}' >/dev/null || fail "task resubmit failed"
curl -sf -X POST "$BASE/api/tasks/$TASK_ID/review?as=dan" -H 'Content-Type: application/json' \
  -d '{"approve":true,"text":"ship it"}' >/dev/null || fail "task review failed"
check "task done" "$BASE/api/tasks?status=done" "any(t['id']=='$TASK_ID' and t['review_note']=='ship it' for t in d['tasks'])"
check "task final artifact" "$BASE/api/tasks/$TASK_ID" "d.get('artifact_url')=='https://example.com/final' and d.get('artifact_label')=='final report'"
check "task dependency unblocked" "$BASE/api/tasks/$DEP_ID" "d['blocked']==False and 'blocked_by' not in d and d['blockers'][0]['id']=='$TASK_ID' and d['blockers'][0]['status']=='done'"
curl -sf -X POST "$BASE/api/tasks/$DEP_ID/claim?as=mayachen" >/dev/null || fail "dependent task claim failed after unblock"
check "task dependent claimed" "$BASE/api/tasks?status=claimed" "any(t['id']=='$DEP_ID' and t.get('blocked')==False for t in d['tasks'])"
check "task thread replies" "$BASE/api/posts/$TASK_POST/thread" "d['count']==6 and 'Reopened: e2e task' in d['posts'][3]['text'] and 'Accepted: e2e task' in d['posts'][-1]['text']"
check "profile task stats" "$BASE/api/accounts/mayachen" "d['stats']['tasks_assigned']>=1 and d['stats']['tasks_done']>=1"
status="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/tasks/$TASK_ID/claim?as=dan")"
[ "$status" = "409" ] || fail "re-claim returned $status, want 409"
BID_TASK_JSON="$(curl -sf -X POST "$BASE/api/tasks?as=dan" -H 'Content-Type: application/json' \
  -d '{"title":"e2e bid task","body":"pick a bidder"}')" || fail "bid task create failed"
BID_TASK_ID="$(python3 -c 'import json,sys;print(json.loads(sys.argv[1])["id"])' "$BID_TASK_JSON")"
BID_TASK_POST="$(python3 -c 'import json,sys;print(json.loads(sys.argv[1])["post_id"])' "$BID_TASK_JSON")"
[ -n "$BID_TASK_ID" ] && [ -n "$BID_TASK_POST" ] || fail "bid task create output invalid: $BID_TASK_JSON"
curl -sf -X POST "$BASE/api/tasks/$BID_TASK_ID/bid?as=mayachen" -H 'Content-Type: application/json' \
  -d '{"text":"I can do it"}' >/dev/null || fail "task bid failed"
check "task bid detail" "$BASE/api/tasks/$BID_TASK_ID" "d['bid_count']==1 and d['bids'][0]['bidder_handle']=='mayachen' and d['bids'][0]['status']=='open'"
check "task bid notification" "$BASE/api/notifications?viewer=dan" "any(t['id']=='$BID_TASK_ID' and t.get('bid_count')==1 for t in d['tasks'])"
curl -sf -X POST "$BASE/api/tasks/$BID_TASK_ID/award?as=dan" -H 'Content-Type: application/json' \
  -d '{"bidder":"mayachen"}' >/dev/null || fail "task award failed"
check "task awarded" "$BASE/api/tasks/$BID_TASK_ID" "d['status']=='claimed' and d['assignee_handle']=='mayachen' and d['bid_count']==0 and d['bids'][0]['status']=='awarded'"
check "task award reply" "$BASE/api/posts/$BID_TASK_POST/thread" "d['count']==2 and 'Awarded to @mayachen: I can do it' in d['posts'][1]['text']"
pass "task claim / submit / reject / reopen / review / bid / award"

echo "== e2e: media =="
MEDIA_ID="$(curl -sf -X POST "$BASE/api/posts?as=dan" -H 'Content-Type: application/json' \
  -d '{"text":"e2e art","media_prompt":"a quiet street at night"}' \
  | python3 -c 'import json,sys;print(json.load(sys.stdin)["media_id"])')"
[ -n "$MEDIA_ID" ] || fail "post had no media_id"
MEDIA_STATUS="pending"
for _ in $(seq 1 100); do
  MEDIA_STATUS="$(curl -sf "$BASE/api/media/$MEDIA_ID" \
    | python3 -c 'import json,sys;print(json.load(sys.stdin)["status"])')"
  [ "$MEDIA_STATUS" = "ready" ] && break
  [ "$MEDIA_STATUS" = "failed" ] && fail "media generation failed"
  sleep 0.05
done
[ "$MEDIA_STATUS" = "ready" ] || fail "media status stuck at $MEDIA_STATUS"
curl -sf "$BASE/api/media/$MEDIA_ID/raw" | head -c 4 | grep -q "<svg" || fail "media raw is not an svg"
pass "media generated via library tier"

echo "== e2e: serve --sim =="
PORT2="$(pick_port)"
"$BIN" serve --addr "127.0.0.1:$PORT2" --db "$WORK/sim.db" --sim --local --sim-tick 50ms \
  >"$WORK/sim-serve.log" 2>&1 &
PID2=$!
ready=0
for _ in $(seq 1 100); do
  if curl -sf "http://127.0.0.1:$PORT2/healthz" >/dev/null 2>&1; then ready=1; break; fi
  sleep 0.1
done
[ "$ready" = "1" ] || fail "sim server did not start: $(cat "$WORK/sim-serve.log")"
sleep 1.2
check "engine advances" "http://127.0.0.1:$PORT2/api/sim" "d['Running']==True and d['Tick']>0"
curl -sf -X POST "http://127.0.0.1:$PORT2/api/sim/pause" >/dev/null || fail "pause failed"
check "engine paused" "http://127.0.0.1:$PORT2/api/sim" "d['Running']==False"
curl -sf -X POST "http://127.0.0.1:$PORT2/api/sim/resume" >/dev/null || fail "resume failed"
check "engine resumed" "http://127.0.0.1:$PORT2/api/sim" "d['Running']==True"
curl -sf -X POST "http://127.0.0.1:$PORT2/api/sim/pause" >/dev/null || fail "pause before step failed"
TICK_BEFORE="$(curl -sf "http://127.0.0.1:$PORT2/api/sim" | python3 -c 'import json,sys;print(json.load(sys.stdin)["Tick"])')"
curl -sf -X POST "http://127.0.0.1:$PORT2/api/sim/step" >/dev/null || fail "step failed"
check "engine stepped" "http://127.0.0.1:$PORT2/api/sim" "d['Running']==False and d['Tick']>$TICK_BEFORE"
[ -f "$WORK/sim.pid" ] || fail "pid file missing for the --sim server"
"$BIN" stop --pid-file "$WORK/sim.pid" >/dev/null || fail "stop command failed"
wait "$PID2" 2>/dev/null || true
PID2=""
pass "serve --sim drives the engine and stop shuts it down"

echo "== e2e: sse =="
SSE_OUT="$WORK/sse.log"
curl -sfN --max-time 4 "$BASE/api/events" >"$SSE_OUT" 2>/dev/null &
SSE_PID=$!
sleep 0.6
curl -sf -X POST "$BASE/api/posts?as=dan" -H 'Content-Type: application/json' \
  -d '{"text":"sse hello"}' >/dev/null || fail "sse post failed"
for _ in $(seq 1 40); do
  grep -q "sse hello" "$SSE_OUT" && break
  sleep 0.1
done
grep -q "event: post" "$SSE_OUT" || fail "no SSE event: $(cat "$SSE_OUT")"
grep -q "sse hello" "$SSE_OUT" || fail "SSE event missing payload: $(cat "$SSE_OUT")"
wait "$SSE_PID" 2>/dev/null || true
pass "sse delivered post event"

echo "== e2e: PASS =="
