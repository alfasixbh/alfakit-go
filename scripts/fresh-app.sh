#!/usr/bin/env bash
# Proves the generators on a fresh Laravel Go application: `laravel new --go`, AlfaKit from this
# checkout (a replace directive), alfakit:install, a migration with one column of each kind,
# every make:alfakit-* command, alfakit:doctor, then the panel in Chrome
# (scripts/generated-app.mjs).
#
#   scripts/fresh-app.sh [directory] [port] [react|vue|svelte]
#
# The renderer (default react) is passed to `alfakit:install --renderer`: Laravel Go's starter
# is React's, so for vue and svelte the installer adds the framework, its Vite plugin and the
# panel's own entry beside the application's React pages.
# Needs Go 1.27, the laravel CLI (~/.laravel/bin), npm and Playwright (see generated-app.mjs).
# SWITCH_FROM=react installs that renderer first and then switches to this one with --force.
# The application uses SQLite, or the empty database ALFAKIT_DATABASE_URL names
# (mysql://, mariadb:// or postgres://; create it first). It stops the server it starts.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
target="${1:-$(mktemp -d)/fresh-app}"
port="${2:-8310}"
renderer="${3:-react}"
case "$renderer" in
  react | vue | svelte) ;;
  *) echo "renderer must be react, vue or svelte, not $renderer" >&2; exit 2 ;;
esac
laravel="${LARAVEL:-$HOME/.laravel/bin/laravel}"

mkdir -p "$(dirname "$target")"
cd "$(dirname "$target")"
"$laravel" new "$(basename "$target")" --go < /dev/null
cd "$target"

database="${ALFAKIT_DATABASE_URL:-}"
case "$database" in
"")
	# SQLite instead of the starter's PostgreSQL.
	sed -i.bak 's#go.laravel.com/db/postgres#go.laravel.com/db/sqlite#; s#postgres.Driver#sqlite.Driver#' bootstrap/app.go
	database=sqlite:storage/database.sqlite
	;;
mysql://* | mariadb://*)
	sed -i.bak 's#go.laravel.com/db/postgres#go.laravel.com/db/mysql#; s#postgres.Driver#mysql.Driver#' bootstrap/app.go
	;;
esac
sed -i.bak "s#^DATABASE_URL=.*#DATABASE_URL=$database#" .env
rm -f bootstrap/app.go.bak .env.bak

# AlfaKit's package, as the README says: go get, then Packages in bootstrap/app.go.
go mod edit -require=github.com/alfasixbh/alfakit-go@v0.0.0 -replace=github.com/alfasixbh/alfakit-go="$root"
perl -0pi -e 's#import \(\n\tlaravel "go.laravel.com"#import (\n\talfakit "github.com/alfasixbh/alfakit-go"\n\tlaravel "go.laravel.com"#; s#return laravel.Options\{\n#return laravel.Options{\n\t\tPackages: []laravel.Package{alfakit.Package()},\n\n#' bootstrap/app.go
go mod tidy
go build -o app .

if [ -n "${SWITCH_FROM:-}" ]; then
	# Installed for another renderer first, then switched as the README says (--force).
	./app alfakit:install --renderer="$SWITCH_FROM" < /dev/null
	./app alfakit:install --renderer="$renderer" --force < /dev/null
else
	./app alfakit:install --renderer="$renderer" < /dev/null
fi

cat > database/migrations/2026_12_09_000000_create_blog_tables.go <<'EOF'
package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createBlogTables(ctx context.Context) error {
	if err := schema.Create(ctx, "categories", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.Timestamps()
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "posts", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("category_id").Nullable().Constrained()
		table.String("title")
		table.Text("body").Nullable()
		table.Text("summary").Nullable()
		table.JSON("metadata").Nullable()
		table.Date("published_on").Nullable()
		table.DateTime("published_at").Nullable()
		table.Time("reminder").Nullable()
		table.Integer("views").Default(0)
		table.Decimal("price", 8, 2).Nullable()
		table.Boolean("is_featured").Default(false)
		table.String("contact_email").Nullable()
		table.String("website_url").Nullable()
		table.String("cover_image").Nullable()
		table.String("accent_color").Nullable()
		table.Timestamps()
		table.SoftDeletes()
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "comments", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("post_id").Constrained()
		table.Text("body")
		table.String("author_name")
		table.Timestamps()
	})
}
EOF
perl -0pi -e 's#(\{Name: "0001_01_01_000002_create_jobs_table", Run: createJobsTable\},)#$1\n\t{Name: "2026_12_09_000000_create_blog_tables", Run: createBlogTables},#' database/migrations/migrations.go
go build -o app .
./app migrate < /dev/null
ALFAKIT_USER_PASSWORD=password ./app make:alfakit-user --name="Ada Admin" --email=admin@example.com < /dev/null

./app make:alfakit-resource Post --generate --view < /dev/null
./app make:alfakit-resource Category --generate < /dev/null
./app make:alfakit-relation-manager Post comments < /dev/null
./app make:alfakit-page Reports < /dev/null
./app make:alfakit-widget StatsOverview < /dev/null

gofmt -l . | grep -v node_modules && { echo "generated code is not gofmt-formatted"; exit 1; } || true
go vet ./...
go build -o app .
npm run build > /dev/null
./app alfakit:doctor --strict < /dev/null
entry="resources/js/alfakit/app.ts"
[ "$renderer" = react ] && entry="resources/js/alfakit/app.tsx"
grep -q "from '@alfakit/$renderer'" "$entry" || { echo "$entry does not use @alfakit/$renderer"; exit 1; }

./app serve --host 127.0.0.1 --port "$port" > storage/logs/serve.log 2>&1 &
server=$!
trap 'kill $server 2>/dev/null || true' EXIT
for _ in $(seq 1 50); do curl -fs "http://127.0.0.1:$port/up" > /dev/null && break || sleep 0.2; done
# The panel's page loads this renderer's built entry.
built="$(node -e "process.stdout.write(require('./public/build/manifest.json')['$entry'].file)")"
curl -fsS "http://127.0.0.1:$port/admin/login" | grep -q "$built" || { echo "/admin/login does not load $entry"; exit 1; }
node "$root/scripts/generated-app.mjs" "http://127.0.0.1:$port"
