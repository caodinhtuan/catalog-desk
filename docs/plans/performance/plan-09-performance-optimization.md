# Plan 09 — Tối ưu luồng đọc và độ tin cậy cache

Ngày lập: **06/11/2026**. Trạng thái: **hoàn tất local 09A–09F; chưa triển khai staging/production (ngoài phạm vi)**.

## 1. Mục tiêu và giới hạn

Ưu tiên khả năng kiểm chứng và tính đầy đủ của dữ liệu, sau đó giảm lượng dữ liệu phải đọc,
truyền và xử lý cho mỗi trang. Thực hiện lần lượt **09A → 09B → 09C → 09D → 09E → 09F**;
mỗi giai đoạn cần evidence trước khi đánh dấu hoàn tất.

Giữ PostgreSQL host làm nguồn dữ liệu chính, Redis tùy chọn và kiến trúc modular monolith hiện tại.
Authorization tiếp tục permission-only, áp dụng toàn resource; lookup phải giữ đúng quyền của luồng
nghiệp vụ gọi nó. Session gate, mutation authorization refresh và kiểm tra giá/tồn kho trong transaction
vẫn là điều kiện bắt buộc.

Phạm vi chưa bao gồm thay framework, Docker hóa, tăng connection pool, cache mọi bảng, đổi password
hash hoặc triển khai staging/production. Dashboard, asset caching/compression và giới hạn concurrent
password hashes chỉ đưa vào đợt tiếp theo nếu có số đo chứng minh cần thiết.

## 2. Baseline từ lượt rà soát

| Quan sát đã kiểm chứng                                            | Nguồn                                                            | Ý nghĩa                                                      |
|-------------------------------------------------------------------|------------------------------------------------------------------|--------------------------------------------------------------|
| TypeScript, 12 frontend tests và `go vet` đạt                     | `make check` ngày 06/11                                          | Baseline kiểm tra tĩnh/frontend                              |
| 5 cache tests lỗi, chạy riêng vẫn lặp lại                         | `go test -race -count=1 ./test/cache`                            | Cần sửa coverage/lifecycle trước benchmark                   |
| Nhóm Go còn lại đạt trong lượt `make check`                       | Log cùng lượt rà soát                                            | Một số package có cached results; chưa phải fresh full-suite |
| Inventory dùng `LIMIT 200`, không có phân trang                   | `internal/modules/inventory/repository.go`                       | Không xem được dữ liệu ngoài 200 dòng đầu                    |
| Options đọc toàn bộ resource                                      | `internal/repository/catalog_options.go`                         | Cache không giới hạn kích thước HTML/DOM                     |
| Autocomplete lọc toàn bộ options rồi mới lấy 50 kết quả           | `frontend/src/components/autocomplete.ts`                        | Lượng xử lý vẫn tăng theo tổng dữ liệu                       |
| Product search ghép cột và gọi `strpos`; List và Count chạy riêng | `internal/repository/product.go`                                 | Có nguy cơ tốn CPU/scan khi dữ liệu lớn                      |
| Trang catalog tải toàn bộ options để đổi FK thành label           | `internal/modules/catalog/controller.go`, `controller_detail.go` | Công việc không giới hạn theo số dòng trang                  |
| Trigger luôn ghi outbox; worker chỉ chạy khi business cache bật   | Migration 0008, `cmd/web/run.go`                                 | Backlog có thể tăng khi tắt cache lâu ngày                   |

Năm tests lỗi: `TestHitTTLAndCorruption`, `TestInvalidationDoesNotResurrectOldLoadOrShareItsFlight`,
`TestRedisOutageAndDBErrors`, `TestWorkspaceHitSaveRollbackAndOtherInstance`,
`TestOptionsPermissionsAndEveryRepositoryMutation`.

Log của lượt rà soát nằm ở `/tmp/catalog-optimize-check.log` và
`/tmp/catalog-optimize-cache-check.log`; đây là file local tạm thời, không phải evidence được lưu lâu dài.
Chưa đo tải HTTP, browser performance hay `EXPLAIN ANALYZE`; không dùng review này để cam kết phần trăm tăng tốc.

## 3. Thứ tự và điều kiện chuyển giai đoạn

| Giai đoạn                          | Ưu tiên           | Kết quả bắt buộc                                    | Phụ thuộc |
|------------------------------------|-------------------|-----------------------------------------------------|-----------|
| 09A — Cache lifecycle/tests        | Cao, làm đầu tiên | Cache suite xanh và test đúng readiness thật        | Không     |
| 09B — Inventory pagination         | Cao               | Xem được toàn bộ tồn kho qua các trang              | 09A       |
| 09C — Bounded lookups              | Cao               | Form/filter không tải toàn bộ resource lớn          | 09B       |
| 09D — Search và pagination queries | Vừa               | Search contract rõ, query plan và số đo trước/sau   | 09C       |
| 09E — Labels theo dữ liệu trang    | Vừa               | List/detail không tải cả resource chỉ để lấy label  | 09D       |
| 09F — Outbox vận hành dài hạn      | Vừa               | Giám sát lúc cache tắt và xử lý backlog có giới hạn | 09E       |

## 4. 09A — Sửa cache lifecycle và tests

**Vấn đề:** `cache.New` khởi tạo `ready=false`; helper trong `test/cache/cache_test.go` chỉ tạo cache,
chưa gọi `Start`. Helper drain repository trực tiếp cũng không thay thế lifecycle readiness của cache.
Đây là nguyên nhân rõ ở setup cần sửa trước; các lỗi còn lại phải xác minh sau thay đổi, không mặc định
tất cả đều cùng nguyên nhân.

Công việc:

- [x] Phân biệt setup cho test cache đơn lẻ và setup repository có PostgreSQL/outbox.
- [x] Cache đơn lẻ: chạy `Start` với drain giả có kiểm soát; đợi readiness bằng tín hiệu có timeout.
- [x] Repository: chạy worker với `CacheInvalidationRepository.Drain`, xử lý backlog ban đầu;
  khởi động cả instance thứ hai trước khi kỳ vọng warm hit.
- [x] Không ép biến private `ready`, không sửa production thành ready ngay lúc `New` để làm test xanh.
- [x] Test readiness: trước khi drain xong phải fallback DB; sau khi drain xong mới nhận hit;
  backlog/drain lỗi và Redis phục hồi giữ đúng gate.
- [x] Giữ coverage stale fill, flight sau invalidation, canceled waiter, timeout, outage,
  rollback, shutdown và capacity. Dùng đồng bộ có điều kiện thay sleep tùy ý khi có thể.
- [x] Kiểm tra benchmark harness cũng tuân thủ lifecycle; sửa nếu đang dùng setup cũ.

File chính: `test/cache/cache_test.go`, `test/cache/repository_test.go`, `test/cache/performance_test.go`,
`internal/cache/cache.go`, `internal/repository/cache_invalidation.go`.

**Acceptance:** cả 5 tests lỗi qua; `go test -race -count=3 ./test/cache` qua không skip dependency;
fresh full-suite qua. Không nới timeout để che sai lifecycle và không tuyên bố sửa production cache
nếu thay đổi thực tế chỉ ở test harness.

## 5. 09B — Phân trang tồn kho

Công việc:

- [x] Dùng helper `shared.Pagination`/`repository.PageSize` hiện có, lấy `pageSize+1` dòng để biết Next.
- [x] Repository nhận page/pageSize cùng warehouse/product filters; bỏ giới hạn cứng 200.
- [x] Sort ổn định: giữ thứ tự hiển thị warehouse code/product SKU và thêm khóa duy nhất nếu cần.
- [x] Next/Previous giữ filters và page size; đổi filter đưa về trang đầu.
- [x] Điều chỉnh tồn kho giữ warehouse/product filter; quy định rõ redirect sau save về trang đầu
  của bộ lọc đó, không mang page cũ sang tập dữ liệu khác.
- [x] POST lỗi 422 giữ lựa chọn/giá trị form; ID filter không hợp lệ không được mở rộng kết quả.
- [x] Dùng pagination component hiện tại, bổ sung bản dịch nếu có text mới.

File chính: `internal/modules/inventory/{repository,controller}.go`, template `pages/inventory.gohtml`,
`frontend/src/components/inventory-filters.ts`, `test/web/inventory_test.go`,
`test/frontend/inventory-filters.test.ts`.

**Acceptance:** fixture trên 200 balances; duyệt hết các trang trên dataset tĩnh không thiếu/trùng dòng;
page cuối/empty/out-of-range hợp lý; filter, adjust, 422, quyền read/adjust hoạt động đúng.
Browser desktop/mobile kiểm tra Next/Previous, SPA và back/forward. Giai đoạn này chấp nhận OFFSET
có giới hạn; chưa tự chuyển toàn bộ inventory sang cursor trước khi có số đo.

## 6. 09C — Lookup có giới hạn và autocomplete từ server

### Contract và authorization

- [x] Lập bảng resource → màn hình gọi → permission/binding → filters trước khi thêm endpoint.
  Bao gồm order create/update, inventory read/adjust, catalog create/update và customer-address.
- [x] Dùng các route lookup cụ thể, tên resource theo whitelist; query không được truyền tùy ý
  tên table/column, SQL hoặc permission từ client. Tên URL cuối cùng chốt cùng action registry hiện có.
- [x] Contract: query tối đa 200 ký tự, limit mặc định 20/tối đa 50; trả `items`, `has_more`,
  cursor trang tiếp theo nếu còn. Sort có khóa ổn định; validate cursor và filters.
- [x] Projection chỉ có ID/label và metadata cần thiết như status/parent ID; không trả toàn entity.
- [x] Hydrate ID đang chọn độc lập kết quả search, tối đa 50 IDs/request, cùng authorization và filters.
- [x] Customer addresses luôn lọc theo customer đang chọn; ID từ customer khác không hydrate được.
- [x] Active-only cho sản phẩm thêm vào order; backend transaction vẫn tự kiểm tra trạng thái thật.
- [x] Session/quyền được kiểm tra ở mọi search/hydrate request. Không mặc định lookup nào cũng cần
  quyền catalog read nếu luồng hiện tại cho phép lookup theo action nghiệp vụ khác.

### Backend và frontend

- [x] Thay full-load products/customers/addresses trước; sau đó chuyển các reference options còn lại
  sang contract có giới hạn, bao gồm tags nếu cần tìm/chọn nhiều.
- [x] Lookup search đọc DB có giới hạn; ban đầu không cache tùy ý từng chuỗi tìm kiếm vào Redis.
  Giữ cache workspace hiện có, chỉ bỏ callers/full-options keys sau khi kiểm tra hết đường dùng.
- [x] Render lựa chọn hiện tại và tập khởi đầu nhỏ; không nhúng lại toàn bộ options trong HTML/JSON.
- [x] Debounce 250 ms, hủy request cũ và kiểm tra generation để response cũ không ghi đè lựa chọn mới.
- [x] Dùng AbortSignal lifecycle của SPA; cleanup listener/request khi rời trang.
- [x] Có loading/empty/error/retry, bàn phím, aria combobox, tải thêm và giữ selection sau 422.
- [x] Khi đổi customer, xóa address cũ và hủy request address cũ; giữ lựa chọn “địa chỉ mới”.
- [x] Giữ submit bằng ID và kiểm tra FK ở server. Nếu JS không chạy, hiển thị trạng thái/hướng dẫn
  rõ ràng; không giải quyết fallback bằng cách tải toàn bộ resource.

File chính: catalog options/repository/routes, `internal/web/shared/business_fields.go`, templates forms,
controllers orders/inventory/catalog, `frontend/src/components/{autocomplete,order-address,tags}.ts`,
lookup HTTP/repository tests và frontend tests tương ứng.

**Acceptance:** fixture lớn hơn một trang lookup; tìm và chọn được ID ngoài trang đầu; initial HTML,
response lookup và số DOM options có giới hạn khi dataset tăng 10 lần. Tests bao phủ deny/direct URL,
ID hydration, customer mismatch, wildcard/action binding, race response, navigation cleanup và 422.
Browser kiểm tra thao tác chuột/bàn phím trên desktop/mobile cho order, inventory và catalog forms.

## 7. 09D — Tối ưu search và truy vấn phân trang

Công việc:

- [x] Ghi contract search đang có trên từng resource; đặc biệt product hiện tìm được SKU/name,
  ID category/brand, price và status. Mọi thay đổi hành vi phải ghi rõ, có ví dụ trước/sau.
- [x] Tách nhánh query rỗng để không `concat_ws/lower/strpos` toàn bộ cột khi chỉ mở danh sách.
- [x] Ưu tiên field phù hợp: SKU/email/code chính xác hoặc prefix, name theo text search phù hợp;
  tách status/category/brand/price thành filter nếu giao diện cần giữ khả năng tìm theo chúng.
- [x] Đo `EXPLAIN (ANALYZE, BUFFERS)` trên DB disposable với dữ liệu đủ lớn cho empty search,
  search phổ biến/hiếm, filters, trang đầu và trang sâu. Không chạy load trên DB nghiệp vụ.
- [x] Chọn B-tree/trigram/full-text theo contract và query plan thực tế. Nếu dùng trigram,
  ghi dependency `pg_trgm`, quyền cài extension và phương án rollout trong migration mới.
- [x] Review `COUNT`: giữ exact count khi UI cần; nếu bỏ/ước lượng phải đổi UI/contract rõ ràng.
  Không gộp COUNT vào query theo thói quen nếu chưa chứng minh có lợi.
- [x] Đo OFFSET ở products/orders; chỉ thêm cursor khi trang sâu thực sự tốn tài nguyên và đã
  chốt hành vi URL, back/forward, filters. Bước này được phép kết luận chưa cần cursor.

File chính: `internal/repository/{product,customer,customer_address,category,brand,tag,warehouse}.go`,
`internal/modules/catalog/catalog_mapping.go`, `internal/modules/orders/repository.go`,
tests repository/web, migration mới khi cần và tài liệu performance.

**Acceptance:** test contract search/filter qua; SQL có tham số; không mất quyền truy cập;
có query plans và số đo trước/sau cùng dataset. Index chỉ được coi hữu ích khi có evidence;
bảng nhỏ dùng sequential scan không tự động bị coi là lỗi. Không sửa migrations đã apply.

## 8. 09E — Lấy labels theo dữ liệu của trang

Công việc:

- [x] Thống kê reference fields ở catalog list/detail; loại bỏ `c.Options` toàn resource cho việc
  hiển thị label. Chuyển reference labels sang read projection typed riêng.
- [x] Ưu tiên JOIN ở truy vấn list/detail; dùng LEFT JOIN cho FK nullable để không mất record.
  Nếu không phù hợp, batch theo IDs đang có trong trang thay vì một query mỗi dòng.
- [x] Giữ permission lookup hiện tại khi quyết định label nào được hiển thị; không để JOIN làm
  lộ reference data mà luồng cũ không được phép đọc.
- [x] Không nhân bản dòng khi JOIN quan hệ nhiều-nhiều; tags xử lý riêng/batch theo product IDs.
- [x] Giữ typed entity repositories cho ghi nghiệp vụ; read model không đẩy logic label vào model.
- [x] Cập nhật query-budget tests theo contract mới và kiểm tra 10/100 rows không phát sinh N+1.

File chính: catalog list/detail controllers, `catalog_mapping.go`, các typed repositories/read projections,
`test/web/query_budget_test.go`, repository và permission-access tests.

**Acceptance:** list/detail không gọi full options để lấy label; query count không tăng theo số rows;
nullable/missing references hiển thị đúng; fixtures và tests chứng minh không rò rỉ label qua quyền lookup.
Đo allocations/response latency khi bảng reference tăng, không chỉ đếm SQL.

## 9. 09F — Kiểm soát outbox khi vận hành lâu dài

**Nguyên tắc:** event phải bền vững qua Redis outage/cache disabled. Không xóa backlog theo tuổi đơn thuần,
không xóa event chưa xác nhận invalidation và không để event mới bị xóa nhầm khi worker đang xử lý.

Công việc:

- [x] Bổ sung quan sát pending/oldest ngay khi business cache tắt, qua observer DB riêng có timeout,
  polling interval cấu hình được và lifecycle shutdown rõ ràng; tránh query trên mỗi HTTP request.
- [x] Đo chi phí `COUNT(*)/min(created_at)` khi backlog lớn; tách nhịp metrics khỏi drain nếu cần,
  giảm nhịp lấy exact count khi rỗng/ít thay đổi. Giữ metric names và auth `/metrics` hiện tại.
- [x] Đề xuất ngưỡng cảnh báo theo tốc độ ghi, kích thước bảng và tốc độ drain đo được;
  không tự gán ngưỡng production thiếu baseline.
- [x] Đo batch 100 hiện tại; chọn batch/nhịp drain hữu hạn theo thời gian xử lý và locks.
- [x] Giảm event trùng theo resource trong một batch. Nếu bổ sung compaction bền vững, thiết kế
  watermark/generation và concurrency trước: invalidation thành công rồi mới acknowledge đúng
  tập event đã lấy, giữ nguyên event mới sau watermark. Không sửa trigger thành một pending row
  mỗi resource nếu chưa chứng minh không mất invalidation ở concurrent transactions.
- [x] Bổ sung runbook bật lại cache: xoay namespace theo quy trình restore/re-enable đã có,
  drain backlog rồi mới nhận hits; nêu cách quan sát và xử lý khi Redis chưa phục hồi.
- [x] Migration mới nếu thay schema/index; giữ tương thích rollback binary và worker cũ hoặc ghi rõ
  điều kiện deploy. Không tự chạy cleanup trên DB nghiệp vụ.

File chính: `internal/repository/cache_invalidation.go`, `internal/cache/{cache,metrics}.go`,
`cmd/web/run.go`, config, migration mới nếu cần, tests cache/concurrency và
[Plan 08](../database_cache/plan-08-database-cache.md).

**Acceptance:** cache tắt vẫn quan sát backlog; outage không mất event; re-enable không nhận hit trước
startup drain; hai workers không acknowledge nhầm event; mutation trong lúc drain không bị xóa mất.
Large-backlog fixture có số đo drain/metrics/lock duration, không giữ transaction qua thời gian Redis
không giới hạn. Shutdown dừng được observer/worker.

## 10. Kiểm chứng và evidence

Mỗi giai đoạn chỉ đánh dấu hoàn tất sau khi cập nhật mục evidence dưới đây. Dùng PostgreSQL test riêng,
schema và Redis process cô lập. Kiểm tra dependency/skip; cached result không thay fresh integration run.

```sh
# 09A và các lần sửa cache/outbox
go test -race -count=3 ./test/cache

# Kiểm tra chung sau mỗi giai đoạn; build khi có source/assets/template thay đổi
make check
make build

# Gate cuối: chạy mới toàn bộ Go suite, ghi lại skip/dependency status
go test -race -count=1 ./...
git diff --check
```

Chạy benchmark riêng, không cùng race tests/load khác. Khởi đầu với dataset 1.000 và 10.000 products,
customer/address tương ứng, inventory trên 200 balances; tăng tới 100.000 nếu máy test đủ tài nguyên.
Ghi rõ distribution, index, cache state, toolchain, CPU/RAM và concurrency. Dữ liệu benchmark nằm trong
DB disposable, không dùng seed-reset trên DB ứng dụng.

Đo trước/sau tối thiểu 3 runs với cùng cấu hình: HTTP p50/p95, SQL count/time, query plans/buffers,
allocations/request, bytes HTML/JSON, DOM options, cache hit/fallback và outbox drain/lag theo workload.
Không đặt cam kết latency production từ số đo local; local acceptance chính là dữ liệu có giới hạn,
đúng nghiệp vụ và không regression đã xác minh. Đo phần thay đổi, không lặp benchmark không liên quan.

Lưu báo cáo và raw evidence có thể tái lập dưới `docs/performance/plan-09/` khi thực sự chạy;
không tạo số liệu hoặc đánh dấu pass trước. Cập nhật [Performance overview](../../performance/overview.md),
[Frontend](../../frontend/README.md), [Testing](../../testing/strategy.md) theo hành vi đã triển khai.
Browser dùng binary vừa build/restart vì templates/assets được embed.

| Giai đoạn | Trạng thái | Evidence / điều kiện còn thiếu                                                                                    |
|-----------|------------|-------------------------------------------------------------------------------------------------------------------|
| 09A       | Hoàn tất   | [Báo cáo 09A](../../performance/plan-09/README.md#09a); race ×3 và fresh full-suite đạt                           |
| 09B       | Hoàn tất   | [Báo cáo 09B](../../performance/plan-09/README.md#09b); 239 balances, desktop/mobile viewport                     |
| 09C       | Hoàn tất   | [Contract/evidence 09C](../../performance/plan-09/README.md#09c); bounded HTML và browser order/inventory/catalog |
| 09D       | Hoàn tất   | [Báo cáo 09D](../../performance/plan-09/README.md#09d); 162 query plans, không thêm index/cursor                  |
| 09E       | Hoàn tất   | [Báo cáo 09E](../../performance/plan-09/README.md#09e); batch IDs, quyền/query budget, allocations trước/sau      |
| 09F       | Hoàn tất   | [Báo cáo 09F](../../performance/plan-09/README.md#09f); observer khi disabled, 2 workers, backlog/locks, race ×3  |

### Gate cuối — 06/11/2026

[Tổng hợp bàn giao và raw evidence](../../performance/plan-09/README.md): `make check`,
`make build`, fresh `go test -race -count=1 -json ./...`, cache race ×3 và Chrome
acceptance đạt. Fresh Go suite có 279 tests/subtests pass, 6 tests opt-in skip có chủ
ý (reports/browser), **không dependency skip**. Reports/browser được chạy riêng theo
scope. Giữ search substring/exact Count/OFFSET; không thêm index, extension, migration
hoặc tăng pool. Tags chọn tối đa 50; không hydrate/search arbitrary tables/permissions.

Fixture cuối tăng 1.000 → 10.000 rows/resource (products/customers/addresses/categories/
brands/tags/warehouses): HTML/options của inventory, orders/new, orders filter,
products/new và customer_addresses/new không tăng. Chrome desktop/mobile là viewport
emulation trên handler/assets vừa compile, không physical-device/staging validation.

## 11. Rollout và bàn giao

Mỗi phase là một thay đổi review được, không gộp sửa tests với thay đổi search semantics hoặc outbox schema.
09C phải cập nhật backend/frontend cùng release; 09D/09F chỉ apply migration mới sau khi xem kế hoạch
triển khai. Binary rollback không tự rollback SQL. Không xóa dữ liệu outbox chỉ để rollback.

Sau từng phase ghi: file thay đổi, hành vi trước/sau, lệnh đã chạy, kết quả/skip, evidence browser/load
thực có và phần chưa xác minh. Plan 09 không thay thế các deployment/restore gates của
[Plan 07](../data_migration_cicd/plan-07-data-migration-cicd.md).

[Plan tracker](../README.md) · [Documentation navigation](../../README.md)
