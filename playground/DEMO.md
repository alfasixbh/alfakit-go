# Deploying the public demo (AlfaKit for Laravel Go)

The playground doubles as the public demo of the Go port: one binary, SQLite, the published
`@alfakit/react` renderer, behind Nginx and Cloudflare at **https://demo-go.alfakit.dev**.
`ALFAKIT_DEMO=true` turns demo mode on; without it the playground behaves as it always has.

## What demo mode does

- **Sample data.** `demo:reset` drops every table, migrates and runs the `demo` seeder alone:
  the shared account, seven writers, 140 posts over the last year (with comments, tags and
  notes), 64 articles (ratings, a few without an author, a few in the trash), 12 showcase
  items with every field filled, 6 categories, 12 tags and 3 notifications. A fixed random
  seed gives the same data on every reset, dated relative to the moment of the reset.
- **One shared login**, shown (translated, English and Arabic) above the sign-in form of every
  panel: **demo@alfakit.dev / password**. `/` redirects to `/admin`.
- **Hourly reset** on the hour (UTC). The sidebar shows "Demo data resets every hour. Next reset
  in N min." The count is worked out on each page visit. While a reset runs (about a second), every request except `/up` gets a 503
  "Back shortly" page that reloads itself. The reset also empties the uploads (the temporary
  ones in `storage/app/private/alfakit-tmp`, and everything on the public disk,
  `storage/app/public`: showcase covers and attachments and rich-editor images) and
  signs everyone out (the sessions live in the database). The database file is never deleted,
  so the running server needs no restart.
- **Safeguards.**
  - No registration, password reset, email verification or profile page on `/admin`. Everyone
    shares the account, so nobody can change its email or password.
  - Request bodies are capped at 1 MB, uploads at 5 MB and 3 files per request. HTML, SVG and
    script uploads are always refused, and rich text is sanitised on save.
  - Writes (every non-GET request) are rate limited per visitor IP, not per user, because
    everyone is the same user: 120 a minute and 1,500 an hour. Uploads are limited to 20 a
    minute and 100 an hour. Over the limit, the visitor gets a 429.
  - No mail leaves the server (`MAIL_MAILER=log`, and nothing in demo mode sends any), queued
    work runs in the request (`QUEUE_CONNECTION=sync`), and the server makes no outbound
    calls. Visitors' browsers load the Instrument Sans font from fonts.bunny.net.
  - `demo:reset` refuses to run unless `ALFAKIT_DEMO=true`, so it can't wipe a development
    database.
  - Anything else a visitor does (deleting every post, say) lasts until the next hourly reset.

The code is in `demo/` (the switch, the maintenance page, the limits), `admin/demo.go` (the
panels in demo mode), `commands/demo_reset.go`, `database/seeders/demo.go` and
`resources/lang/{en,ar}/demo.json`. It is tested by `tests/demo` (Go) and
`tests/browser/demo/walkthrough.mjs` (Chrome).

## Build

Build from a checkout of the whole repository: the playground uses the module at the root
through a `replace` directive. You need Go 1.27 and Node 22+.

```bash
cd playground
npm ci && npm run build                                                   # public/build
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o app .         # one static binary (~65 MB)
```

The demo uses the React renderer. The build holds the Vue and Svelte entries too, and
`ALFAKIT_RENDERER=vue` (or `svelte`) in the unit's `Environment=` would switch the whole demo.
That variable is read when the binary starts, before `.env` is loaded, so it must be in the
unit, not in `.env`.

## Install on the server

The server needs only the binary, `public/` and a writable `storage/`. It does not need Go
or Node.

```bash
sudo useradd --system --home /var/www/alfakit-go-demo --shell /usr/sbin/nologin alfakit
sudo mkdir -p /var/www/alfakit-go-demo/storage
rsync -a app public /var/www/alfakit-go-demo/        # from playground/ on the build machine
sudo chown -R alfakit:alfakit /var/www/alfakit-go-demo
cd /var/www/alfakit-go-demo
sudo -u alfakit ./app key:generate --show             # paste the key into .env below
sudo -u alfakit nano .env                             # the environment below
sudo chmod 600 .env
sudo -u alfakit ./app demo:reset                      # creates storage/database.sqlite and seeds it
```

### Environment (`/var/www/alfakit-go-demo/.env`)

```ini
APP_NAME="AlfaKit Go demo"
APP_ENV=production
APP_DEBUG=false
APP_KEY=base64:...                     # ./app key:generate --show
APP_URL=https://demo-go.alfakit.dev    # production answers only for this host

SERVER_HOST=127.0.0.1
SERVER_PORT=8211
TRUSTED_PROXIES=127.0.0.1,::1          # Nginx; its X-Forwarded-For/-Proto are believed

ALFAKIT_DEMO=true

DATABASE_URL=sqlite:storage/database.sqlite
SESSION_DRIVER=database                # the reset signs everyone out
SESSION_LIFETIME=120
CACHE_STORE=database                   # rate-limit counters
QUEUE_CONNECTION=sync
MAIL_MAILER=log
BROADCAST_CONNECTION=log
FILESYSTEM_DISK=local
INERTIA_SSR=false
BCRYPT_ROUNDS=12
LOG_CHANNEL=stderr                     # journald
LOG_LEVEL=warning
OTEL_SDK_DISABLED=true
```

You don't need to configure SQLite: Laravel Go's driver already opens it with WAL journaling,
a 5-second `busy_timeout`, foreign keys and immediate write transactions. Leave
`QUEUE_CONNECTION=sync` and `MAIL_MAILER=log` as they are.

### systemd: the server

```ini
# /etc/systemd/system/alfakit-go-demo.service
[Unit]
Description=AlfaKit Go public demo
After=network.target

[Service]
User=alfakit
Group=alfakit
WorkingDirectory=/var/www/alfakit-go-demo
ExecStart=/var/www/alfakit-go-demo/app
Environment=ALFAKIT_RENDERER=react
Restart=always
RestartSec=2
# Stop gracefully: Laravel Go finishes in-flight requests for up to 20 s.
TimeoutStopSec=25
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=/var/www/alfakit-go-demo/storage
MemoryMax=1G

[Install]
WantedBy=multi-user.target
```

Running the binary with no arguments serves on `SERVER_HOST:SERVER_PORT` (127.0.0.1:8211).
`/up` answers 200 once it is up.

### systemd: the hourly reset

```ini
# /etc/systemd/system/alfakit-go-demo-reset.service
[Unit]
Description=Reset the AlfaKit Go public demo

[Service]
Type=oneshot
User=alfakit
Group=alfakit
WorkingDirectory=/var/www/alfakit-go-demo
ExecStart=/var/www/alfakit-go-demo/app demo:reset
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=/var/www/alfakit-go-demo/storage
```

```ini
# /etc/systemd/system/alfakit-go-demo-reset.timer
[Unit]
Description=Reset the AlfaKit Go public demo every hour

[Timer]
OnCalendar=*-*-* *:00:00 UTC
AccuracySec=1s

[Install]
WantedBy=timers.target
```

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now alfakit-go-demo.service alfakit-go-demo-reset.timer
systemctl list-timers alfakit-go-demo-reset.timer
```

The reset must run in the same directory as the server (`WorkingDirectory`). It holds the
maintenance flag in `storage/framework/demo-resetting`, and the server checks that file.

You can use cron and the scheduler instead of the timer. `commands/schedule.go` schedules
`demo:reset` hourly in demo mode (`./app schedule:list` shows it):

```cron
* * * * * cd /var/www/alfakit-go-demo && ./app schedule:run >> /dev/null 2>&1
```

Use the timer or the cron line, not both. The scheduled task has no `WithoutOverlapping`,
because its lock would live in the cache table that the reset drops. A reset takes about a
second.

## Nginx (behind Cloudflare)

Cloudflare terminates TLS for `demo-go.alfakit.dev` (a one-level subdomain, covered by the
free certificate). Nginx restores the visitor's address from `CF-Connecting-IP` and proxies to
the upstream **127.0.0.1:8211**. The app trusts `X-Forwarded-*` from 127.0.0.1 only, so the
rate limits count real visitors and the session cookies are `Secure`.

```nginx
# /etc/nginx/sites-available/demo-go.alfakit.dev
upstream alfakit_go_demo {
    server 127.0.0.1:8211;
    keepalive 16;
}

server {
    listen 80;
    listen [::]:80;
    # With Cloudflare "Full (strict)", add listen 443 ssl and a Cloudflare origin certificate.
    server_name demo-go.alfakit.dev;

    # Cloudflare's ranges: https://www.cloudflare.com/ips/ (keep this list current).
    set_real_ip_from 173.245.48.0/20;
    set_real_ip_from 103.21.244.0/22;
    set_real_ip_from 103.22.200.0/22;
    set_real_ip_from 103.31.4.0/22;
    set_real_ip_from 141.101.64.0/18;
    set_real_ip_from 108.162.192.0/18;
    set_real_ip_from 190.93.240.0/20;
    set_real_ip_from 188.114.96.0/20;
    set_real_ip_from 197.234.240.0/22;
    set_real_ip_from 198.41.128.0/17;
    set_real_ip_from 162.158.0.0/15;
    set_real_ip_from 104.16.0.0/13;
    set_real_ip_from 104.24.0.0/14;
    set_real_ip_from 172.64.0.0/13;
    set_real_ip_from 131.0.72.0/22;
    set_real_ip_from 2400:cb00::/32;
    set_real_ip_from 2606:4700::/32;
    set_real_ip_from 2803:f800::/32;
    set_real_ip_from 2405:b500::/32;
    set_real_ip_from 2405:8100::/32;
    set_real_ip_from 2a06:98c0::/29;
    set_real_ip_from 2c0f:f248::/32;
    real_ip_header CF-Connecting-IP;

    client_max_body_size 6m;   # the app refuses uploads over 5 MB itself

    # Built assets have content hashes: cache them hard.
    location /build/ {
        alias /var/www/alfakit-go-demo/public/build/;
        expires 1y;
        add_header Cache-Control "public, immutable";
        access_log off;
    }

    location / {
        proxy_pass http://alfakit_go_demo;
        proxy_http_version 1.1;
        proxy_set_header Connection "";
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $remote_addr;    # the visitor, after real_ip
        proxy_set_header X-Forwarded-Proto https;          # the public URL is always https
        proxy_set_header X-Forwarded-Host $host;
        proxy_read_timeout 60s;
    }
}
```

In production the app answers only for the host in `APP_URL`, so Nginx must pass `Host`.
Leave Cloudflare's HTML caching off for this host (the default), because every panel page is
per-session. You may cache `/build/*`.

## Updating

```bash
# build machine, repository root
git pull
cd playground && npm ci && npm run build && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o app .
rsync -a app public server:/var/www/alfakit-go-demo/
# server
sudo systemctl restart alfakit-go-demo.service
sudo -u alfakit /var/www/alfakit-go-demo/app demo:reset    # new migrations or seed data
```

## Checking it locally

The demo was tested on macOS with the native binary. These checks were run:

- `./app demo:reset`, both before and while the server was up.
- The server, from a directory holding only `app`, `public/` and the `.env` above (comment
  lines included).
- `curl` as Nginx would call it: sign in, the main pages, and a 429 after about 120 writes from
  one IP address.
- The Go tests, `tests/browser/demo/walkthrough.mjs`, and `scripts/browser.sh` with demo mode
  off.

These were not run:

- The Linux binary (it was cross-compiled only).
- The systemd units and the timer.
- The Nginx config.
- The cron and `schedule:run` path (only `./app schedule:list` was run).
- `npm ci` (`npm run build` ran on an existing `node_modules`).

To repeat the checks, copy `app` and `public/` into an empty directory and add the `.env`:

```bash
./app demo:reset && ./app &                                    # 127.0.0.1:8211
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8211/up     # 200, whatever the host
# the panel answers only for the APP_URL host, so send it as Nginx would:
curl -sI -H 'Host: demo-go.alfakit.dev' -H 'X-Forwarded-Proto: https' http://127.0.0.1:8211/admin/login
```

For the browser walkthrough, serve a copy with `APP_URL=http://127.0.0.1:8213` and
`SERVER_PORT=8213`. It needs Playwright from the AlfaKit monorepo (`PLAYWRIGHT_FROM`):

```bash
node tests/browser/demo/walkthrough.mjs http://127.0.0.1:8213
```
