#!/usr/bin/env bash
# Runs the playground's browser walkthroughs (playground/tests/browser/*.mjs) against one
# renderer: builds the playground, serves it with ALFAKIT_RENDERER set and runs each script on
# a freshly seeded database.
#
#   scripts/browser.sh [react|vue|svelte] [port] [script…]    # script: smoke, tables.mjs, …
#
# Defaults: react on port 8310, every script. One `npm run build` holds the entries of all
# three renderers; ALFAKIT_RENDERER picks the root view that loads one of them. Set
# SKIP_BUILD=1 to reuse the current Go binary and frontend build. The playground needs a .env
# (cp .env.example .env && ./app key:generate) and node_modules (npm ci); the scripts need
# Playwright (PLAYWRIGHT_FROM, see playground/tests/browser/smoke.mjs). The database is the
# playground's (its .env, or DATABASE_URL for PostgreSQL, MySQL or MariaDB), so run one
# renderer at a time. It stops the server it starts.
set -euo pipefail

renderer="${1:-react}"
port="${2:-8310}"
shift $(( $# < 2 ? $# : 2 ))
case "$renderer" in
  react | vue | svelte) ;;
  *) echo "renderer must be react, vue or svelte, not $renderer" >&2; exit 2 ;;
esac

cd "$(dirname "$0")/../playground"
if [ "${SKIP_BUILD:-}" != 1 ]; then
  go build -o app .
  npm run build > /dev/null
fi

export ALFAKIT_RENDERER="$renderer" APP_URL="http://127.0.0.1:$port"
scripts=()
for name in "$@"; do scripts+=("tests/browser/$(basename "${name%.mjs}").mjs"); done
[ ${#scripts[@]} -gt 0 ] || scripts=(tests/browser/*.mjs)
mkdir -p storage/logs
log="storage/logs/browser-$renderer.log"

seed() { ./app migrate:fresh --seed > storage/logs/seed.log 2>&1 || { cat storage/logs/seed.log >&2; exit 1; }; }
seed
./app serve --host 127.0.0.1 --port "$port" > "$log" 2>&1 &
server=$!
trap 'kill $server 2>/dev/null || true' EXIT
for _ in $(seq 1 100); do curl -fsS -o /dev/null "$APP_URL/up" 2> /dev/null && break || sleep 0.2; done
# The root view must load this renderer's entry.
entry="resources/js/app.tsx"
[ "$renderer" = react ] || entry="resources/js/$renderer/app.ts"
curl -fsS "$APP_URL/admin/login" | grep -q "$(node -e "const m=require('./public/build/manifest.json');process.stdout.write(m['$entry'].file)")" ||
  { echo "the server does not load $entry: is ALFAKIT_RENDERER read?" >&2; exit 1; }

status=0
for script in "${scripts[@]}"; do
  seed
  echo "== $renderer: $script"
  node "$script" "$APP_URL" || status=1
done
[ $status -eq 0 ] || { echo "server log: playground/$log" >&2; }
exit $status
