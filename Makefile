# Go loads .env. Environment and Make command-line overrides are forwarded automatically.
TEST_ARGS ?= ./...
SONAR_SCANNER ?= $(HOME)/sonar-scanner/bin/sonar-scanner

.PHONY: run migrate seed seed-demo seed-reset test test-bdd test-bdd-browser test-frontend check format-check pre-push prepush build assets css css-watch prometheus-run
run: assets
	go run ./cmd/web
migrate:
	go run ./cmd/web -migrate
seed:
	go run ./cmd/seed -mode=bootstrap
seed-demo:
	go run ./cmd/seed -mode=demo
seed-reset:
	go run ./cmd/seed -reset
test:
	go test $(TEST_ARGS)
test-bdd:
	go test -v ./test/bdd
test-bdd-browser:
	BDD_BROWSER=1 go test -count=1 -v ./test/bdd
test-frontend:
	npm run test:frontend
check: test-frontend
	go vet ./...
	go test -race ./...
format-check:
	@files="$$(rg --files -g '*.go')"; \
	if [ -z "$$files" ]; then echo 'No Go files to format'; exit 0; fi; \
	unformatted="$$(gofmt -l $$files)" || exit $$?; \
	if [ -n "$$unformatted" ]; then echo 'Run gofmt on these files:'; echo "$$unformatted"; exit 1; fi; \
	echo 'Go formatting OK'
	git --no-pager diff --check
	git --no-pager diff --cached --check
pre-push:
	$(MAKE) format-check
	$(MAKE) sonar
prepush: pre-push
css:
	npm run build:css
assets:
	npm run build
css-watch:
	npm run watch:css
build: assets
	go build -trimpath -o bin/web ./cmd/web

.PHONY: sonar-report sonar-scan sonar
sonar-report: assets test-frontend
	go run ./cmd/sonar report
sonar-scan:
	go run ./cmd/sonar scan "$(SONAR_SCANNER)"
sonar: sonar-report
	$(MAKE) sonar-scan

prometheus-run:
	@set -a && \
	. ./.env.prometheus && \
	set +a && \
	prometheus \
		--config.file=prometheus.yml

# Opt-in local load measurement: no race instrumentation; isolated DB schema/Redis process.
AUTHZ_BENCH_REPORT ?= /tmp/catalog-authorization-benchmark.json
AUTHZ_BENCH_SAMPLES ?= 300
.PHONY: benchmark-authz
benchmark-authz:
	AUTHZ_BENCH_REPORT="$(AUTHZ_BENCH_REPORT)" AUTHZ_BENCH_SAMPLES="$(AUTHZ_BENCH_SAMPLES)" go test ./test/authorization -run '^TestAuthorizationPerformanceReport$$' -count=1 -v

DB_CACHE_BENCH_REPORT ?= /tmp/catalog-db-cache-benchmark.json
.PHONY: benchmark-db-cache
benchmark-db-cache:
	DB_CACHE_BENCH_REPORT="$(DB_CACHE_BENCH_REPORT)" go test ./test/cache -run '^TestReadCachePerformanceReport$$' -count=1 -v
