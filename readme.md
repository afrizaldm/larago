# Larago

A Go web framework with a Laravel feel: one route file, resource routes, middleware, ORM, auth, migrations, and a CLI. Small: Gin + GORM + urfave/cli + bcrypt + JWT, without extra libraries.

Status: **minimal v1**. Views/templates are deliberately deferred; responses are JSON except the plain `pong` from `/ping` and `/auth/ping`.

## Getting started (one path)

Requires Go 1.26.12 or newer.

```bash
git clone https://github.com/afrizaldm/larago.git
cd larago
go build -o goat ./cmd/goat        # Windows: go build -o goat.exe ./cmd/goat
./goat migrate && ./goat db:seed && ./goat serve
```

The server runs at `http://localhost:8080`. No `.env` is needed: the default is SQLite at `database/database.sqlite`. `.env` is optional and follows `.env.example`.

Quick check:

```bash
curl http://localhost:8080/api/ping
# {"message":"pong"}
```

The seeder creates the user `admin@larago.test` with password `password` and two cars. That default exists only for `local`: in every other environment `goat db:seed` requires `APP_SEED_PASSWORD` and gives the admin that password. Production also needs `--force`.

## Environment

All optional; the values below are the defaults.

| Variable | Default | Purpose |
| --- | --- | --- |
| `APP_NAME` | `larago` | application name and the `goat build` binary name |
| `APP_ENV` | `local` | `production` disables Gin debug mode and enables production validation |
| `APP_PORT` | `:8080` | listen address; in production it must be in the `:1..65535` form |
| `APP_PUBLIC` | `public` | static asset folder, mounted at `/public` |
| `LOG_CHANNEL` | `stdout` in production, `file` elsewhere | `stdout`, `file`, or `none`. stdout = one JSON line per request; file = `logs/YYYY-MM/DD.txt`. Any other value = boot failure |
| `APP_ACTIVE_LOGGING` | `true` | **deprecated**: only read when `LOG_CHANNEL` is empty; `false` = `none` |
| `APP_TRUSTED_PROXIES` | empty | proxy list separated by the pipe character; empty = trust no proxy |
| `APP_SECRET_KEY` | `larago-local-secret` | JWT and session key. **Set your own in production**, minimum 32 characters; the default value and an empty string are rejected at boot when `APP_ENV=production` |
| `APP_JWT_TTL_MINUTES` | `60` | JWT lifetime in minutes, `1`-`10080`; a non-number or out-of-range value fails boot |
| `APP_SEED_PASSWORD` | empty | password for the seeded admin; required by `goat db:seed` in every environment except `local`, where empty means `password` |
| `DB_CONNECTION` | `sqlite` | `sqlite`, `mysql`, or `postgres` |
| `DB_DATABASE` | empty | SQLite file name or database name. SQLite: empty = `database/database.sqlite`; MySQL/Postgres: **required**, `:memory:` is rejected in production |
| `DB_HOST` | empty | MySQL/Postgres host; **required** |
| `DB_PORT` | empty | MySQL/Postgres port; **required** |
| `DB_USERNAME` | empty | MySQL/Postgres user; **required** |
| `DB_PASSWORD` | empty | database password; **required** for MySQL/Postgres |
| `DB_SSLMODE` | `disable` | Postgres `sslmode` (`disable`, `require`, `verify-full`) |
| `DB_MAX_OPEN_CONNS` | `10` | open connection limit (SQLite is always 1) |
| `DB_MAX_IDLE_CONNS` | `5` | idle connection limit (SQLite is always 1) |
| `DB_CONN_MAX_LIFETIME` | `30m` | Go duration; `0` = unlimited (SQLite is always 0) |

Empty, negative, or invalid pool values fall back to the default. Boot also pings the database with a 5 second timeout and fails when the database is unreachable.


## CLI

```bash
go build -o goat ./cmd/goat
```

| Command | Purpose |
| --- | --- |
| `goat migrate` | apply migrations that have not run |
| `goat migrate:status` | show migrations, batch, and status |
| `goat migrate:rollback` | revert all migrations in the last batch |
| `goat db:seed` | create the admin and two cars (safe to repeat); outside `local` needs `APP_SEED_PASSWORD`, and production also needs `--force` |
| `goat serve` | run the server |
| `goat route:list` | list routes (`routes:list` old alias) |
| `goat build` | build the binary into `build/` |
| `goat build:clean` | remove the `build` folder |
| `goat test` | `go test ./...` |

Without building the binary: `go run ./cmd/goat <command>`.

`goat migrate`, `goat migrate:rollback` and `goat db:seed` refuse to run when
`APP_ENV=production` unless `--force` is passed. `db:seed` additionally requires
`APP_SEED_PASSWORD` in every environment except `local`, and `--force` in
production.

## Production and Docker

The server never migrates at boot, so run `goat migrate --force` before serving a
production or container instance. Create the secret once and reuse the same value for
every command and restart, or you invalidate all sessions and tokens:

```bash
export APP_SECRET_KEY="$(openssl rand -hex 32)"
./goat migrate --force
./goat serve
```

For the image, pass version metadata as build args. `.dockerignore` drops `.git`, so
the image build never runs `git describe` itself:

```bash
docker build \
  --build-arg VERSION="$(git describe --tags --always --dirty)" \
  --build-arg BUILD_TIME="$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
  -t larago .
```

`GET /health` is liveness only and stays `200` even when the database is down;
`GET /health/ready` pings the database and checks pending migrations, answers `503`
until they are applied, and is what the Docker `HEALTHCHECK` and a load balancer's
readiness probe use. Full Docker and systemd steps are in
[docs/production.md](docs/production.md).

## Routes

`routes/api.go`:

```go
api := r.Group("/api")
api.GET("/ping", apiController.Ping)

protected := api.Group("", middlewares.Auth("jwt"))
protected.APIResource("/cars", &apiController.CarController{})
```

- `APIResource` / `API_RESOURCES` = `index, store, show, update, patch, destroy` (like Laravel's `apiResource`).
- `Resource` / `RESOURCES` add `create` and `edit`.
- Resource parameters are always singular: `/api/cars/:car`, `/api/users/:user`.
- `middlewares.Auth("jwt")` for the API, `middlewares.Auth("session")` for web.

An unknown route (for example `/api/nope`) gets a JSON `404 {"message":"Not found"}`.

Built-in routes:

```text
GET    /                  JSON status
GET    /ping              pong
GET    /health            liveness only, no database
GET    /health/ready      readiness: database + pending migrations
GET    /version           version and build time
POST   /auth/login        session login (form/query/JSON)
GET    /auth/check        check session
POST   /auth/logout       clear session
GET    /auth/ping         pong (session)
GET    /api/ping          pong
POST   /api/auth/register create user
POST   /api/auth/login    login, returns JWT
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

### Curl per endpoint

```bash
BASE=http://localhost:8080

curl $BASE/
curl $BASE/ping
curl $BASE/api/ping

# API auth
curl -X POST $BASE/api/auth/register -H "Content-Type: application/json" \
  -d '{"name":"Alice","email":"alice@example.com","password":"secret123"}'
TOKEN=$(curl -s -X POST $BASE/api/auth/login -H "Content-Type: application/json" \
  -d '{"email":"alice@example.com","password":"secret123"}' \
  | sed -n 's/.*"token":"\([^"]*\)".*/\1/p')
AUTH="Authorization: Bearer $TOKEN"

curl -H "$AUTH" $BASE/api/auth/me
curl -X POST -H "$AUTH" $BASE/api/auth/logout

# car CRUD
curl -H "$AUTH" $BASE/api/cars
curl -X POST -H "$AUTH" -H "Content-Type: application/json" \
  -d '{"name":"Toyota Avanza","plate":"B 1234 XY"}' $BASE/api/cars
curl -H "$AUTH" $BASE/api/cars/1
curl -X PUT -H "$AUTH" -H "Content-Type: application/json" \
  -d '{"name":"Toyota Innova","plate":"B 4321 XY"}' $BASE/api/cars/1
curl -X DELETE -H "$AUTH" $BASE/api/cars/1

# users (own account only; other ids answer 404)
curl -H "$AUTH" $BASE/api/users
curl -H "$AUTH" $BASE/api/users/1

# web session
curl -c cookie.txt -X POST $BASE/auth/login \
  -d "email=admin@larago.test&password=password"
curl -b cookie.txt $BASE/auth/check
curl -b cookie.txt -X POST $BASE/auth/logout
```

Error shapes:

| Status | Body |
| --- | --- |
| 401 | `{"message":"Unauthorized"}` |
| 404 | `{"message":"Not found"}`, `{"message":"Car not found"}` or `{"message":"User not found"}` |
| 413 | `{"message":"Request body too large"}` (body over 1 MiB) |
| 422 | `{"message":"The given data was invalid.","errors":{"name":["The name field is required."]}}` |
| 500 | `{"message":"Server error"}` (no internal details) |

## Models and database

```go
type Car struct {
    ID        uint      `gorm:"primaryKey" json:"id"`
    UserID    uint      `gorm:"index" json:"user_id"`
    Name      string    `json:"name"`
    Plate     string    `json:"plate"`
    CreatedAt time.Time `json:"created_at"`
    UpdatedAt time.Time `json:"updated_at"`
}
```

User passwords are stored as bcrypt hashes with cost 12 and never appear in JSON. Register accepts 8-72 characters and login accepts up to 72; bcrypt's own limit is 72 bytes, so a password over 72 bytes (including multibyte text) is rejected with `422` before it reaches bcrypt. Emails are stored lowercase and trimmed.

Note: an already issued JWT stays valid until `exp` runs out (60 minutes). `POST /api/auth/logout` only clears the session cookie; a token already held by another party is not revoked.

SQLite paths such as `database/database.sqlite` are relative to the repo root, so `goat` and the server must be run from the repo root (`cd larago`). For any other location, set `DB_DATABASE` to an absolute path.

When `APP_ENV=production`, boot refuses to run if `APP_SECRET_KEY` is shorter than 32 characters or still the default, `DB_CONNECTION` is unknown, MySQL/Postgres credentials are empty, `DB_DATABASE` is `:memory:`, or `APP_PORT` is not `:1..65535`. Deploy steps (Docker, HTTPS, health, SQLite volume) are in [docs/production.md](docs/production.md).

The server uses fixed timeouts: read 15s, write 30s, read header 5s, idle 60s, maximum headers 1 MiB. The request body is capped at 1 MiB; anything over gets `413`.

SQLite defaults to WAL and `busy_timeout=5000`, with the pool forced to one connection, so concurrent writers wait instead of failing at once with `database is locked`.

SQLite by default; MySQL/Postgres via `DB_CONNECTION`. There is no AutoMigrate at boot: the schema is only written by `goat migrate`.

## Migrations

Migrations are Go, not SQL, so they are not tied to a database dialect. One migration = one struct snapshot in `database/migrations/migrations.go`:

```go
Snapshot{
    ID:     "0002_create_cars_table",
    Models: []any{&models.Car{}},
}
```

- Name format `NNNN_name`; order follows the name.
- `Up` uses GORM `AutoMigrate` inside a transaction. MySQL and PostgreSQL commit DDL immediately, so a failed step can leave the schema partly changed while the migration stays unrecorded; only SQLite gets a real rollback. The migration record is written after `Up` succeeds.
- `Down` uses `DropTable` for table snapshots and `DropColumn` for column
  migrations such as `0003_add_user_id_to_cars_table`.
- History and batch are recorded in the `schema_migrations` table. Migrations run in one `goat migrate` share the same batch.
- `goat migrate:rollback` reverts **all** migrations in the highest batch (like Laravel's `migrate:rollback`), not one at a time. `goat migrate:status` always shows the status per migration.
- `0003_add_user_id_to_cars_table` adds `cars.user_id`; existing rows get `0` and no backfill runs, so older cars are invisible until you assign an owner (see [docs/production.md](docs/production.md)).

The migration code is driver-neutral, but MySQL/Postgres runtime is untested because there is no server on this machine.

## Structure

```text
app/            models, controllers, middleware
boostrap/       env, auth, logger modules (folder name not renamed)
cmd/            main.go and the goat CLI
config/         application and database config, Reset() for tests
database/       connection, Go migrations, migrator, seeder
routes/         web and API routes
server/         Gin wrapper
```

## Tests

```bash
make check
```

`make check` is the single local and CI gate: gofmt, build, vet, tests with a
75% total coverage floor, a 5 second fuzz smoke run for pagination parsing,
and the offline security baseline. Gitleaks and Semgrep run when installed and
are reported as gaps otherwise. Mutation testing is optional and separate:
install `gremlins` or `go-mutesting` and run `make mutation` (Gremlins v0.10.1
needs Go 1.27+, newer than the project minimum). For the dependency check:

```bash
go run golang.org/x/vuln/cmd/govulncheck@v1.1.4 ./...
```

Tests cover the new auth paths, JWT on cars, 404/422, the 413 body limit, recovery 500 + request id, logout POST only, car CRUD, sessions without views, singular resource parameters, production validation, log channels, SQLite pool + PRAGMA, migrate up/status/rollback, plus SQL-injection rejection on `/api/users/:user`, car ownership isolation, pagination caps, 405 for wrong methods, password length limits, seed guards and idempotent seeding.

## Not in v1

Views/templates, frontend assets, CSRF, OAuth2, queue, events, mail, cache, complex ORM relations. The module is still named `simple-api`; changing the module path needs repo owner approval.
