# Production

A minimal guide for running one Larago instance behind a reverse proxy.
Design decisions and their reasons are in [decisions.md](decisions.md).

## Required env

`APP_ENV=production` enables validation; boot stops when any of these is wrong:

| Variable | Requirement |
| --- | --- |
| `APP_SECRET_KEY` | at least 32 characters, not `larago-local-secret` (JWT + session key) |
| `APP_PORT` | the `:1..65535` form, for example `:8080` |
| `DB_CONNECTION` | `sqlite`, `mysql`, or `postgres` |
| `DB_DATABASE` | for sqlite not `:memory:`; for MySQL/Postgres the database name |
| `DB_HOST`, `DB_PORT`, `DB_DATABASE`, `DB_USERNAME`, `DB_PASSWORD` | must not be empty for MySQL/Postgres |

Optional: `LOG_CHANNEL` (default `stdout` in production), `DB_SSLMODE` for Postgres
(default `disable`; set `require` or `verify-full` when the server mandates TLS),
`DB_MAX_OPEN_CONNS` (10), `DB_MAX_IDLE_CONNS` (5), `DB_CONN_MAX_LIFETIME` (`30m`),
`APP_TRUSTED_PROXIES` (reverse proxy IPs, separated by `|`), `APP_JWT_TTL_MINUTES` (60).

Boot also pings the database with a 5 second timeout; an unreachable database makes
the process fail with `database: ping <driver> failed: <err>` instead of accepting
requests.

## Deploy order

Always migrate first, then serve. The schema is never changed automatically at boot,
so a fresh instance answers `503` on `/health/ready` until migrations run.

Create the secret once and keep it: changing it invalidates every JWT and session.

```bash
export APP_ENV=production
export APP_SECRET_KEY="$(openssl rand -hex 32)"   # once per deployment, then reuse it
export APP_PORT=:8080
export DB_CONNECTION=sqlite
export DB_DATABASE=/var/lib/larago/database.sqlite
export APP_SEED_PASSWORD="$(openssl rand -hex 16)"   # required for db:seed, first run only

go build -o larago ./cmd/main.go
go build -o goat ./cmd/goat

./goat migrate --force
./goat db:seed --force        # optional, first run only
./larago
```

Keep those exported values for later commands and restarts; a second
`openssl rand` for the same deployment would invalidate all existing sessions and
tokens. `migrate`, `migrate:rollback` and `db:seed` refuse to run with
`APP_ENV=production` unless `--force` is passed. `db:seed` also requires
`APP_SEED_PASSWORD` in every environment except `local`, and that value becomes
the admin password; outside `local` there is no fallback password.

When `DB_DATABASE` is relative, such as `database.sqlite`, the file is created at
`database/database.sqlite` relative to the working directory; use an absolute path
for a systemd service.

## Docker

The image does not migrate on boot. Pass the version metadata as build args (the
defaults are `dev`, and a build left at that default prints a warning;
`.dockerignore` drops `.git`, so the build never runs `git describe`):

```bash
docker build \
  --build-arg VERSION="$(git describe --tags --always --dirty)" \
  --build-arg BUILD_TIME="$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
  -t larago .

export APP_SECRET_KEY="$(openssl rand -hex 32)"   # once, reused by every command

# migrate first (goat is bundled in the image), then serve
docker run --rm -v larago-data:/app/database \
  -e APP_SECRET_KEY="$APP_SECRET_KEY" \
  --entrypoint /app/goat larago migrate --force
docker run --rm -v larago-data:/app/database \
  -e APP_SECRET_KEY="$APP_SECRET_KEY" \
  -e APP_SEED_PASSWORD="$APP_SEED_PASSWORD" \
  --entrypoint /app/goat larago db:seed --force          # optional, first run only

docker run -d --name larago -p 8080:8080 -v larago-data:/app/database \
  -e APP_SECRET_KEY="$APP_SECRET_KEY" \
  larago
```

`VERSION` and `BUILD_TIME` are baked into the binary and returned by
`GET /version`; without them the image reports `dev`.

`/app/database` is created and owned by the non-root user in the image, so the volume
must be writable by that user (a named volume is safe as is; a bind mount on Linux
needs `chown` to the container user UID).

## HTTPS and reverse proxy

The image only listens on plain HTTP. Terminate TLS at the reverse proxy (nginx,
Caddy, Traefik) and forward to `:8080`. Set `APP_TRUSTED_PROXIES` to the proxy IP so
`X-Forwarded-For` is used for rate limiting, and forward `X-Request-ID` when present.

The session cookie is forced `Secure` in production, so serve over HTTPS; without
TLS the browser will not send the cookie and web login fails. `SameSite=Lax`,
`HttpOnly`, 24 hour lifetime.

Note: because the session is stored in the cookie and `Secure` is forced, `curl` to
`http://localhost` for web routes does not carry the cookie; test over HTTPS or set
`APP_ENV` to something other than production for local testing.

## Health checks

Two endpoints with different jobs:

| Endpoint | Checks | Healthy | Unhealthy |
| --- | --- | --- | --- |
| `GET /health` | the process only, no database | `200 {"status":"ok"}` | never because of the database |
| `GET /health/ready` | database ping + pending migrations | `200 {"status":"ok","checks":{"database":"ok","migrations":"ok"}}` | `503` with `checks.database` = `down`, or `checks.migrations` = `pending` (with a `pending` list of versions) or `unknown` |

The container `HEALTHCHECK` calls `/health/ready`, so Docker marks a fresh
container unhealthy until `goat migrate --force` has run. Point a load balancer's
readiness probe at `/health/ready` and its liveness/restart probe at `/health`.
Using `/health` for traffic would send requests to an instance whose tables do not
exist yet; the readiness answer is cached for 5 seconds and probes the database with
a 2 second timeout.

## Logging

Production writes one JSON line per request to stdout:

```json
{"latency_ms":3,"level":"info","method":"GET","path":"/health","request_id":"...","status":200,"time":"2026-12-06T10:30:00Z"}
```

A panic always writes one JSON line with `level=error` containing `request_id`,
`error`, and `stack` to stderr, including when `LOG_CHANNEL=none`. Collect stdout and
stderr through the container log driver or journald; the framework does not rotate
files.

`LOG_CHANNEL=file` (not the production default) writes to `logs/YYYY-MM/DD.txt`
with five columns:

```text
2026-12-06 15:13:25.123: GET /health 200 1.2ms 4abac2eda3fe27166896b5206da44bb9
```

The last column is `request_id`, so a file line can be matched with the request and
error logs.

## Request limits

A body over 1 MiB gets `413 {"message":"Request body too large"}`.
Server timeouts: read 15s, write 30s, read header 5s, idle 60s, maximum headers
1 MiB.

## SQLite

SQLite is forced to one connection with `journal_mode(WAL)` and `busy_timeout=5000`.
Keep the file on a persistent volume, never on the container filesystem that is lost
when the container is replaced. `WAL` creates `-wal` and `-shm` files next to the
database; back them up or snapshot them together with the main file.

### Upgrading from an older version

Older versions used the default `DB_DATABASE=goat`, so the database lived at
`database/goat`. An empty `DB_DATABASE` now means `database/database.sqlite`.
Before the first boot after upgrading, choose one: set `DB_DATABASE=goat` so the old
file keeps being used, or rename `database/goat` to `database/database.sqlite`
(move the `-wal` and `-shm` files too, if any). Without either, the application opens
a new, empty database without an error.

### Cars without an owner

Migration `0003_add_user_id_to_cars_table` adds `cars.user_id` with the value `0`
for rows that already exist, and every car query filters by owner. Old cars are
therefore invisible and answer `404` until they have an owner. After
`goat migrate`, assign them, for example to the seeded admin:

```sql
UPDATE cars SET user_id = (SELECT id FROM users WHERE email = 'admin@larago.test')
WHERE user_id = 0;
```

`SELECT COUNT(*) FROM cars WHERE user_id = 0;` must return 0 afterwards. The
migration does not backfill on its own, for any driver.
