# Larago

A Go web framework with a Laravel feel: routes, middleware, ORM, auth, migrations, CLI. Small and light: Gin + GORM + urfave/cli + bcrypt + JWT, without extra libraries. Responses are JSON except the plain `pong` endpoints; views/templates are not available yet.

## Quick start

Requires Go 1.26.12 or newer.

```bash
git clone https://github.com/afrizaldm/larago.git
cd larago
go build -o goat ./cmd/goat        # Windows: go build -o goat.exe ./cmd/goat
./goat migrate && ./goat db:seed && ./goat serve
```

Without building the binary: `go run ./cmd/goat <command>`.

Run `make check` before committing; it is the same gate CI uses (gofmt, build,
vet, tests with a 75% coverage floor, a short fuzz smoke run, and the offline
security baseline).

The server runs at `http://localhost:8080`. No `.env` is needed: the default is SQLite at `database/database.sqlite`. `.env` is optional and follows `.env.example`. Run `goat` and the server from the repo root; the SQLite path is relative to the root.

The seeder creates the user `admin@larago.test` with password `password` and two cars. That default exists only for `local`: in every other environment `goat db:seed` requires `APP_SEED_PASSWORD` and gives the admin that password. Production also needs `--force`.

## Existing features

- **Router**: GET/POST/PUT/PATCH/DELETE, groups, per-group middleware, Laravel-style resource routes. `APIResource` = index, store, show, update, destroy (no create/edit). Resource parameters are singular: `/api/cars/:car`, `/api/users/:user`.
- **Middleware**: `Auth("jwt")` for the API, `Auth("session")` for web. Installed globally in `app.Boot` in the order `SecurityHeaders -> RequestID -> Logger -> Recovery -> ValidatePostSize -> sessions -> routes`, so logging and recovery apply to web, API, static, and 404. `Logger` writes to `LOG_CHANNEL` (`stdout` JSON, `file`, or `none`); `Recovery` answers `500 {"message":"Server error"}` and logs the panic with its request id to stderr; `ValidatePostSize` rejects bodies over 1 MiB with `413`. An unknown route gets a JSON `404 {"message":"Not found"}`.
- **ORM**: GORM, SQLite by default, MySQL/Postgres via `DB_CONNECTION`. One `ID` per model, user passwords hashed with bcrypt cost 12 and never exposed in JSON. No AutoMigrate at boot; the schema is only written by `goat migrate`. The pool is bounded by `DB_MAX_OPEN_CONNS`/`DB_MAX_IDLE_CONNS`/`DB_CONN_MAX_LIFETIME`; SQLite is forced to one connection with WAL and `busy_timeout=5000`; boot pings the database with a 5 second timeout.
- **Auth**: register/login/logout API (JWT) and login/check/logout web (session cookie). Emails are normalized to lowercase + trim. A wrong login returns `401`. JWT tokens last 60 minutes; logout only clears the session cookie, and the token stays valid until `exp`. Web logout is only `POST /auth/logout` (GET = 404).
- **Migrations**: Go migrations (struct snapshots, not SQL) to stay driver-neutral, with history + batch in the `schema_migrations` table. `goat migrate:rollback` reverts every migration in the last batch.
- **Seeder**: `goat db:seed`, safe to repeat (checks the admin and car count first). Outside `local` it requires `APP_SEED_PASSWORD`; in production it also refuses without `--force`.
- **CLI `goat`**: serve, migrate, migrate:status, migrate:rollback, db:seed, route:list (alias routes:list), build, build:clean, test. Cross-OS build, without `xcopy`/`air`/backslash paths.
- **Config**: optional `.env` with safe defaults. When `APP_ENV=production`, boot rejects a secret under 32 characters or the default one, an unknown `DB_CONNECTION`, empty MySQL/Postgres credentials, sqlite `:memory:`, or an `APP_PORT` outside `:1..65535`. Deploy: [docs/production.md](production.md); design decisions: [docs/decisions.md](decisions.md).

## Built-in routes

```text
GET    /                  JSON status
GET    /ping              pong
GET    /health            liveness only, no database
GET    /health/ready      database ping + pending migrations (503 when not ready)
GET    /version           version and build time
POST   /auth/login        session login (form/query/JSON)
GET    /auth/check        check session
POST   /auth/logout       clear session
GET    /auth/ping         pong (session)
GET    /api/ping          pong
POST   /api/auth/register create user
POST   /api/auth/login    login, returns JWT (no session cookie)
GET    /api/auth/me       user from token
POST   /api/auth/logout   clear session
GET    /api/cars          list own cars, paged (JWT)
POST   /api/cars          create car         (JWT)
GET    /api/cars/:car     car detail         (JWT)
PUT    /api/cars/:car     update car         (JWT)
PATCH  /api/cars/:car     partial update     (JWT)
DELETE /api/cars/:car     delete car         (JWT)
GET    /api/users         current user       (JWT)
GET    /api/users/:user   own detail only    (JWT, 404 for other ids)
```

The old aliases `POST /api/register` and `POST /api/login` still work.

A known path requested with the wrong method answers `405`. `GET /api/cars` is
paginated with `?page=` and `?per_page=` (default 15, capped at 100; page capped
at 1,000,000) and scoped to the owner; `GET /api/users` returns the current user
only and takes no paging parameters.

## Usage example

```bash
BASE=http://localhost:8080

curl $BASE/api/ping
# {"message":"pong"}

# register + login
curl -X POST $BASE/api/auth/register -H "Content-Type: application/json" \
  -d '{"name":"Alice","email":"alice@example.com","password":"secret123"}'
TOKEN=$(curl -s -X POST $BASE/api/auth/login -H "Content-Type: application/json" \
  -d '{"email":"alice@example.com","password":"secret123"}' \
  | sed -n 's/.*"token":"\([^"]*\)".*/\1/p')
AUTH="Authorization: Bearer $TOKEN"

# car CRUD
curl -H "$AUTH" $BASE/api/cars
curl -X POST -H "$AUTH" -H "Content-Type: application/json" \
  -d '{"name":"Toyota Avanza","plate":"B 1234 XY"}' $BASE/api/cars
curl -H "$AUTH" $BASE/api/cars/1
curl -X PUT -H "$AUTH" -H "Content-Type: application/json" \
  -d '{"name":"Toyota Innova","plate":"B 4321 XY"}' $BASE/api/cars/1
curl -X DELETE -H "$AUTH" $BASE/api/cars/1

# web session
curl -c cookie.txt -X POST $BASE/auth/login \
  -d "email=admin@larago.test&password=password"
curl -b cookie.txt $BASE/auth/check
```

Error shapes: `401 {"message":"Unauthorized"}`, `404 {"message":"Not found"}` (or `"Car not found"` / `"User not found"`), `413 {"message":"Request body too large"}`, `422 {"message":"The given data was invalid.","errors":{...}}`, `500 {"message":"Server error"}` without internal details.

## Code structure

```text
app/            models, controllers, middleware
boostrap/       env, auth, logger modules
cmd/            main.go and the goat CLI
config/         application and database config, Reset() for tests
database/       connection, Go migrations, migrator, seeder
routes/         web and API routes
server/         Gin wrapper
```

## Production

Minimal path: `docker build -t larago .`, then `docker run` with production env, `docker run --entrypoint /app/goat larago migrate --force` before serve, and an HTTPS reverse proxy in front. Required env, health check, SQLite volume, and example commands: [production.md](production.md). Middleware order and design decisions: [decisions.md](decisions.md).

## Known limitations

- MySQL/Postgres: driver-neutral code, not runtime-tested (only SQLite is proven).
- Upgrading a database with existing `cars`: `0003` adds `cars.user_id` with `0` and does not backfill, so those cars are invisible until an owner is assigned (see [production.md](production.md)).
- `goat route:list` opens a database connection like a normal boot: the command creates a SQLite file (and `-wal`/`-shm`) when absent, and fails when the database is unreachable.
- Views/templates, CSRF, OAuth2, queue, events, mail, cache, complex ORM relations: not available.
- Logout does not revoke an already issued JWT.
- The module is still named `simple-api`; renaming needs repo owner approval.
