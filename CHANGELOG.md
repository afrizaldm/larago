# Changelog

All notable changes to Larago are documented here.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/)
and the project intends to use [Semantic Versioning](https://semver.org/).

## [Unreleased]

First public version. Not tagged yet.

### Added

- Laravel-style router: `Route`, `Group`, per-group middleware, `Resource` and
  `APIResource` (index, store, show, update, destroy), singular route parameters.
- ORM through GORM with SQLite (default), MySQL and PostgreSQL; `Setup` does not
  run AutoMigrate at boot.
- Migrations written in Go (struct snapshots, driver-neutral) with versions,
  batches and `schema_migrations` history.
- Seeder with idempotent admin user and sample cars owned by that admin.
- Authentication: register/login/logout and `GET /api/auth/me` with JWT, plus
  web session login/check/logout; bcrypt cost 12; email normalized to lowercase.
- Middleware: auth (`jwt` or `session`), request ID, request logger, security
  headers, panic recovery, and request body limit.
- Login rate limit: 10 attempts per minute per IP, per instance.
- `goat` CLI: `serve`, `migrate`, `migrate:status`, `migrate:rollback`,
  `db:seed`, `route:list` (alias `routes:list`), `build`, `build:clean`, `test`.
- Pagination on `GET /api/cars`: `?page=` and `?per_page=` (default 15, capped
  at 100, page capped at 1,000,000), with `count` as the total row count.
  `GET /api/users` is not a list and takes no paging parameters.
- Car ownership: `cars.user_id` plus migration
  `0003_add_user_id_to_cars_table`; `GET /api/cars` lists only the caller's cars
  and show/update/delete of another user's car answers `404`.
- Operational endpoints: `GET /health` is liveness only, answers
  `200 {"status":"ok"}` and does not touch the database; `GET /health/ready`
  pings the database and checks for pending migrations, answering `503` with
  `checks` (and a `pending` version list when migrations are behind), cached for
  5 seconds with a 2 second timeout; `GET /version` returns version and build
  time.
- Production hardening:
  - HTTP timeouts 15 s read, 30 s write, 5 s read header, 60 s idle, 1 MiB
    header limit.
  - Request body limit 1 MiB with `413 {"message":"Request body too large"}`.
  - Panic recovery returns `500 {"message":"Server error"}` without internal
    details and logs one JSON line to stderr with `request_id` and stack.
  - Database pool settings via `DB_MAX_OPEN_CONNS`, `DB_MAX_IDLE_CONNS`,
    `DB_CONN_MAX_LIFETIME`; SQLite forced to one connection with WAL and
    `busy_timeout=5000`; startup ping with a 5 s timeout.
  - Production config validation: 32-character secret, database driver and
    credentials, port range, no in-memory SQLite.
- Logging channels: `LOG_CHANNEL=stdout|file|none`; JSON to stdout by default in
  production; daily file logging for local development; `APP_ACTIVE_LOGGING`
  kept as a deprecated alias.
- Deployment assets: multi-stage `Dockerfile` (non-root, `HEALTHCHECK` on
  `/health/ready` and reading `APP_PORT`), `.dockerignore`, and a GitHub Actions
  workflow with `gofmt`, `go build`, `go vet`, tests with a 75% total coverage
  floor, a `-race` job with `CGO_ENABLED=1`, and a `docker build` job.
- Local and CI gate: `make check` runs gofmt, build, vet, tests with a 75%
  total coverage floor, a 5 second fuzz smoke run for pagination parsing, and
  an offline security baseline with optional Gitleaks v8.30.1 and Semgrep
  CE 1.190.0 layers. CI installs the pinned tools and runs the same gate.
- Optional `make mutation` target for Gremlins or go-mutesting; it is not part
  of `make check` because the base environment and CI do not install a
  mutation tool.
- Documentation: `docs/decisions.md`, `docs/overview.md`,
  `docs/production.md`, and the README, all in English. `docs/` ships with the
  repo (it is no longer in `.gitignore`).

### Changed

- Minimum Go version raised from 1.22 to 1.26.12 (`go.mod` uses `go 1.26.12`
  and the Docker build image is `golang:1.26.12-alpine`). Go 1.26.0 had 29
  reachable standard-library findings in `govulncheck` v1.1.4; the 1.26.12
  patch release clears them.
- Dependencies upgraded to `golang.org/x/net` v0.65.0, `golang.org/x/text`
  v0.45.0, `github.com/jackc/pgx/v5` v5.13.0, `github.com/golang-jwt/jwt/v5`
  v5.4.0, `golang.org/x/crypto` v0.61.0, and `filippo.io/edwards25519` v1.1.1,
  closing the 10 reachable `govulncheck` findings.
- `.gitattributes` keeps Go, shell, YAML, and documentation files LF on Windows
  and CI so gofmt and shell checks produce the same result on both.
- `GET /api/users` and `GET /api/users/:user` return only the authenticated
  user; v1 has no admin role, so other accounts (and their emails) are not
  exposed.
- A known path requested with the wrong method answers `405
  {"message":"Method not allowed"}` instead of `404`.
- `goat migrate`, `goat migrate:rollback` and `goat db:seed` refuse to run when
  `APP_ENV=production` unless `--force` is passed. `db:seed` also requires
  `APP_SEED_PASSWORD` in every environment except `local`.
- Web logout is `POST /auth/logout` only; the previous GET route was removed.
- `APP_ENV` is normalized (trimmed, lowercase), so `Production` behaves like
  `production`.
- `DB_HOST`, `DB_PORT`, `DB_USERNAME`, `DB_DATABASE` no longer have local
  defaults; they are required for MySQL and PostgreSQL. SQLite without
  `DB_DATABASE` uses `database/database.sqlite`.
- Log file lines now carry a fifth column with `request_id`.
- Session cookie is named `larago-session`, `HttpOnly`, `SameSite=Lax`, 24 hours,
  and forced `Secure` in production.
- Application responses are JSON except the plain `pong` from `GET /ping` and
  `GET /auth/ping`; views/templates are intentionally out of v1.

### Fixed

- `GET /api/users/:user` parses the id as an unsigned integer and answers `404`
  for anything else; previously the raw path value reached GORM as SQL, which
  allowed `0 OR 1=1` injection.
- Registering an email that loses the unique-index race now answers `409`
  instead of `500`.
- Register answers `422` for a password over 72 bytes even when it is 72 runes
  or fewer, so multibyte input no longer reaches bcrypt and fails with `500`.
- `?page=` is capped at 1,000,000; a huge page no longer overflows the offset
  and returns the first rows (SQLite) or a database error (MySQL/PostgreSQL).
- Logout expires the session cookie (`Max-Age: 0`) instead of only emptying it,
  and keeps `HttpOnly`, `SameSite=Lax`, and `Secure` in production.
- A failed PostgreSQL/MySQL connection now reports
  `database: ping <driver> failed` from the explicit startup ping instead of the
  driver's connect error.
- Production validation now reaches empty database credentials instead of being
  bypassed by defaults.
- An explicitly empty `DB_CONNECTION` is rejected instead of silently falling
  back to SQLite; only an unset value defaults to SQLite.
- Login rate limiting now uses `X-Forwarded-For` only from trusted proxies.
- Health checks no longer wait for the server write timeout when the database
  stops answering. `/health` is now liveness only; dependency checks moved to
  `/health/ready`, which also reports pending migrations.
- The Docker image bakes `VERSION` and `BUILD_TIME` build args into the binary,
  so `GET /version` no longer reports `dev` for a release image.
- CI now fails on unformatted Go files and on total coverage below 75%, and runs
  the race detector and a `docker build`; previously it only built, vetted and
  tested.
- `POST /api/auth/login` no longer writes a session cookie; API routes use the
  JWT only, while web login still creates a session.
- `migrate:rollback` asks for a `y/N` confirmation outside production instead of
  deleting the last batch immediately; `--force` skips the prompt and a closed
  stdin refuses instead of waiting forever.
- A successful login clears that client's failed-attempt counter, so repeated
  valid logins are not blocked; the 11th wrong password still answers `429`.
- `goat db:seed` now refuses with a clear error when `APP_ENV` is not `local`
  and `APP_SEED_PASSWORD` is empty, instead of seeding
  `admin@larago.test` / `password` in staging and similar environments.
- `/health/ready` no longer caches a false `database: down` result when the
  client that triggered the probe disconnects; the probe ignores request
  cancellation and keeps its own 2 second timeout.
- A Docker build left at the default `VERSION=dev` prints a warning in the build
  stage, while CI keeps passing the real version.
- The JWT service singleton is created with `sync.Once`, removing an
  unsynchronized write on the first concurrent requests.
- GORM SQL logging goes to stderr without bound parameters, so stdout stays
  valid JSON and query parameters do not leak into logs.

### Security

- `govulncheck` v1.1.4 with the minimum Go 1.26.12 toolchain reports 0
  affected vulnerabilities: 10 reachable dependency findings in
  `golang.org/x/net`, `golang.org/x/text`, `github.com/jackc/pgx/v5`, and
  `github.com/golang-jwt/jwt/v5` were closed by upgrading modules, and 29
  reachable standard-library findings in Go 1.26.0 were closed by pinning the
  Go 1.26.12 patch release.
- The Semgrep `larago-exec-env-shell` rule flags `env` only when it launches a
  literal shell name or path; plain `env VAR=value program` calls are allowed.
  A dynamic program name passed to `env` is not matched and is documented as a
  limitation.
- `make check` includes an offline security baseline (secret scan and Go AST
  pattern checks) and uses Gitleaks v8.30.1 and Semgrep CE 1.190.0 when they
  are installed; CI installs both pinned tools.
- Register and login reject passwords longer than 72 characters through the
  validator and longer than 72 bytes through an explicit check, so over-limit
  input, including multibyte text, answers `422` instead of reaching bcrypt.
- Security headers on every response (`X-Content-Type-Options`, `X-Frame-Options`,
  `Referrer-Policy`) plus HSTS in production.
- Client-supplied request IDs are accepted only when they match
  `^[A-Za-z0-9._:-]{1,128}$`.
- Boot refuses production with a default or short secret, incomplete database
  credentials, an invalid port, or `:memory:` SQLite.

### Notes and limitations

- CORS, full CSRF tokens, JWT revocation, views, queue, mail, cache, events and
  complex ORM relations are out of scope for v1.
- Rate limiting and sessions are per instance; multi-instance deployments need a
  shared store.
- MySQL and PostgreSQL are wired but have only been exercised on their failure
  path in automated tests; a real runtime run is still pending.
- Upgrading from an older HEAD: the default SQLite file changed from
  `database/goat` to `database/database.sqlite`. Before the first boot, set
  `DB_DATABASE=goat` or rename the old file (see `docs/production.md`).
- Upgrading a database that already has `cars` rows: migration `0003` adds
  `cars.user_id` with value 0, and every car query filters by owner, so old cars
  become invisible. Backfill them after `goat migrate` (see
  `docs/production.md`):
  `UPDATE cars SET user_id = (SELECT id FROM users WHERE email = 'admin@larago.test') WHERE user_id = 0;`
- The Docker image has not been built in this environment yet.
- The module path is still `simple-api` and the folder is still `boostrap`; both
  need the owner's approval before renaming.
- No license file is included yet.
