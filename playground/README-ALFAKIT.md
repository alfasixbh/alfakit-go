# AlfaKit for Laravel Go: playground

A Laravel Go (0.2, beta) app that serves AlfaKit panels. The server side is the Go module at
the root of this repository; the browser side is the published `@alfakit/react`, `@alfakit/vue`
or `@alfakit/svelte`, unchanged. The
same panel is built on Laravel Rust in `~/Herd/alfakit-rust`, so the two can be compared.

## Run it

```bash
export PATH="$HOME/sdk/go1.27.4/bin:$PATH"
go build -o app . && ./app migrate:fresh --seed   # SQLite in storage/database.sqlite
npm run build
./app serve --host 127.0.0.1 --port 8100
node tests/browser/smoke.mjs http://127.0.0.1:8100
```

The build holds a React, a Vue and a Svelte entry; `ALFAKIT_RENDERER=vue ./app serve …` (or
`svelte`) serves the same panels drawn by that renderer, and `../scripts/browser.sh vue 8311`
runs every browser script against it.

Open http://127.0.0.1:8100/admin and sign in with the seeded local account, `admin@example.com` /
`password`. A second, read-only panel is at http://127.0.0.1:8100/team.

## Public demo

`ALFAKIT_DEMO=true` turns the playground into the public demo (https://demo-go.alfakit.dev):
sample data rebuilt hourly by `./app demo:reset`, the shared login `demo@alfakit.dev` /
`password` on the sign-in page, and the safeguards a shared login needs. `DEMO.md` has the
build, systemd, timer and Nginx set-up.

## Where the code is

The panel code is the module at the repository root (`github.com/alfasixbh/alfakit-go`,
used here through a `replace` directive); read `../PORTING.md`.

| File | What it does |
| --- | --- |
| `admin/admin.go` | The `/admin`, `/team` and `/reports` panels |
| `admin/posts.go` | The Posts resource: its data source, form, table, relation managers and footer widgets |
| `admin/dashboard.go` | The dashboard's widgets and filters |
| `admin/comments.go` | Comments, nested under posts (`/admin/posts/{post}/comments`) |
| `models/panel_user.go` | How the panels show the signed-in user |
| `tests/feature/panel_test.go` | Pages and endpoints through HTTP and SQL |
| `tests/feature/widgets_test.go` | Dashboards, widgets, relation managers and nested resources through HTTP |
| `tests/browser/smoke.mjs` | The walkthrough in Chrome |
| `tests/browser/widgets.mjs` | Dashboards, widgets, relation managers and nested resources in Chrome (fresh seed) |
