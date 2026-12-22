# Security baseline

`scripts/security/check.sh` is the security gate called by `make security`
(and therefore by `make check`). It is POSIX `sh`, needs only Go and Git for
the built-in layer, and runs offline by default.

## Layers

| Layer | Tool | Scope | Default |
| --- | --- | --- | --- |
| Built-in secrets | `scripts/security/scan/main.go` | High-signal tokens/keys in tracked + untracked non-ignored files, plus added lines in `git log --all -p`; generic assignments are skipped in `_test.go` | always |
| Built-in patterns | same Go scanner, `go/ast` | Non-test Go files: dynamic `exec.Command*`, dynamic shell args, non-literal GORM query clauses, `InsecureSkipVerify`, weak crypto/math-rand/unsafe imports, world-writable modes | always |
| Secrets (full) | Gitleaks v8.30.1 | `gitleaks dir` (worktree) and `gitleaks git` (history), `--redact` | only if `gitleaks` is already on `PATH` |
| Patterns (full) | Semgrep CE 1.190.0 | `scripts/security/semgrep.yml` local rules, `--metrics=off` (8 rules incl. taint request param to filesystem) | only if `semgrep` is already on `PATH` |
| Dependencies | govulncheck v1.1.4 | Reachable vulnerabilities in called symbols | opt-in (`SECURITY_VULN=1`), needs network |

The built-in scanner is the guaranteed baseline. It is intentionally
high-signal; Gitleaks and Semgrep are extra layers when already installed, and
the script prints an explicit `GAP` line when either is missing. It never
downloads anything in default mode. The scanner prints locations and rule
names only, never secret values. It has `//go:build ignore` so it does not
affect `go test ./...`, coverage, or `go vet ./...`; the gate runs it as
`go run scripts/security/scan/main.go`.

## Commands

```sh
sh scripts/security/check.sh                       # default: offline built-in + installed optional tools
SECURITY_VULN=1 sh scripts/security/check.sh       # network: govulncheck + Gitleaks/Semgrep via go run/uvx
SECURITY_OFFLINE=0 sh scripts/security/check.sh    # network tools allowed, but skip govulncheck
SECURITY_REQUIRE_TOOLS=1 sh scripts/security/check.sh  # fail if Gitleaks/Semgrep is missing
```

`make check` runs `fmt-check build vet coverage fuzz mutation security`; the
Makefile passes `SECURITY_OFFLINE=1` by default, so `make check` runs the
deterministic offline layer only. `make security SECURITY_VULN=1` enables the
network checks and currently exits non-zero because of the known dependency
findings below.

Notes:

- Local runs without the tools print `GAP` for each missing scanner; the
  built-in checks still gate the change. CI installs the pinned tools before
  `make check`, so `SECURITY_REQUIRE_TOOLS=1` can be used there without any
  download during the scan itself.
- Gitleaks uses default rules and no allowlist. If a finding is a false
  positive, add a narrow allowlist entry with a reason rather than excluding a
  whole directory.
- Semgrep scans files tracked by Git. The built-in scanner also scans untracked
  non-ignored files; stage new files or commit them before relying on Semgrep.
- Gitleaks history coverage is limited by clone depth. The script prints a note
  when the clone is shallow; full-history release checks need `fetch-depth: 0`
  (or `git fetch --unshallow`).
- Known safe examples do not trip the default gate: `_test.go` generic
  assignments such as `test-secret-key`, `Password: "previous-hash"` and
  `from-env-secret` are excluded by the scanner's test-file rule; short values
  such as `defaultAdminPassword = "password"` and `.env.example`'s
  `larago-local-secret` are below the 20-character generic threshold and on
  the placeholder list. High-signal token patterns still scan test files and
  docs.

## CI

The build job in `.github/workflows/ci.yml` uses `fetch-depth: 0`, installs
Gitleaks v8.30.1 (checksum verified) and Semgrep CE 1.190.0 in a venv, then runs
`make check` with `SECURITY_REQUIRE_TOOLS=1`. The Makefile keeps
`SECURITY_OFFLINE=1` (and `SECURITY_VULN=0`), so `check.sh` runs the installed
binaries without downloading anything during the scan and fails if either tool
is missing.

## Dependency status (23 Dec 2026)

`SECURITY_VULN=1` is **not** part of the default gate because it currently
fails on existing dependencies. Run:

```sh
go run golang.org/x/vuln/cmd/govulncheck@v1.1.4 -format text ./...
```

Result: **10 reachable vulnerabilities from 4 modules** (govulncheck also
reports 17 in imported packages and 24 in required modules not called by this
code). v1.1.4 was used because it builds with the project's Go 1.22.5; the
newer v1.11.0 requires Go 1.26 and reports the same reachable set.

| Module | Current | Fixed minimum | Remaining Go requirement |
| --- | --- | --- | --- |
| `golang.org/x/net` | v0.27.0 | v0.64.0 | Go 1.26 |
| `golang.org/x/text` | v0.16.0 | v0.41.0 | Go 1.25 (v0.44.0 pulled by x/net needs 1.26) |
| `github.com/jackc/pgx/v5` | v5.6.0 | v5.9.2 | Go 1.25 |
| `github.com/golang-jwt/jwt/v5` | v5.2.1 | v5.2.2 | Go 1.18 |

Advisories: `GO-2026-7052`, `GO-2026-6629`, `GO-2026-6617`, `GO-2026-6612`,
`GO-2026-6611`, `GO-2026-6603`, `GO-2026-5970`, `GO-2026-5004`,
`GO-2025-3595`, `GO-2025-3553`. Govulncheck traces are conservative; the
current code paths include HTTP/2/net-http, `x/text` via `sql.DB.PingContext`,
`pgx` SQL sanitization, and JWT parsing. A full upgrade needs the Go module
directive/toolchain (and Docker build image) moved to Go 1.26 plus dependency
updates; that is tracked separately, not changed by this baseline. After that
upgrade, enable `SECURITY_VULN=1` as a blocking dependency check.
