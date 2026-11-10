# Go loads .env. Environment and Make command-line overrides are forwarded automatically.
TEST_ARGS ?= ./...
SONAR_SCANNER ?= sonar-scanner

.PHONY: run migrate seed seed-demo seed-reset test test-frontend check build assets css css-watch prometheus-run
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
test-frontend:
	npm run test:frontend
check: test-frontend
	go vet ./...
	go test -race ./...
css:
	npm run build:css
assets:
	npm run build
css-watch:
	npm run watch:css
build: assets
	go build -trimpath -o bin/web ./cmd/web

.PHONY: sonar-report sonar-scan sonar
sonar-report: assets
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
