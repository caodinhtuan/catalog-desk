# Tests

Toàn bộ Go test nằm trong thư mục `test/`, dùng package bên ngoài để kiểm tra API/hành vi thực tế.

| Thư mục         | Nội dung                                                                          |
|-----------------|-----------------------------------------------------------------------------------|
| `server/`       | Listener errors, in-flight drain, shutdown timeout/connection close               |
| `database/`     | Pool settings và giữ đúng lỗi Ping                                                |
| `logger/`       | Structured format; App/access level filtering và Error chỉ ghi ERROR trở lên      |
| `middleware/`   | Request ID/status/recovery, flush và không log secrets                            |
| `config/`       | Dotenv literal values, process overrides, missing/malformed files                 |
| `cache/`        | Business cache, invalidation/outbox, race/outage, permissions, HTTP và benchmark |
| `frontend/`     | Number formatting with integer precision; run `make test-frontend`                |
| `security/`     | Password hashing và policy codes                                                  |
| `architecture/` | Ranh giới Model/Repository/Feature module/Controller                              |
| `repository/`   | Typed entity mapping, nullable, paging, rollback product/tags                     |
| `service/`      | Session/credential, admin concurrency, đơn hàng, tồn kho, idempotency và rollback |
| `web/`          | HTTP, CRUD, RBAC, preferences, pagination, error pages                            |
| `i18n/`         | Translation, fallback, load/validate locale packs                                 |
| `migrations/`   | Baseline schema và nhận diện migration history                                    |
| `seed/`         | Seed lặp lại và tính nhất quán dữ liệu                                            |
| `testutil/`     | Tạo schema PostgreSQL cô lập và fixture dùng chung                                |

Chạy từ project root:

```sh
make check
make test TEST_ARGS=./test/web/...
make test TEST_ARGS='./test/repository/... -run TestProductTypedMappingAndTagsRollback'
make test-bdd
make test-bdd-browser
```

`test/bdd/features/` chứa các kịch bản Gherkin chạy bằng Godog trong `go test`. `login.feature` kiểm tra validation
đăng nhập không cần PostgreSQL; `accounts.feature` kiểm tra đăng ký viewer, thông báo thành công và đăng nhập vào
dashboard.
`pages.feature` kiểm tra overview có liên kết đơn mới; list/create/edit/detail/delete cho categories, brands, tags,
products, customers, addresses và warehouses; product lưu liên kết category/brand/tag; order lọc, tạo với địa chỉ đã có
hoặc địa chỉ mới, sửa số lượng item, xem invoice, confirm/cancel và hoàn kho. Có thêm kịch bản inventory hiện hữu.
Không bao gồm trang settings/admin. Các scenario cần DB dùng `TEST_DATABASE_URL`; testutil tạo schema riêng và tự skip
nếu
thiếu biến. Chạy `make test-bdd`.
`make test-bdd-browser` tự đặt `BDD_BROWSER=1`, chạy toàn bộ BDD và mở Chrome hiển thị để kiểm tra validation đăng nhập,
sau đó lần lượt qua overview, products, categories, brands, tags, customers, addresses, warehouses và orders (cả list,
form tạo và product detail). Cần `TEST_DATABASE_URL`, `google-chrome`, Node và desktop. Chrome được gọi trực tiếp cho
test;
`--no-first-run`, `--no-default-browser-check` và `--disable-search-engine-choice-screen` bỏ qua các màn hình chào
mừng/chọn mặc định, không đổi default browser của máy. BDD browser dùng schema PostgreSQL cô lập cùng manager session;
settings/admin không được mở.

Go tự đọc `.env` qua `config.LoadEnv` trong testutil; Make không parse file nữa. Test chạy từ thư mục package vẫn tìm
được `.env` ở project root. `TEST_DATABASE_URL` phải trỏ vào PostgreSQL test dùng riêng. Mỗi integration test tạo schema
độc lập rồi xóa khi kết thúc. Biến môi trường đã đặt sẵn được ưu tiên (kể cả giá trị rỗng); nếu không có
TEST_DATABASE_URL, integration test sẽ skip. `go test ./...`, `make test` và `make check` dùng cùng cơ chế load.

Logging ghi vào `LOG_PATH/YYYY/MM/DD/{app,error,access}.log`: App dùng `LOG_LEVEL`, Error chỉ ghi ERROR trở lên,
Access dùng `LOG_ACCESS_LEVEL` nếu đặt và nếu không thì dùng `LOG_LEVEL`.

Mật khẩu chứa ký tự đặc biệt dùng nháy đơn, ví dụ `DEMO_PASSWORD='Test#Password$123'`; không dùng escape của Make. Tests
cấu hình dùng thư mục tạm, không sửa `.env` local. Tests gọi seeder dùng `testutil.Database` trước để load cấu hình.
Tests unit thuần túy không tự thay đổi môi trường.

Error pages được kiểm tra qua `web.RenderError` và router. Locale packs được kiểm tra qua `i18n.LoadDirectory`; test
không cần truy cập biến private của package.

HTTP fixtures dùng `server.NewHandler(config.DefaultHTTP(), deps)` với logger discard. `test/web/query_budget_test.go`
dùng pgx tracer để kiểm soát budgets hiện tại: Products ≤6, login 10, `/users` 5, `/roles/new` 3 queries; Products cũng
kiểm tra connection đã được trả về pool sau response. Chạy benchmark login không cần DB:

```sh
go test ./test/web -run '^$' -bench BenchmarkLogin -benchmem -count=2
```

Benchmark report p50/p95 và allocations cho request HTML login; không đại diện tải PostgreSQL hoặc browser. Lifecycle
tests mở listener localhost ephemeral, chỉ test Database helper mới cần TEST_DATABASE_URL.

Order tests gọi trực tiếp orders.Service; điều chỉnh kho dùng inventory.Service. Architecture tests kiểm tra các feature
module đảm bảo không có SQL trong controller/service và không có dependency ngược về server hoặc feature module khác.
Các test nghiệp vụ/HTTP cũ được dùng lại cho pilot, không đổi database schema hay URL.

`TestInventoryModuleAdjustmentHTTP` kiểm tra manager submit và redirect, viewer bị chặn, retry cùng key không nhân đôi
movement, key trùng payload khác bị từ chối, negative adjustment không làm tồn kho âm, và GET hiển thị balance sau cập
nhật. Tests order/inventory hiện có tiếp tục xác nhận atomic rollback và concurrent oversell.

Password KDF/verification benchmarks:
`go test ./test/security -run '^$' -bench BenchmarkPassword -benchmem -benchtime=1s -count=3`. Fixtures dùng cùng
password/salt/key length để so sánh thuật toán; không bao gồm HTTP/DB.
Xem [kết quả và RAM budget](../docs/performance/overview.md#password).

Migrations tests hiện xác minh baseline 0001 + catalog 0002 + user_roles 0003 + record scopes 0004 + granular expand
0005 (fresh/repeat/upgrade/custom metadata/grants/assignment backfill). Role form tests gồm resource blocks và 422;
test/frontend/permission-groups.test.ts kiểm tra select-all, indeterminate, required grants và SPA cleanup.

Multi-role 06B tests: test/service/multi_role_test.go (union/dedup/provenance, live revoke, secondary-admin guard,
last-admin rollback/concurrency), test/web/multi_role_test.go (checkbox roles, assignment replacement/session
revoke/422/no implicit read), query_budget_test.go (17-role Products vẫn 6 query). Tests chỉ dùng schema cô lập.

## Permission-only regression tests

`repository/permission_query_test.go` kiểm tra deny khi thiếu principal, stale grants và concurrent policy revoke.
`web/permission_access_test.go` kiểm tra cùng permission dù khác role name, resource-wide access, direct deny/revoke và
Data access endpoints đã bỏ.
`architecture/data_scope_test.go` cấm production gọi model.SystemContext. Fixture nội bộ dùng testutil.SystemContext ()
rõ ràng; HTTP vẫn nhận actor thật qua middleware, WithAuthorization xóa trusted marker. Mutation tests chạy trên schema
PostgreSQL test cô lập, không thay grants/data DB local thật.
Runbook: [06C](../docs/plans/dynamic_rbac/implementation.md#06c).

## Granular cutover regression tests

web/granular_rbac_test.go phủ confirmation, custom binding, granular revoke dù giữ manage,
wildcard/namespace/missing binding, governance rebind, audit và profile concurrency. Repository test rechecks stale
binding trước mutation; migration tests so 54 bindings với executable registry và kiểm tra upgrade giữ nguyên
grants/users.
Các schema test độc lập; [runbook 06D](../docs/plans/dynamic_rbac/implementation.md#06d) tách kết quả test với rollout
local/production.

06E: `effective_ui_test.go` kiểm tra action/scope UI và direct request; `query_budget_test.go` giữ 7 queries cho
products read-all/update-own ở page size 10/100. `app_test.go` kiểm tra product active-only và nhãn order option không
nối status.

06F: `go test -race ./test/authorization -count=1` chạy Redis subprocess riêng (cần redis-server executable) và
PostgreSQL schema cô lập. Không dùng Redis local để FLUSHDB. Coverage: versions/revoke/rollback/corruption/outage/stale
fill/concurrency/expiry/HTTP/mutation recheck; migration suite kiểm tra triggers. DB-only web query budgets vẫn giữ
nguyên.

06G: `make benchmark-authz` chạy load measurement opt-in, không bật race, dùng DB schema/Redis process cô lập.
`AUTHZ_BENCH_SAMPLES` mặc định 300 (cold 100); `AUTHZ_BENCH_REPORT` mặc định /tmp/catalog-authorization-benchmark.json.
Explicit benchmark thiếu TEST_DATABASE_URL hoặc redis-server sẽ fail. Case matrix kiểm tra query counts/hits/loads;
report có latency percentiles, app CPU/RSS/allocations và Redis bytes/latency/CPU/memory. Không chạy benchmark
song song `make check` hoặc load khác khi cần so số. [Report 06G](../docs/performance/overview.md#authorization).

### RBAC model lookup

`go test ./test/model -race` kiểm tra snapshot rebuild, exact grants, JSON, mutable projection revoke và concurrent
reads.
`go test ./test/model -run '^$' -bench BenchmarkRolePermissionLookup -benchmem` đo hit/miss ở 10/100/1000 grants.
Chạy benchmark không bật race; xem [RBAC design](../docs/rbac/design.md#model) cho giới hạn và kết quả local.

Business cache integration tests start disposable Redis processes and use isolated PostgreSQL schemas.
Run `go test -race ./test/cache` with `TEST_DATABASE_URL` set. The opt-in `make benchmark-db-cache`
measures actual SQL calls via pgx tracing, pool waits and p50/p95; the report defaults to
`/tmp/catalog-db-cache-benchmark.json`. This repository workload excludes session and HTTP queries.

### Sorting tables

Với `TEST_DATABASE_URL` trỏ tới DB test riêng:

```sh
go test -race -count=1 ./test/repository ./test/web -run 'TestSort|TestCatalogSort|TestEveryAdvertisedSort|TestReferenceSorting|TestOtherListSort'
TABLE_SORT_BROWSER=1 go test -count=1 -run '^TestSortableTablesBrowser$' -v ./test/web
```

Browser opt-in cần Node/Chrome; dùng schema, server và Chrome profile cô lập.
Bao phủ cycle asc/desc/none, numeric/reference sorting trước pagination, whitelist SQL,
search/page-size/history, icon 20px cùng hàng ở light/dark, desktop/mobile viewport,
First/Last, dropdown và nhập trang khi hơn 100 trang, chiều cao controls 32px,
và Inventory giữ draft/key khi sort/filter/chuyển trang. None khôi phục thứ tự mặc định, không phải sắp xếp ngẫu nhiên.
