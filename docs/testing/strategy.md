> Current contract: permission-only; các mô tả scope/06C bên dưới là evidence lịch sử đã thay đổi.
> Tests hiện tại xác minh action gates, không còn owner/assigned isolation.

# Test và benchmark strategy

Chạy checks từ project root; integration tests dùng PostgreSQL test và schema cô lập, không dùng DB nghiệp vụ để thử
mutation.

```sh
make check
make build
make benchmark-authz # opt-in, không chạy cùng race/load khác
go test ./test/web -run '^$' -bench BenchmarkLogin -benchmem
go test ./test/security -run '^$' -bench 'BenchmarkPassword' -benchmem
```

make check gồm frontend tests/typecheck, go vet và Go race suite. Regression tests bao phủ role union, scoped SQL,
IDOR/FK injection, stale authorization, cutover/bindings/wildcards, concurrency, migrations và UI form responses.

## QA trước mỗi commit

Chạy trước mỗi commit code. Tham chiếu của checkout này là [Makefile](../../Makefile),
[package.json](../../package.json), [test guide](../../test/README.md) và cấu hình
[SonarQube](../../sonar-project.properties). Các file `skills/ship/SKILL.md`,
`skills/lint-fix/SKILL.md`, `rules/core/git-workflow.md` trong mẫu Laravel chưa có
trong repo này; không coi chúng là hướng dẫn đang được áp dụng.

Thứ tự: format Go đã thay đổi → build/typecheck → frontend tests → Go vet/race tests
→ SonarQube khi có server. Checkout chưa cấu hình ESLint/Prettier; dùng đúng
`npm run typecheck`, không dùng các lệnh PHP/Pint hay `npm run lint:changed` từ mẫu.

```bash
# Format các file Go đã sửa, staged hoặc mới tạo; bỏ file đã xóa.
# NUL delimiters giữ nguyên đường dẫn có khoảng trắng.
{
  git diff --name-only --diff-filter=ACMR -z HEAD -- '*.go'
  git ls-files --others --exclude-standard -z -- '*.go'
} | xargs -0 -r gofmt -w

# Xem lại thay đổi do format, kể cả phần chưa stage.
git diff --check
git diff
git diff --cached

# Build assets, TypeScript typecheck và compile Go.
make build

# Typecheck/frontend tests, go vet, full Go race suite.
make check

# Khi server/scanner/token đã sẵn sàng, tạo reports mới và chờ Quality Gate.
make sonar
```

Chạy từng bước và dừng khi có lỗi. Review diff sau khi format/build trước khi stage;
không tự stage, commit hoặc push. `make check` có thể dùng test cache; khi cần kiểm tra
Go hoàn toàn mới, chạy `go test -race -count=1 ./...`.

Nếu chạy SonarQube trong cùng lượt QA, có thể thay `make check` bằng
`make test-frontend` rồi `make sonar`: `sonar-report` đã chạy `go vet` và Go race tests
với `-count=1`, coverage, nên không cần chạy lại cả Go suite. Lệnh này vẫn build lại
assets để report dùng đúng phiên bản frontend được embed.

Trước khi kiểm tra đầy đủ phải cung cấp `TEST_DATABASE_URL` trỏ DB test disposable
và có `redis-server`. Nếu chưa có SonarQube, ghi rõ **SonarQube chưa chạy**;
không gọi kết quả là Quality Gate pass. Khi đã cấu hình SonarQube mà scan/gate lỗi,
xử lý lỗi trước commit, không bỏ qua bằng `|| true`.

Workflow này là checklist thủ công, chưa cài Git hook hoặc required check trên GitHub.
Scanner cũng hỗ trợ các OS khác; Linux là môi trường ưu tiên theo workflow của Tuấn.

## SonarQube cho Go

Luồng kiểm tra: build assets → `go vet` → Go race tests + coverage → SonarScanner → Quality Gate.
SonarQube phân tích issues/security/duplication và nhận coverage từ Go; scanner không tự chạy tests.
Phạm vi hiện tại là Go trong `cmd/`, `internal/` và tests trong `test/`; TypeScript vẫn có
`make test-frontend`. Không scan JS/CSS đã bundle, dependency hoặc log/artifact.

### Chuẩn bị server một lần

1. Dùng SonarQube server của team hoặc cài instance riêng, tách khỏi process Go/Air.
   Go module hiện dùng Go 1.26: chọn server/analyzer có hỗ trợ phiên bản này.
2. Nếu cài trực tiếp trên host, theo [hướng dẫn ZIP chính thức](https://docs.sonarsource.com/sonarqube-community-build/server-installation/from-zip-file/overview),
   kiểm tra Java/OS theo đúng release và dùng PostgreSQL database/user riêng cho SonarQube.
   ZIP đang được SonarSource thông báo sẽ bỏ trong tương lai; nếu không muốn vận hành server
   trên máy dev, dùng instance tập trung của team. Database SonarQube khác cả DB ứng dụng và DB test.
3. Mở UI server (mặc định `http://127.0.0.1:9000`), đổi mật khẩu admin nếu mới cài,
   tạo project key `catalog-desk`, main branch trùng branch chính của repo.
4. Tạo **project analysis token**, gán Quality Gate **Sonar way** cho project.
   Bắt đầu kiểm soát **new code** để tránh phải sửa mọi issue cũ trong lần áp dụng đầu tiên;
   cấu hình mốc new code ở UI, review Security Hotspots trước khi chấp nhận.
5. Cài SonarScanner CLI tương thích server. `sonar-scanner --version` xác nhận CLI,
   không xác nhận server đang chạy. Repo không lưu URL/token và không tự tạo tài khoản/server.

### Chạy local

Trong `.env` (không commit), điền:

```dotenv
TEST_DATABASE_URL=postgres://test_user:YOUR_PASSWORD@127.0.0.1:5432/catalog_test?sslmode=disable
SONAR_HOST_URL=http://127.0.0.1:9000
SONAR_TOKEN=YOUR_PROJECT_ANALYSIS_TOKEN
```

```sh
make sonar
```

Go và `redis-server` phải có trên host. `cmd/sonar` dùng chung `config.LoadEnv` để đọc
`.env` trước khi chạy report/scanner; không source `.env` như shell script. Environment
đã export hoặc truyền từ CI có ưu tiên hơn `.env`, kể cả giá trị rỗng. Token được truyền
qua environment của scanner, không đưa vào tham số dòng lệnh. Không dùng DB nghiệp vụ
làm `TEST_DATABASE_URL`.

| Lệnh | Kết quả |
|---|---|
| `make sonar-report` | Build assets, vet, race tests và tạo `tmp/sonar/coverage.out`, `tmp/sonar/tests.json` |
| `make sonar-scan` | Upload source/report có sẵn, chờ Quality Gate; không chạy lại tests |
| `make sonar` | Tạo report mới rồi scan tuần tự; gate fail làm lệnh fail |

Report và `.scannerwork/` không commit. Tạo report thất bại sẽ bỏ report cũ để tránh upload
coverage từ lần chạy trước. Kiểm tra các test `skip` trong JSON: browser/benchmark opt-in
được phép skip mặc định; dependency hoặc integration test skip cần được xử lý trước khi
coi báo cáo là đầy đủ. Không chạy hai job tạo report trong cùng checkout.

### Đưa vào CI

Workflow [SonarQube](../../.github/workflows/sonarqube.yml) chạy frontend tests và
`make sonar-report` cho push lên `main` và pull request. Workflow checkout toàn bộ lịch sử
Git để SonarQube đọc blame, dùng PostgreSQL/Redis services riêng, và chỉ upload scan khi
secret có sẵn (pull request từ fork không nhận token). Runner phải truy cập được server;
URL `127.0.0.1`/`localhost` của máy dev không dùng được trên runner hosted.

Thiết lập repository secrets `SONAR_HOST_URL` và `SONAR_TOKEN` trỏ tới SonarQube mà runner
truy cập được. Nếu thiếu secrets, job vẫn chạy frontend và Go report nhưng bước Quality Gate
sẽ bỏ qua; do đó cần cấu hình secrets trước khi coi check này là gate merge. Sau khi chốt tên
check `SonarQube Quality Gate` qua một lần chạy thực tế, yêu cầu check này trong branch
protection/ruleset. Cấu hình hosting không nằm trong repo.

Khi chuyển sang CI provider khác, cần giữ các điều kiện sau:

1. Checkout đầy đủ lịch sử Git (`fetch-depth: 0`) để blame/new-code chính xác.
2. Cài Go theo `go.mod`, Node theo `package.json`, PostgreSQL test riêng và `redis-server`.
3. Cài dependencies bằng `npm ci`; cung cấp `TEST_DATABASE_URL` qua environment CI.
4. Chạy `make test-frontend`, sau đó `make sonar-report`.
5. Cung cấp `SONAR_HOST_URL` và secret `SONAR_TOKEN`, chạy `make sonar-scan`.
6. Chặn merge bằng required check tương ứng nếu Quality Gate fail. Lưu reports làm CI artifacts.

Chỉ gửi token cho code/runner đáng tin cậy; job từ fork không nhận secret. Khả năng phân tích
branch/PR phụ thuộc edition/version server; xác minh trước khi thêm PR decoration.
SonarQube bổ sung static analysis và quality gate; vẫn giữ `make check`, browser tests và
các kiểm tra staging hiện có.

Tham khảo chính thức: [Go analysis](https://docs.sonarsource.com/sonarqube-server/analyzing-source-code/languages/go),
[Go coverage](https://docs.sonarsource.com/sonarqube-server/analyzing-source-code/test-coverage/go-test-coverage),
[test execution JSON](https://docs.sonarsource.com/sonarqube-server/analyzing-source-code/test-coverage/test-execution-parameters#go),
[SonarScanner CLI](https://docs.sonarsource.com/sonarqube-server/analyzing-source-code/scanners/sonarscanner).

- [Hướng dẫn và danh mục tests](../../test/README.md)
- [Password benchmark và cách đọc kết quả](../performance/overview.md#password)
- [Query budgets/server resource evidence](../architecture/README.md#server)
- [Performance overview](../performance/overview.md)
- [RBAC acceptance gates 06E–06G](../plans/dynamic_rbac/plan-06-dynamic-rbac.md)
- [Migration/release rehearsal](../plans/data_migration_cicd/plan-07-data-migration-cicd.md)

Query count không thay latency/load benchmark. Local cold/miss/warm, p95/CPU/RSS và post-commit denial probes đã đo
ở [06G](../performance/overview.md#authorization); staging/production rehearsal vẫn pending.

[Documentation home](../README.md)

06E automated coverage: read-all/update-own buttons, direct request denial, hidden order-item graph, landing thiếu
dashboard/profile, wildcard effective-action projection và query budget 10/100 rows. Browser/SPA/staging rehearsal vẫn
pending.

06F có integration suite test/authorization: Redis subprocess cô lập + PostgreSQL schema,
warm/cold/corrupt/timeout/expiry, multi-instance revoke/rollback/stale fill, canceled waiter/singleflight/capacity,
wildcard/provenance, HTTP và mutation recheck. Redis-server phải có trên CI để không skip suite.

## Plan 09 — checks/measurement 06/11/2026

[Evidences 09A–09F](../plans/performance/plan-09-performance-optimization.md#10-kiểm-chứng-và-evidence)
lưu tại `docs/performance/plan-09/`. Cache harness Start worker thật với PostgreSQL
outbox; standalone test dùng controlled drain. Chờ readiness bằng hit công khai,
không ép private flag. Integration không skip dependency trong lượt validation local.

```sh
go test -race -count=3 -timeout=90s -v ./test/cache
go test -race -count=1 ./...
make check
make build
PLAN09_BROWSER=1 go test -count=1 -run '^TestPlan09Browser$' -v ./test/web
```

Browser opt-in cần node/google-chrome; profile/schema/server riêng, không dùng browser
profile hay DB ứng dụng. Fresh assets: `make assets` trước compile test server.
Kiểm tra inventory >200 balances, SPA/history và page size sau filter refresh;
order/inventory/catalog remote selections ngoài initial page, keyboard và tags.
Viewport mobile emulation không thay physical-device/staging testing.

Measurement opt-in, chạy từng lệnh riêng, không cùng race/load khác:

```sh
PLAN09_QUERY_REPORT=/tmp/09d.json go test -count=1 -run '^TestPlan09QueryReport$' -v ./test/repository
PLAN09_HTTP_REPORT=/tmp/09e.json go test -count=1 -run '^TestPlan09HTTPReport$' -v ./test/web
PLAN09_OUTBOX_REPORT=/tmp/09f.json go test -count=1 -run '^TestPlan09OutboxReport$' -v ./test/cache
```

Tests sở hữu disposable schemas và Redis subprocess. Query report dùng EXPLAIN
ANALYZE BUFFERS; HTTP handler report dùng httptest/pgx/MemStats, không phải TCP load.
Outbox report tách thời gian drain trực tiếp khỏi delay worker và ghi table bloat.
Opt-in report/browser tests skip mặc định có chủ ý; dependency integration skips
vẫn phải phân biệt trong fresh Go suite. Không lấy benchmark full-options legacy
Plan 08 làm kết quả cho workload lookup server hiện tại.

## Trạng thái validation của overview — 30/10/2026

`make check build` pass trên source snapshot `cee36e3` + working tree: 9 Node frontend tests/typecheck, go vet,
Go race suite và assets/Go binary build. Nhiều Go packages trả kết quả `(cached)`; đây không phải chạy lại mọi
integration
scenario với DB/Redis hiện tại. Không chạy lại benchmark hoặc browser/SPA/load/restore rehearsal trong lượt overview.

### Tránh hiểu nhầm pass và skip

`testutil.Database` load dotenv nhưng **skip** nếu thiếu `TEST_DATABASE_URL`; cache integration suite **skip** nếu thiếu
`redis-server`. Vì vậy `go test ./...` xanh chưa chứng minh tất cả integration tests đã chạy.
Khi cần evidence mới, dùng `go test -race -count=1 ./...`, cung cấp test DB disposable và kiểm tra verbose logs/skip;
CI 07A cần dependency preflight bắt buộc. Không cho tests trỏ vào DB nghiệp vụ.

Model/index tests: `go test ./test/model -race`. Microbenchmark lookup và HTTP benchmark không bật race, không chạy
đồng thời tải khác; xem [performance](../performance/overview.md). Model hit O (1) không biến scoped SQL hoặc toàn HTTP
request thành O (1).

IP rate limiter: `go test -race -count=1 ./test/middleware` gồm Redis subprocess test shared quota/outage/recovery.
Test Redis vẫn skip khi thiếu `redis-server`; CI cần preflight dependency để không coi skip là coverage.
