GO ?= go
COVERAGE_MIN ?= 75
COVERAGE_PROFILE ?= coverage.out
FUZZ_TIME ?= 5s
FUZZ_TARGET ?= FuzzParsePagination
FUZZ_PACKAGE ?= ./app/http/controllers

# The built-in security scan is offline and dependency-free. Set
# SECURITY_VULN=1 to opt into the network govulncheck run, which allows
# network tools unless SECURITY_OFFLINE=1 is set explicitly.
SECURITY_VULN ?= 0
SECURITY_REQUIRE_TOOLS ?= 0
ifeq ($(SECURITY_VULN),1)
SECURITY_OFFLINE ?= 0
else
SECURITY_OFFLINE ?= 1
endif

.PHONY: check fmt-check build vet test coverage fuzz mutation security race clean

check: fmt-check build vet coverage fuzz mutation security

fmt-check:
	@unformatted="$$(gofmt -l .)"; \
	if [ -n "$$unformatted" ]; then \
		echo "These files are not gofmt-formatted:"; \
		echo "$$unformatted"; \
		exit 1; \
	fi; \
	echo "gofmt: ok"

build:
	$(GO) build ./...

vet:
	$(GO) vet ./...

test:
	$(GO) test -count=1 ./...

coverage:
	$(GO) test -count=1 -coverpkg=./... -coverprofile=$(COVERAGE_PROFILE) ./...
	@$(GO) tool cover -func=$(COVERAGE_PROFILE) | tail -1 | awk -v min=$(COVERAGE_MIN) '{ \
		pct = $$3; sub("%", "", pct); \
		printf "total coverage %s%% (floor %s%%)\n", pct, min; \
		if (pct + 0 < min + 0) { \
			print "coverage is below the floor"; \
			exit 1; \
		} \
	}'

fuzz:
	@echo "fuzz: $(FUZZ_TARGET) in $(FUZZ_PACKAGE) for $(FUZZ_TIME)"
	$(GO) test -run=^$$ -fuzz='^$(FUZZ_TARGET)$$' -fuzztime=$(FUZZ_TIME) $(FUZZ_PACKAGE)

mutation:
	@if command -v gremlins >/dev/null 2>&1; then \
		echo "mutation: gremlins unleash --workers=1 ."; \
		gremlins unleash --workers=1 .; \
	elif command -v go-mutesting >/dev/null 2>&1; then \
		echo "mutation: go-mutesting ./..."; \
		go-mutesting ./...; \
	else \
		echo "mutation: skipped (no gremlins or go-mutesting installed)"; \
		echo "mutation: gap: mutation testing did not run"; \
	fi

security:
	@if [ ! -f scripts/security/check.sh ]; then \
		echo "security: missing scripts/security/check.sh"; \
		exit 1; \
	fi
	SECURITY_OFFLINE=$(SECURITY_OFFLINE) SECURITY_VULN=$(SECURITY_VULN) SECURITY_REQUIRE_TOOLS=$(SECURITY_REQUIRE_TOOLS) sh scripts/security/check.sh

race:
	CGO_ENABLED=1 $(GO) test -race -count=1 ./...

clean:
	rm -f $(COVERAGE_PROFILE)
