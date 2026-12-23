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
| Patterns (full) | Semgrep CE 1.190.0 | `scripts/security/semgrep.yml` local rules, `--metrics=off` (9 rules incl. taint request param to filesystem and `env` launching a shell) | only if `semgrep` is already on `PATH` |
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

`make check` runs `fmt-check build vet coverage fuzz security`; the Makefile
passes `SECURITY_OFFLINE=1` by default, so `make check` runs the deterministic
offline layer only. `make security SECURITY_VULN=1` enables the network
govulncheck run; the current dependency set reports 0 affected vulnerabilities.
Mutation testing is not part of `make check`; use the optional `make mutation`
target when Gremlins or go-mutesting is installed.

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
- The Semgrep rule `larago-exec-env-shell` matches `exec.Command("env", ...)` /
  `exec.CommandContext(ctx, "env", ...)` only when a literal shell name or path
  (`sh`, `bash`, `zsh`, `dash`, `ksh`, `ash`, `fish`, `cmd`, `cmd.exe`,
  `powershell`, `pwsh`, optionally under `/bin`, `/usr/bin`, or
  `/usr/local/bin`) appears among its arguments. Plain `env VAR=value program`
  calls are allowed. Limitation: a dynamic program name passed to `env` is not
  detected by this rule.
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

The project is on Go 1.26.12 with `golang.org/x/net` v0.65.0,
`golang.org/x/text` v0.45.0, `github.com/jackc/pgx/v5` v5.13.0,
`github.com/golang-jwt/jwt/v5` v5.4.0, `golang.org/x/crypto` v0.61.0, and
`filippo.io/edwards25519` v1.1.1. The previous module versions carried 10
reachable vulnerabilities (x/net, x/text, pgx/v5, jwt/v5). Go 1.26.0 also
carried 29 reachable standard-library vulnerabilities in govulncheck v1.1.4;
the 1.26.12 patch release clears them.

Run against the minimum toolchain:

```sh
GOTOOLCHAIN=go1.26.12 go run golang.org/x/vuln/cmd/govulncheck@v1.1.4 -format text ./...
```

Current result with Go 1.26.12: **0 affected vulnerabilities** (and 0 with the
newer local Go 1.27.5 toolchain). `SECURITY_VULN=1` stays opt-in
in the default gate because govulncheck needs network access; enable it with
`SECURITY_VULN=1 make security` when the network is available.
