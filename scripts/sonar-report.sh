#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

# cmd/sonar loads dotenv first; require a disposable DB here so a
# green analysis cannot silently omit all PostgreSQL integration tests.
: "${TEST_DATABASE_URL:?Set TEST_DATABASE_URL for a dedicated test database in .env or the environment}"
command -v redis-server >/dev/null || { echo 'redis-server is required for integration coverage' >&2; exit 1; }

mkdir -p tmp/sonar
# Never let a failed run leave an earlier successful report ready for upload.
rm -f tmp/sonar/coverage.out tmp/sonar/tests.json
trap 'rm -f tmp/sonar/coverage.pending tmp/sonar/tests.pending' EXIT
go vet ./...
if go test -race -count=1 -covermode=atomic \
    -coverpkg=./cmd/...,./internal/... \
    -coverprofile=tmp/sonar/coverage.pending -json ./... > tmp/sonar/tests.pending; then
    mv tmp/sonar/coverage.pending tmp/sonar/coverage.out
    mv tmp/sonar/tests.pending tmp/sonar/tests.json
    go tool cover -func=tmp/sonar/coverage.out
    echo 'Reports ready in tmp/sonar/. Review tests.json for unexpected skips.'
else
    cat tmp/sonar/tests.pending >&2
    exit 1
fi
