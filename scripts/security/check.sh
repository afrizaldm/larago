#!/bin/sh
# Security baseline gate for local runs and CI.
#
# Default mode is offline and deterministic:
#   1. Built-in Go scanner: high-signal secrets in files/history and Go AST
#      checks for command, SQL, TLS, crypto, RNG and file-mode risks.
#   2. Gitleaks v8.30.1 if already installed on PATH (worktree + git history).
#   3. Semgrep CE 1.190.0 if already installed on PATH, using the local rules
#      in scripts/security/semgrep.yml with metrics disabled.
# Missing optional tools are reported as gaps; the built-in scanner still runs.
#
# Environment:
#   SECURITY_OFFLINE=1       default; never download or call network tools
#   SECURITY_OFFLINE=0       allow Gitleaks via go run / Semgrep via uvx
#   SECURITY_VULN=1          run govulncheck v1.1.4 too (needs network)
#   SECURITY_REQUIRE_TOOLS=1 fail when Gitleaks or Semgrep is unavailable
set -u

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
cd "$root" || exit 2

offline=${SECURITY_OFFLINE:-1}
fail=0

if command -v go >/dev/null 2>&1; then
	go_bin=$(command -v go)
else
	echo "security: FAIL go is required for the built-in scanner" >&2
	exit 2
fi

if command -v git >/dev/null 2>&1; then
	shallow=$(git rev-parse --is-shallow-repository 2>/dev/null || echo false)
	if [ "$shallow" = "true" ]; then
		echo "security: note: shallow clone; history scan covers fetched commits only"
	fi
fi

echo "security: built-in secret and pattern scan (offline)"
if "$go_bin" run scripts/security/scan/main.go -root . -mode all; then
	echo "security: ok built-in scan"
else
	echo "security: FAIL built-in scan" >&2
	fail=1
fi

gitleaks_bin=""
if command -v gitleaks >/dev/null 2>&1; then
	gitleaks_bin=$(command -v gitleaks)
fi

run_gitleaks() {
	if [ -n "$gitleaks_bin" ]; then
		"$gitleaks_bin" "$@"
	else
		"$go_bin" run github.com/zricethezav/gitleaks/v8@v8.30.1 "$@"
	fi
}

if [ -n "$gitleaks_bin" ]; then
	echo "security: Gitleaks scan (worktree + git history)"
	if run_gitleaks dir --no-banner --redact --exit-code 10 . &&
		run_gitleaks git --no-banner --redact --exit-code 10 .; then
		echo "security: ok Gitleaks"
	else
		echo "security: FAIL Gitleaks (secret found or tool error)" >&2
		fail=1
	fi
elif [ "$offline" != "1" ]; then
	echo "security: Gitleaks not on PATH; using go run (needs network on first run)"
	if run_gitleaks dir --no-banner --redact --exit-code 10 . &&
		run_gitleaks git --no-banner --redact --exit-code 10 .; then
		echo "security: ok Gitleaks"
	else
		echo "security: FAIL Gitleaks (secret found or tool error)" >&2
		fail=1
	fi
else
	echo "security: GAP gitleaks not installed; only the built-in secret scan ran"
fi

semgrep_bin=""
uvx_bin=""
if command -v semgrep >/dev/null 2>&1; then
	semgrep_bin=$(command -v semgrep)
elif [ "$offline" != "1" ] && command -v uvx >/dev/null 2>&1; then
	uvx_bin=$(command -v uvx)
fi

run_semgrep() {
	if [ -n "$semgrep_bin" ]; then
		"$semgrep_bin" "$@"
	else
		"$uvx_bin" --from semgrep==1.190.0 semgrep "$@"
	fi
}

if [ -n "$semgrep_bin" ] || [ -n "$uvx_bin" ]; then
	echo "security: Semgrep CE 1.190.0 local rules (metrics off)"
	if run_semgrep scan --config scripts/security/semgrep.yml --error --metrics=off --disable-version-check --quiet .; then
		echo "security: ok Semgrep"
	else
		echo "security: FAIL Semgrep" >&2
		fail=1
	fi
elif [ "$offline" != "1" ]; then
	echo "security: GAP semgrep not installed and uvx is unavailable; only the built-in pattern scan ran"
else
	echo "security: GAP semgrep not installed; only the built-in pattern scan ran"
fi

if [ "${SECURITY_REQUIRE_TOOLS:-0}" = "1" ]; then
	if [ -z "$gitleaks_bin" ] && [ "$offline" = "1" ]; then
		echo "security: FAIL SECURITY_REQUIRE_TOOLS=1 but gitleaks is not installed" >&2
		fail=1
	fi
	if [ -z "$semgrep_bin" ] && [ -z "$uvx_bin" ]; then
		echo "security: FAIL SECURITY_REQUIRE_TOOLS=1 but semgrep is not installed" >&2
		fail=1
	fi
fi

if [ "${SECURITY_VULN:-0}" = "1" ]; then
	if [ "$offline" = "1" ]; then
		echo "security: FAIL SECURITY_VULN=1 needs network; set SECURITY_OFFLINE=0" >&2
		fail=1
	elif "$go_bin" run golang.org/x/vuln/cmd/govulncheck@v1.1.4 -format text ./...; then
		echo "security: ok govulncheck"
	else
		echo "security: FAIL govulncheck (reachable vulnerability or tool/network error)" >&2
		fail=1
	fi
else
	echo "security: govulncheck skipped (opt-in: SECURITY_VULN=1 needs network)"
fi

if [ "$fail" -ne 0 ]; then
	echo "security: FAIL" >&2
	exit 1
fi

echo "security: ok"
exit 0
