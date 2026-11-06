# Plan 09 — bàn giao local 06/11/2026

Đã hoàn tất **09A → 09F** trong repo, giữ modular monolith, host PostgreSQL,
permission-only và session/mutation transaction gates. Giữ các chỉnh sửa UI/tài liệu
có sẵn khi bắt đầu. Không thêm migration/extension/index hoặc tăng connection pool.
Staging/production rollout không thuộc acceptance local này.

| Phase | Kết quả                                                                    | Evidence                                                    |
|-------|----------------------------------------------------------------------------|-------------------------------------------------------------|
| 09A   | Harness Start/drain đúng readiness, cache race ×3                          | [Lifecycle](09a-cache-lifecycle.md)                         |
| 09B   | Inventory duyệt hết 239 balances, giữ filters/size, 422                    | [Pagination](09b-inventory-pagination.md)                   |
| 09C   | Lookup có giới hạn theo action binding; frontend debounce/abort/generation | [Contract, matrix, HTML sizes](09c-lookup-contract.md)      |
| 09D   | Tách empty search, giữ substring/exact Count/OFFSET                        | [162 query plans và quyết định](09d-search-contract.md)     |
| 09E   | Labels batch theo IDs trang, giữ quyền, không N+1                          | [Before/after latency/allocations](09e-reference-labels.md) |
| 09F   | DB observer khi cache disabled, metrics tách drain, ack đúng IDs           | [Outbox measurements/runbook](09f-outbox-operations.md)     |

## Gate cuối

- `make check`: [log](final-check.log), 15 frontend tests/typecheck, vet và Go race suite đạt.
- `make build`: [log](final-build.log), assets + Go binary đạt.
- `go test -race -count=1 -json ./...`: [raw](final-go-race.jsonl),
  [summary](final-summary.json): 279 tests/subtests pass, 16 packages pass, không fail
  hoặc dependency skip. 6 tests opt-in (reports/browser) skip có chủ ý.
- `go test -race -count=3 -timeout=90s -v ./test/cache`:
  [log](final-cache-race.log), PASS; standalone + PostgreSQL/outbox + disposable Redis
  chạy thật, hai workers và mutation sau snapshot, disabled-cache observer/metrics,
  timeout/recovery/shutdown. Chỉ 2 report tests skip khi không đặt biến opt-in.
- `PLAN09_BROWSER=1 go test -count=1 -run '^TestPlan09Browser$|^TestBoundedLookup|^TestLookupHTML' -v ./test/web`:
  [log](final-browser.log), PASS. Chrome desktop 1440×1000/mobile viewport 390×844,
  production handler/assets vừa compile, profile/schema riêng; SPA Next/Previous,
  history, filter reset, page-size sau replace results, lookup keyboard/PageDown,
  order create/update choices, customer/address reset, catalog categories/tags.
- Fixture size cuối: 1.000 → 10.000 rows/resource không tăng HTML/native option count
  trên inventory, new order, orders filter, new product, new address. 422 giữ selected
  product/customer/address ngoài initial lookup page.
- `git diff --check`: đạt sau code và tài liệu cuối.

Browser dùng viewport emulation, chưa phải physical devices. HTTP measurements dùng
production handler qua httptest, không TCP/reverse proxy/distributed load. Fresh suite
chạy lại sau fixture cuối; đo benchmark riêng, không cùng race/load khác. Reports
09D/09E/09F và benchmark harness legacy 09A đã chạy opt-in riêng. Authorization report
06G không chạy lại vì ngoài scope Plan 09.

## Số đo đáng chú ý

Tại 10.002 products, median SQL empty Count 4,823 → 0,594 ms; empty deep list
5,255 → 0,724 ms. Search có nội dung giữ nguyên SQL/semantics, chưa thêm index/cursor.
Tại 10.000 reference rows, list 10 vẫn 6 SQL/request nhưng handler p50
25,274 → 2,268 ms và allocations ~12,33 → 0,62 MB/request. Số đo local 3 runs cùng
fixture/config, không là phần trăm tăng tốc/SLO production.

Outbox 10.000 events: observation ~0,8–1,2 ms; drain direct ~257–306 ms/batch sequence,
100 batches; worker thực thêm delay giữa batch (~9,9s nếu không có writes/outage mới).
Giữ batch 100, 100ms delay; exact observation mặc định 15s/timeout 1s độc lập Redis.
Các raw reports ghi SQL/args/plans, distribution, runtime và table churn.

## Các quyết định cần biết khi release

- Backend/frontend lookup phải cùng release. Query max 200 ký tự, search limit
  20/max 50, hydrate max 50 IDs; tags chọn tối đa 50. Address luôn có customer filter;
  products thêm vào order active-only, giá/tồn kho vẫn recheck trong transaction.
- Lookup search/labels đọc DB có giới hạn; không cache query strings. Business Redis
  production chủ yếu workspace. Full-options API/keys giữ compatibility/invalidation
  cho binary cũ; cache benchmark legacy không đại diện workload mới.
- DB-only observer luôn chạy; `/metrics` vẫn dedicated Basic Auth. Khi observation
  lỗi, xem success/timestamp thay vì tin pending cũ. Không sum shared backlog giữa
  instances. Không có query DB theo mỗi scrape.
- Trước re-enable cache/restore xoay namespace chung cho các instances, drain trước
  warm hits; không xóa pending events theo tuổi hoặc bỏ gate. Theo [runbook 09F](09f-outbox-operations.md).
- Không có SQL migration cần apply ở Plan 09. Deployment/restore/production sign-off
  tiếp tục theo [Plan 07](../../plans/data_migration_cicd/plan-07-data-migration-cicd.md).

[Plan/checklist](../../plans/performance/plan-09-performance-optimization.md) ·
[Performance overview](../overview.md) · [Docs](../../README.md)
