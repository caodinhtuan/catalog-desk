# Plan 09 — bàn giao local 06/11/2026

Đã hoàn tất **09A → 09F** trong repo, giữ modular monolith, host PostgreSQL,
permission-only và session/mutation transaction gates. Giữ các chỉnh sửa UI/tài liệu
có sẵn khi bắt đầu. Không thêm migration/extension/index hoặc tăng connection pool.
Staging/production rollout không thuộc acceptance local này.

| Phase | Kết quả                                                                    | Evidence                                      |
|-------|----------------------------------------------------------------------------|-----------------------------------------------|
| 09A   | Harness Start/drain đúng readiness, cache race ×3                          | [Lifecycle](README.md)                        |
| 09B   | Inventory duyệt hết 239 balances, giữ filters/size, 422                    | [Pagination](README.md)                       |
| 09C   | Lookup có giới hạn theo action binding; frontend debounce/abort/generation | [Contract, matrix, HTML sizes](README.md)     |
| 09D   | Tách empty search, giữ substring/exact Count/OFFSET                        | [162 query plans và quyết định](README.md)    |
| 09E   | Labels batch theo IDs trang, giữ quyền, không N+1                          | [Before/after latency/allocations](README.md) |
| 09F   | DB observer khi cache disabled, metrics tách drain, ack đúng IDs           | [Outbox measurements/runbook](README.md)      |

## Gate cuối

Kết quả dưới đây ghi nhận lượt chạy ngày 06/11/2026. Log thô, luồng test JSONL
và EXPLAIN JSON đã được dọn ngày 09/11/2026; giữ báo cáo tóm tắt, benchmark JSON
và lệnh tái lập trong từng phase. Đây không phải kết quả chạy lại sau khi dọn docs.

- `make check`: 15 frontend tests/typecheck, vet và Go race suite đạt.
- `make build`: assets + Go binary đạt.
- `go test -race -count=1 -json ./...`: [summary](final-summary.json): 279 tests/subtests pass, 16 packages pass, không
  fail
  hoặc dependency skip. 6 tests opt-in (reports/browser) skip có chủ ý.
- `go test -race -count=3 -timeout=90s -v ./test/cache`:
  PASS; standalone + PostgreSQL/outbox + disposable Redis
  chạy thật, hai workers và mutation sau snapshot, disabled-cache observer/metrics,
  timeout/recovery/shutdown. Chỉ 2 report tests skip khi không đặt biến opt-in.
- `PLAN09_BROWSER=1 go test -count=1 -run '^TestPlan09Browser$|^TestBoundedLookup|^TestLookupHTML' -v ./test/web`:
  PASS. Chrome desktop 1440×1000/mobile viewport 390×844,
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
Các benchmark JSON còn giữ distribution, runtime và table churn; SQL/args/plans
có thể tạo lại bằng lệnh trong [09D](README.md#09d).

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
  warm hits; không xóa pending events theo tuổi hoặc bỏ gate. Theo [runbook 09F](README.md#09f).
- Không có SQL migration cần apply ở Plan 09. Deployment/restore/production sign-off
  tiếp tục theo [Plan 07](../../plans/data_migration_cicd/plan-07-data-migration-cicd.md).

[Plan/checklist](../../plans/performance/plan-09-performance-optimization.md) ·
[Performance overview](../overview.md) · [Docs](../../README.md)

## Chi tiết các phase

<a id="09a"></a>

<details>
<summary>09A — Cache lifecycle test harness</summary>

## 09A — Cache lifecycle test harness

Ngày 06/11/2026. Production cache không thay đổi. `New` vẫn chưa ready;
worker xác nhận drain hết backlog mới cho phép cache hit.

- `unstarted` dành cho kiểm tra trước Start. Standalone dùng drain giả rỗng;
  repository dùng `CacheInvalidationRepository.Drain` thật, sau khi seed fixture.
- Chờ hit qua API/Stats công khai với deadline 3 giây. Instance thứ hai cũng Start
  trước khi thử warm hit dưới exclusive PostgreSQL lock.
- Poll interval test 1 phút (nằm trong validation production) giữ các thử nghiệm
  drain thủ công xác định; startup drain vẫn chạy ngay. Benchmark cũng Start/drain thật.
- Test thêm: fallback trước Start/trong startup drain, drain lỗi/chưa hết backlog,
  phục hồi rồi nhận hit; lỗi sau warm hit đóng gate, recovery mở lại; Close hủy
  drain đang chờ context, Close lặp; shared loader hết LoadTimeout.
- Giữ tests corruption/TTL, stale fill/flight, canceled waiter/capacity,
  outage/DB error, cross-instance save/rollback, SQL/truncate/crash retry và concurrent ack.

Evidence:

- `go test -race -count=3 -timeout=45s -v ./test/cache`:
  PASS, 38.011s. PostgreSQL test schema và
  Redis disposable thực chạy. Chỉ opt-in benchmark skip vì chưa đặt biến report.
- `go test -race -count=1 ./...`: PASS toàn bộ.
  Integration dùng TEST_DATABASE_URL trong `.env`, schema tự xóa sau test;
  không dùng database ứng dụng. Các benchmark opt-in không chạy trong gate này.
- Lượt trong sandbox ban đầu không kết nối được local sockets; đã chạy lại ngoài
  sandbox. Không dùng lỗi môi trường làm evidence pass.

Không có thay đổi runtime/HTML/assets ở 09A nên không cần browser hay đo tải HTTP.
09A sửa tính đúng đắn của harness, không tuyên bố tăng tốc production.

Benchmark harness đã chạy riêng sau toàn bộ thay đổi:
`DB_CACHE_BENCH_REPORT=... go test -count=1 -run '^TestReadCachePerformanceReport$' -v ./test/cache`
đạt ([report](09a-legacy-cache-harness.json)). Workload
workspace + full product options là API legacy, không đại diện production lookup
hiện tại; mục đích xác minh harness Start/drain trước warm hit.


</details>

<a id="09b"></a>

<details>
<summary>09B — Inventory pagination</summary>

## 09B — Inventory pagination

Ngày 06/11/2026. Bỏ LIMIT 200; truy vấn lấy pageSize+1, OFFSET có giới hạn
page 1..1.000.000 và size 10/20/50/100 qua helper hiện có. Sort warehouse code,
product SKU rồi warehouse/product IDs. Không thêm COUNT hay đổi transaction điều chỉnh kho.

Pagination component nằm trong results region, giữ filters và page size. Đổi filter
về trang đầu, vẫn giữ draft adjustment/key. POST 422 giữ lựa chọn và delta;
save redirect về trang đầu với warehouse/product đã chọn và page size hợp lệ.
GET filter ID sai trả 400; POST sai dùng sentinel -1 để không mở rộng kết quả.
Empty/out-of-range trả bảng rỗng, Previous cho phép quay lại.

Evidence:

- Fixture 239 balances, duyệt 5 trang size 50, xác nhận không thiếu/trùng SKU;
  kiểm tra out-of-range, filter ở trang sau. Tests HTTP cũ tiếp tục kiểm tra
  read/adjust permission, retry/idempotency, 422, scope và redirect page size.
- `make check`: PASS (frontend/typecheck, vet, race Go suite).
  Các package không bị ảnh hưởng có cached result; fresh full-suite ở 09A là gate trước đó.
- `make build`: PASS.
- `PLAN09_BROWSER=1 go test -count=1 -run '^TestPlan09Browser$' -v ./test/web`:
  PASS với Chrome headless desktop 1440×1000 và mobile
  viewport 390×844; Next/Previous qua SPA, history back/forward, đổi filter reset
  page và giữ size/draft, không overflow ngang toàn trang. Test sở hữu server
  dùng production handler/templates/assets được embed lúc compile mới, schema DB
  và Chrome profile riêng. Đây là viewport emulation, chưa phải thiết bị vật lý.

Tái lập browser: `make assets` trước lệnh trên; yêu cầu node, google-chrome và
TEST_DATABASE_URL disposable. Test browser mặc định opt-in để không ép môi trường CI có GUI.
Không đo tải latency ở phase này; acceptance là dữ liệu đầy đủ và hành vi phân trang.


</details>

<a id="09c"></a>

<details>
<summary>09C — Lookup contract và permission matrix</summary>

## 09C — Lookup contract và permission matrix

Mọi URL được đăng ký cụ thể từ whitelist dưới đây. Context là tên do server sở hữu;
không chấp nhận permission, table hay column từ query. Middleware Require dùng
chính action registry/bindings hiện có (bao gồm wildcard); không thêm permission mới.
Search và hydrate đi cùng route/gate, session được kiểm tra trên mỗi request.

| Context URL `/lookups/{context}/{resource}` | Resource                                  | Màn hình         | Action binding                             | Filter                       |
|---------------------------------------------|-------------------------------------------|------------------|--------------------------------------------|------------------------------|
| order-read                                  | customers                                 | Orders filter    | sales.orders:read                          | Không                        |
| order-create                                | customers, warehouses, customer_addresses | New order        | sales.orders:create                        | Address bắt buộc customer_id |
| order-update                                | products                                  | Add order item   | sales.orders:update                        | status=active                |
| inventory-read                              | warehouses, products                      | Inventory filter | inventory.stock:read                       | Không                        |
| inventory-adjust                            | warehouses, products                      | Adjust stock     | inventory.stock:adjust                     | Không                        |
| product-create / product-update             | categories, brands, tags                  | Product form     | catalog.products:create / update           | Không                        |
| address-create / address-update             | customers                                 | Address form     | catalog.customer_addresses:create / update | Không                        |

Query: `q` tối đa 200 Unicode ký tự; `limit` mặc định 20, tối đa 50, tối thiểu 1.
`cursor` opaque gắn với resource/query/customer/active filter; id ascending ổn định.
Hydrate: `ids=1,2` tối đa 50 positive IDs, độc lập search; vẫn áp dụng filters/quyền.
Response: `items` (`id`, `label`, `status`, `parent_id`), `has_more`, `next_cursor`.
Address thiếu/sai customer_id trả 400; customer mismatch hydrate không trả item.
Các tham số không thuộc contract trả 400. Search literal substring, không diễn giải
SQL wildcard. Ban đầu đọc DB trực tiếp có LIMIT, không cache query strings vào Redis.

Server render trang đầu nhỏ cộng IDs đang chọn. Tags cho phép tối đa 50 selections.
JS debounce 250ms, AbortController + generation, dùng AbortSignal lifecycle SPA;
load more phân trang trong dropdown, lỗi có retry. Không JS có hướng dẫn bật JS,
select chỉ chứa trang đầu và selection, không full-load fallback.

## Evidence 06/11/2026

- make check, build đạt.
- HTTP contract/size: fixture 102 products, phân trang toàn bộ
  active products không trùng/thiếu; cursor numeric ID, hydrate ngoài trang đầu,
  filters, deny/direct URL, wildcard/binding/revocation và customer mismatch đạt.
- Dataset 1.002 → 10.002 products: HTML inventory **48.359 bytes** ở cả hai kích thước, **50 native options**; lookup
  JSON dưới 1.000 bytes cho query cụ thể, POST 422
  giữ lựa chọn ngoài trang đầu. Đây là size acceptance, không phải latency benchmark.
- Chrome acceptance: desktop 1440×1000/mobile viewport 390×844,
  PageDown đổi trang lookup, chọn product ngoài initial page và đồng bộ adjustment,
  keyboard chọn customer, đổi customer xóa address, giữ action new address,
  tạo draft/order rồi tìm product, chọn category/tag ngoài initial page, search lại
  vẫn giữ checked tag. Dùng freshly compiled production handler với embedded assets,
  test schema/profile riêng. Không phải thử nghiệm trên thiết bị mobile vật lý.
- Frontend tests kiểm tra generation khi transport bỏ qua abort, đổi customer filter,
  SPA abort, error/retry; legacy address và inventory draft tests vẫn đạt.

Native select giữ placeholders/current selection, listbox chỉ render một trang lookup.
Mouse dùng Load more; keyboard dùng PageDown, Enter để thử lại khi lỗi. Tags tối đa
50 lựa chọn, checked tags giữ riêng khi đổi trang/tìm kiếm. Cache workspace và
full-options API/keys còn giữ cho compatibility/tests và list/detail cho tới 09E;
không cache chuỗi query lookup.

## Fixture mở rộng ở gate cuối

Gate browser/contract/size cuối kiểm tra 1.000 → 10.000 generated
rows cho từng resource: products, customers, addresses, categories, brands, tags,
warehouses. Kết quả cùng HTML bytes/native options ở cả hai kích thước:

| Trang                | HTML bytes | Native options |
|----------------------|-----------:|---------------:|
| Inventory            |     57.493 |             88 |
| New order            |     47.771 |             44 |
| Orders filter        |     34.942 |             29 |
| New product          |     64.788 |             45 |
| New customer address |     40.846 |             21 |

Số inventory lớn hơn fixture products-only bên trên vì warehouse options cũng được
seed đủ lớn; không phải tăng theo 10.000 rows. Product tags render tối đa 20 initial
choices, độc lập toàn bộ tags table. POST 422 giữ customer/address ngoài initial
page và address đúng parent. Inventory/order filter có noscript hướng dẫn tìm đầy
đủ bằng JavaScript. Gate cuối cũng kiểm tra page-size auto-submit sau khi thay results.


</details>

<a id="09d"></a>

<details>
<summary>09D — Search contract và lựa chọn query</summary>

## 09D — Search contract và lựa chọn query

Không đổi search semantics ở đợt này. List/Count vẫn exact count, cùng permission
predicate và case-insensitive literal substring trên các giá trị ghép bằng dấu cách:

| Resource           | Fields tìm kiếm                                     |
|--------------------|-----------------------------------------------------|
| products           | category ID, brand ID, SKU, name, price VND, status |
| customers          | email, full name, status                            |
| customer_addresses | customer ID, recipient, phone, street, city         |
| categories         | name, description                                   |
| brands / tags      | name                                                |
| warehouses         | code, name, status                                  |

Ví dụ trước/sau đều như nhau: `COF-001`, `coffee`, `120000`, `active`, category ID
đều có thể khớp products; `active` cũng khớp `inactive` vì substring, không phải
status filter. `%`, `_` là ký tự literal. Controller trim query như trước.
Không âm thầm chuyển sang SKU prefix hay bỏ numeric/status search.

Query rỗng chọn predicate `$1::text=''`: không concat/lower/strpos theo từng row;
query không rỗng giữ expression cũ. Có bind $1 text ngay cả khi rỗng để PostgreSQL
xác định type và giữ placeholder của limit/offset. List lấy size+1, Count riêng
vì UI hiện dùng exact total; chưa có evidence cần gộp count vào list.

Không thêm extension/index/migration trong phase này. B-tree hiện tại giữ tác dụng
sort ID; search ghép numeric/text across-fields hiện không có index phù hợp với
đầy đủ semantics. Trigram expression với concat_ws cần xử lý immutability và
rollout extension; thay contract/thiết kế index sẽ là quyết định riêng theo workload.

## Evidence local 06/11/2026

Kết quả EXPLAIN: 162 samples với SQL/args thực lấy từ pgx
tracer trên Product.List/Count và Orders.List. 3 runs trước/sau xen kẽ cùng schema,
ANALYZE trước đo. Before khôi phục chính expression cũ cho empty query; after
là SQL thực của repository. Nonempty SQL hai phía giống nhau. Existing indexes
của migrations, không thêm index/extension. Cache Redis tắt; concurrency 1;
không race/HTTP load đồng thời. Dataset synthetic, name `Product n`, SKU duy nhất,
90% active/10% inactive; orders 90% draft/10% confirmed cùng customer/warehouse.

Máy: Intel Core i7-12700, 20 logical CPUs, RAM 31.784 MiB; Go 1.26.0 linux/amd64.
Đây là warm local PostgreSQL, không phản ánh production/distributed load.

Median PostgreSQL execution time (ms), 3 runs:

| Case                             | 1.002 before/after | 10.002 before/after |
|----------------------------------|-------------------:|--------------------:|
| Empty first list                 |      0,036 / 0,015 |       0,018 / 0,005 |
| Empty exact Count                |      0,702 / 0,068 |       4,823 / 0,594 |
| Empty deep list (~98–99% offset) |      0,965 / 0,123 |       5,255 / 0,724 |
| Common text Count                |      0,536 / 0,534 |       5,345 / 5,391 |
| Rare text Count                  |      0,465 / 0,463 |       4,782 / 4,754 |

10.000 orders: first 0,023 ms, deep 3,697 ms, status/customer filter 0,048 ms.
Product list index scan/order và Count sequential scan hợp lý với dataset này.
Giữ OFFSET, exact Count và semantics hiện tại; chưa thêm cursor hay search index.
Nếu deep-page workload/latency tăng ở dataset thực, đo lại cùng phân phối thực trước
khi chốt URL cursor hoặc contract indexable prefix/trigram. Không cam kết % tăng tốc HTTP.

Tái lập:

```sh
PLAN09_QUERY_REPORT=/tmp/09d-query-plans.json go test -count=1 -run '^TestPlan09QueryReport$' -v ./test/repository
```

Test opt-in sở hữu schema riêng, không seed/reset database ứng dụng. Search contract
tests kiểm tra SKU/name/category ID/price/status và literal SQL wildcard/injection;
repository/web regression đạt. Gate `make check`/build đã đạt trong lượt kiểm chứng ngày 06/11/2026.


</details>

<a id="09e"></a>

<details>
<summary>09E — Reference labels theo dữ liệu trang</summary>

## 09E — Reference labels theo dữ liệu trang

List/detail dùng `ReferenceLabels.ForIDs`, read projection riêng, chỉ lấy IDs hiện có
trong trang (tối đa 100), loại trùng rồi một query mỗi reference field. Brand nullable
không phát sinh query khi cả trang không có brand. Tags detail tiếp tục một query
JOIN theo product ID, không JOIN nhiều-nhiều vào list nên không nhân bản dòng.
Typed entity repositories và transaction ghi không đổi.

Giữ `ResourcePredicate(..., lookup=true)` trước query; dependency quyền giống full
options cũ. Product reader được xem category/brand labels phục vụ product read,
nhưng không được mở catalog category hay lookup phục vụ product create nếu thiếu
binding tương ứng. Label thiếu/ID không tồn tại giữ fallback cũ; FK nullable không
làm mất product. Không N+1 theo số dòng.

Không còn caller production của full CatalogOptions. API/keys cũ giữ compatibility
và invalidation cho binary cũ trong thời gian rollout; benchmark cache cũ vẫn đo
API legacy, không đại diện workload mới chỉ còn workspace cache.

## Evidence local 06/11/2026

[Before](09e-http-before.json) / [After](09e-http-after.json), cùng deterministic
fixture 1.000/10.000 categories + brands + products, mỗi product tham chiếu riêng;
10% brand NULL. Redis disabled, warmed PostgreSQL; production HTTP handler qua
httptest (không TCP), concurrency 1; 3 runs × 30 requests/case, đo pgx SQL và
runtime MemStats. Máy/toolchain như 09D, không race/load song song. 2 seeded products
ngoài generated rows; report Dataset là số generated reference rows.

Median của ba run tại 10.000 references:

| Case                        | p50 ms trước/sau | p95 ms trước/sau | Allocated bytes/request trước/sau | SQL/request trước/sau |
|-----------------------------|-----------------:|-----------------:|----------------------------------:|----------------------:|
| Product list 10 rows        |   25,274 / 2,268 |   28,036 / 3,129 |              12.325.830 / 617.847 |                 6 / 6 |
| Product list 100 rows       |   28,450 / 6,148 |   31,131 / 7,312 |            14.114.672 / 2.474.454 |                 6 / 6 |
| Product detail (brand NULL) |   12,126 / 1,081 |   13,237 / 1,652 |               4.965.930 / 372.268 |                 5 / 5 |

Ở 1.000 refs, list 10 rows sau thay đổi ~618.310 bytes/request; khi refs tăng 10 lần,
allocations vẫn ~617.847, thay vì tăng theo toàn resource. List exact Count vẫn phụ
thuộc kích thước products, phần label đã giới hạn. Đây không phải cam kết latency
production; process allocations gồm HTTP/session/view và pool goroutines.

Tái lập (đo riêng, không chạy race/load đồng thời):

```sh
PLAN09_HTTP_REPORT=/tmp/09e-http.json go test -count=1 -run '^TestPlan09HTTPReport$' -v ./test/web
```

Tests reference labels bao phủ deny trước DB, ID trùng/thiếu/NULL và giới hạn 100;
web test bảo vệ dependency lookup; query-budget 10/100 rows giữ query count hằng.
Fixture không có brand cần 5 SQL/request; có brand là 6. `make check` và build lưu
ở logs cùng phase. Không thay đổi UI hoặc schema ở 09E.


</details>

<a id="09f"></a>

<details>
<summary>09F — Outbox observer và vận hành dài hạn</summary>

## 09F — Outbox observer và vận hành dài hạn

## Runtime

Startup tạo DB-only `OutboxObserver` cả khi `DB_CACHE_ENABLED=false`. Observer có
context/timeout, một goroutine và Close cancel/join trước khi đóng DB pool. Không
query DB từ Prometheus Collect/HTTP request. Mỗi process poll độc lập; mặc định:

```dotenv
DB_CACHE_OUTBOX_OBSERVATION_INTERVAL=15s
DB_CACHE_OUTBOX_OBSERVATION_TIMEOUT=1s
```

Interval hợp lệ 100ms..10m; timeout >0..30s. Khi DB lỗi giữ observation thành công
trước đó, đánh dấu success=0 và tăng error counter; không ghi pending=0 giả.
Quan sát đầu tiên chạy ngay; sau đó đợi interval sau khi query kết thúc. Timeout
không đợi Redis vì observer hoàn toàn không dùng Redis.

Giữ metric names/auth `/metrics`:

- `catalog_desk_db_cache_outbox_pending`, `..._outbox_oldest_seconds`: observation
  DB gần nhất, không sum các process vì cùng database.
- Thêm `..._outbox_observation_success`, `..._outbox_last_success_timestamp_seconds`,
  `..._outbox_observation_errors_total` để nhận biết số đo lỗi/cũ.
- Cache tắt: ready=0/operations=0; chỉ alert readiness nếu deployment định bật cache.

Worker vẫn lấy tối đa 100 events bằng `FOR UPDATE SKIP LOCKED`, gom trùng resource
trong batch, Redis DEL thành công rồi chỉ DELETE các IDs đã lấy. Redis PING trước
transaction; mọi Redis call có timeout và worker batch có LoadTimeout (default 2s),
không giữ row locks qua outage vô hạn. Sửa cả đường rows.Scan/rows.Err để lỗi đọc
rows không bị ghi đè bởi rows.Close trước khi acknowledge.

Drain dùng `EXISTS` để biết còn event, kể cả row đang bị worker khác khóa; không exact
COUNT/min ở mỗi batch. Readiness vẫn chỉ mở sau khi DB xác nhận rỗng. Count/min độc
lập mặc định 15s thay vì từng batch/idle poll 1s. Metric có thể chậm tối đa interval
cộng query timeout; readiness không đợi cadence metrics này.

Không thêm compaction watermark, không đổi trigger thành một row/resource, không
xóa theo tuổi, không thay schema/index/migration. Binary cũ/worker cũ vẫn dùng cùng
schema và cùng quy tắc acknowledge theo IDs; compatibility giữ nguyên. TTL/Redis
outage không cho phép bỏ pending events.

## Số đo local 06/11/2026

[Raw report](09f-outbox-report.json): 12 samples, 1.000/10.000 events, cùng resource
hoặc trộn 8 resources, mỗi cấu hình 3 lượt, batch 100. Schema/Redis process riêng;
không race/load song song; startup lifecycle đã hoàn tất. DB Count/min có EXPLAIN
ANALYZE BUFFERS trong report. Máy/toolchain như 09D.

Median 3 runs:

| Events/distribution  | Observe ms | Drain ms | Batches | Redis invalidations | Median maximum transaction span ms |
|----------------------|-----------:|---------:|--------:|--------------------:|-----------------------------------:|
| 1.000 cùng resource  |      0,404 |   26,179 |      10 |                  10 |                              3,162 |
| 1.000 trộn 8         |      0,382 |   29,143 |      10 |                  80 |                              3,089 |
| 10.000 cùng resource |      0,835 |  256,519 |     100 |                 100 |                              3,754 |
| 10.000 trộn 8        |      1,189 |  306,313 |     100 |                 800 |                              3,533 |

Transaction span đo từ SELECT batch bắt đầu đến COMMIT kết thúc; là cận trên cho
thời gian giữ row locks, không phải đo lock acquisition riêng. Drain direct không
tính delay 100ms giữa batch của worker: 10.000 events cần thêm khoảng 9,9s scheduling
khi một worker, chưa tính writes mới/outage/contended DB. Vì vậy giữ batch 100/nhịp
100ms hiện tại, không tăng kích thước hoặc pool từ số đo local.

Report ghi `TableBytes` từng run: schema được dùng liên tiếp, DELETE ack thật tạo
MVCC churn/bloat, không TRUNCATE/cleanup để làm đẹp số đo. Median relation bytes
10.000 same-resource ~1,98 MB, mixed-eight ~4,37 MB; không lấy các giá trị này làm
bytes/event production vì có tuple/index/page bloat từ các lượt trước.

Chưa thêm index Count/min: sequential scan ~1ms ở 10.000 live rows, query đã tách
khỏi drain. Cần đo lại ở backlog/table bloat lớn hơn và distribution thực trước khi
chọn index hoặc cadence khác.

Tái lập riêng:

```sh
PLAN09_OUTBOX_REPORT=/tmp/09f-outbox.json go test -count=1 -run '^TestPlan09OutboxReport$' -v ./test/cache
```

## Runbook disabled → re-enable / Redis recovery

1. Khi tắt cache, giữ triggers/outbox và observer; theo dõi pending, oldest, timestamp,
   success, table size và tốc độ ghi. SQL kiểm tra thủ công khi cần:

   ```sql
   SELECT count(*), min(created_at) FROM cache_invalidation_outbox;
   SELECT pg_total_relation_size('cache_invalidation_outbox');
   ```

2. Trước bật lại hoặc sau DB restore/reset: phối hợp các instances, xoay chung
   `DB_CACHE_KEY_PREFIX` sang namespace riêng environment/database mới như Plan 08.
   Không flush shared Redis và không DELETE pending events. Retire keys cũ theo
   retention/TTL; binary rollback không đảo ngược SQL.
3. Đảm bảo Redis riêng có thể truy cập, bật cache/restart bằng `make run` (hoặc binary
   vừa build theo deploy runbook). Start gate giữ reads ở bounded DB fallback trong
   khi drain backlog. Observer vẫn hoạt động nếu Redis chưa phục hồi.
4. Kiểm tra success=1/timestamp mới, pending/oldest giảm và ready=1 sau drain. Sau đó
   mới kỳ vọng hit/load ratio. Pending metric có cadence 15s; readiness chính xác theo
   emptiness check nên có thể về 1 trước gauge pending cập nhật.
5. Nếu Redis chưa lên, giữ cache fallback và pending bền vững; kiểm tra connection/
   credentials/network bằng kênh vận hành riêng. Không bypass gate để ép warm hits.
   Nếu DB fallback bị giới hạn capacity, API trả 503 theo contract hiện có.

Chưa đặt ngưỡng production cố định: đo arrival rate, drain rate thực có scheduling,
size/bloat và stale tolerance nghiệp vụ. Đề xuất alert khi arrival > drain sustained,
oldest vượt tolerance đã duyệt hoặc thời gian catch-up `pending/(drain-arrival)` vượt
maintenance budget; timestamp vượt 2×interval+timeout hoặc success=0 cần kiểm tra
observer/DB trước khi tin pending=0. Các công thức là cơ sở sizing, không phải
threshold production đã được phê duyệt.

## Acceptance

Tests chứng minh cache tắt vẫn thấy pending/oldest qua authenticated metrics mà
scrape không query DB; observer không consume event; timeout/recovery/Close hoạt động.
Tracer barrier giữ batch đã lấy trong worker 1, worker 2 xử lý phần chưa bị khóa;
mutation tạo sau snapshot worker 1 vẫn còn sau ack worker 1, rồi được worker 2 drain.
Giữ coverage outage không mất event, startup gate, rollback/truncate, stale fill,
capacity và shutdown. Race ×3/full-suite gate lưu ở log final cùng phase.


</details>
