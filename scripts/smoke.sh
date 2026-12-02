#!/usr/bin/env sh
# End-to-end check against a running server (vite preview or the deployed Worker).
# Usage: scripts/smoke.sh http://localhost:4173
set -eu
BASE="${1:-http://localhost:4173}"

fail() { echo "FAIL: $*" >&2; exit 1; }

for i in $(seq 1 30); do curl -fs "$BASE/healthz" >/dev/null && break; sleep 1; done
curl -fs "$BASE/healthz" | grep -q ok || fail "healthz"

curl -fs "$BASE/" | grep -q "<title>Cat Memes" || fail "frontend"
curl -fs "$BASE/" | grep -q "%SITE_URL%" && fail "SITE_URL not filled in (vite build)"
curl -fsI "$BASE/" | grep -qi '^cache-control: .*stale-while-revalidate' || fail "page cache-control (web/_headers)"
css=$(curl -fs "$BASE/" | grep -o '/assets/[^"]*\.css' | head -1)
[ -n "$css" ] || fail "page links no built stylesheet (vite build)"
curl -fsI "$BASE$css" | grep -qi '^cache-control: .*immutable' || fail "stylesheet $css"
curl -fs "$BASE/api/cats?limit=2" | grep -q '"total"' || fail "list"
curl -fs "$BASE/api/cats/random" | grep -q '"url"' || fail "random json"

# /cats/1 is either the image itself or a redirect to it on the CDN; -L follows it.
headers=$(curl -fsIL "$BASE/cats/1")
echo "$headers" | grep -qi '^content-type: image/' || fail "image content-type"
echo "$headers" | grep -qi '^cache-control: .*immutable' || fail "image cache-control"

[ "$(curl -s -o /dev/null -w '%{http_code}' "$BASE/cats/random")" = 302 ] || fail "random redirect"
curl -fsL -o /dev/null "$BASE/cats/random" || fail "follow random redirect"
[ "$(curl -s -o /dev/null -w '%{http_code}' "$BASE/cats/999999")" = 404 ] || fail "404"

echo "smoke OK: $BASE"
