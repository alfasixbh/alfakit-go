# AlfaKit for Laravel Go: playground

A Laravel Go (0.2, beta) app that serves AlfaKit panels. The server side is the Go module at
the root of this repository; the browser side is the published `@alfakit/react`, unchanged. The
same panel is built on Laravel Rust in `~/Herd/alfakit-rust`, so the two can be compared.

## Run it

```bash
export PATH="$HOME/sdk/go1.27.4/bin:$PATH"
go build -o app . && ./app migrate:fresh --seed   # SQLite in storage/database.sqlite
npm run build
./app serve --host 127.0.0.1 --port 8100
node tests/browser/smoke.mjs http://127.0.0.1:8100
```

Open http://127.0.0.1:8100/admin and sign in with the seeded local account, `admin@example.com` /
`password`. A second, read-only panel is at http://127.0.0.1:8100/team.

## Where the code is

The panel code is the module at the repository root (`github.com/alfasixbh/alfakit-go`,
used here through a `replace` directive); read `../PORTING.md`.

| File | What it does |
| --- | --- |
| `admin/admin.go` | The `/admin` and `/team` panels |
| `admin/posts.go` | The Posts resource: its data source, form and table |
| `models/panel_user.go` | How the panels show the signed-in user |
| `tests/feature/panel_test.go` | Pages and endpoints through HTTP and SQL |
| `tests/browser/smoke.mjs` | The walkthrough in Chrome |
