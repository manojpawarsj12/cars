#!/usr/bin/env sh
# End-to-end check against a running server. CI runs it against both `go run`
# (dev) and the Docker image (prod) so the two can't drift apart.
# Works in both modes (images from disk, or redirects to the CDN).
# Usage: scripts/smoke.sh http://localhost:8080
set -eu
BASE="${1:-http://localhost:8080}"

fail() { echo "FAIL: $*" >&2; exit 1; }

for i in $(seq 1 30); do curl -fs "$BASE/healthz" >/dev/null && break; sleep 1; done
curl -fs "$BASE/healthz" | grep -q ok || fail "healthz"

curl -fs "$BASE/" | grep -q "<title>Cat Memes</title>" || fail "frontend"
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
