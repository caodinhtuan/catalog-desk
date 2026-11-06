# Performance — nguyên tắc và benchmark

- [Plan 09 — local evidence 06/11/2026](#plan09)
- [Nguyên tắc tối ưu Go web](#principles)
- [Password benchmark](#password)
- [Authorization benchmark 06G](#authorization)

Overview 30/10/2026 không chạy lại benchmarks. Config pool/cache/hash là defaults hiện tại, chưa phải kết quả sizing
production.
Pool PostgreSQL/Redis tính theo process; Argon2id allocations tăng theo concurrent hashes, login hiện chưa có global
semaphore.
Benchmark resolver warm có thể giảm latency mà không giảm app CPU; cần đo cả PostgreSQL/Redis/app trước khi kết luận tối
ưu tài nguyên.

Permission-only/migration 0007 đã bỏ row ACL queries. Các số đo 06G bên dưới thuộc baseline cũ, chưa đo lại sau thay đổi
này.

Số đo local có phạm vi riêng theo report. Benchmark HTTP 06G được đo trước refactor permission index;
không coi số đo này là kết quả HTTP sau refactor hoặc SLO production.
Query-budget hiện tại giữ products ở 5 queries khi brand NULL toàn trang, 6 khi có category/brand;
count không tăng theo 10/100 rows. Các mô tả all/own ở evidence lịch sử không còn là contract.
Lookup index và microbenchmark mới nằm trong [RBAC design](../rbac/design.md#model).
Cache runtime/runbook tại [06F](../plans/dynamic_rbac/implementation.md#06f); staging gates
tại [deployment](../deployment/ci_cd.md#readiness).

<a id="plan09"></a>

## Plan 09 — local evidence 06/11/2026

[Plan/checklist](../plans/performance/plan-09-performance-optimization.md) triển khai
cache lifecycle harness, inventory pagination, bounded server lookups, empty-search
queries, labels theo IDs trang và outbox observer kể cả cache tắt.

- [09A cache lifecycle](plan-09/09a-cache-lifecycle.md),
  [09B inventory pagination](plan-09/09b-inventory-pagination.md),
  [09C lookup permission/contract](plan-09/09c-lookup-contract.md).
- [09D query plans](plan-09/09d-search-contract.md): 162 samples trên DB disposable,
  empty Count tại 10.002 products median 4,823 → 0,594 ms; giữ search semantics,
  exact Count, OFFSET, không thêm index/extension khi chưa đủ evidence.
- [09E labels/HTTP allocations](plan-09/09e-reference-labels.md): 10.000 refs, list
  10 rows vẫn 6 SQL, handler p50 25,274 → 2,268 ms, allocations ~12,33 → 0,62 MB/request.
- [09F observer/runbook](plan-09/09f-outbox-operations.md): DB observation tách khỏi
  drain; metrics hiện khi cache disabled, timeout/Close rõ ràng; batch 100 giữ nguyên.

Raw JSON/EXPLAIN và lệnh tái lập nằm cùng các báo cáo. Số đo local đơn tiến trình,
không race/load đồng thời, không là SLO production. Chrome dùng production handler
vừa compile và fixtures/schema/profile riêng, desktop/mobile viewport emulation.
Redis business cache ở luồng production nay chủ yếu workspace; full-options keys/API
legacy vẫn invalidated để hỗ trợ binary cũ, benchmark cache Plan 08 đo workload cũ.

<a id="principles"></a>

## Kiến trúc Go web ưu tiên tốc độ và tài nguyên

Với Catalog Desk hoặc một web quản trị mới có quy mô tương tự, lựa chọn khởi đầu đề xuất là **modular monolith**: một
ứng dụng Go, chia module theo nghiệp vụ, một PostgreSQL và frontend
render tại server. Đây là đề xuất cho bối cảnh hiện tại, không phải kiến trúc nhanh nhất cho mọi hệ thống.
Chưa có benchmark tải production cho repo này nên chưa thể khẳng định latency, throughput hay RAM cụ thể.

### Luồng xử lý đề xuất

```mermaid
flowchart LR
    Browser[Browser] --> HTTP[Router / middleware]
    HTTP --> Handler[Handler: HTTP input/output]
    Handler --> Service[Service: nghiệp vụ / transaction]
    Service --> Repository[Repository: SQL]
    Repository --> PostgreSQL[(PostgreSQL)]
    Handler --> View[View model / HTML components]
    View --> Browser
```

Với màn hình chỉ đọc đơn giản, handler có thể gọi repository trực tiếp. Thêm service khi có nghiệp vụ,
phân quyền trong transaction, hoặc nhiều thay đổi cần commit/rollback cùng nhau. Không cần thêm một lớp
chỉ để chuyển tiếp lời gọi; các lớp phân chia trách nhiệm để dễ kiểm tra, không tự làm ứng dụng nhanh hơn.

Cấu trúc tham khảo cho dự án phát triển lớn hơn:

```text
cmd/web/main.go          # Khởi tạo config, DB, server, shutdown
internal/platform/       # Hạ tầng dùng chung: DB, log, cấu hình
internal/security/       # Password hash và policy primitives
internal/catalog/        # Handler, service, repository của danh mục
internal/orders/         # Nghiệp vụ đơn hàng và transaction
internal/inventory/      # Kho và stock movements
internal/web/            # Router, middleware, render, shared components
frontend/                # CSS và JavaScript nguồn
migrations/              # SQL migrations được đánh phiên bản
```

Đây là hướng tổ chức cho dự án mới/mở rộng. Repo hiện tại đã nhóm HTTP boundary và use case theo feature trong
`internal/modules` (`identity`, `catalog`, `orders`, `inventory`); `internal/repository` tiếp tục sở hữu các bảng dùng
chung. Thay đổi này cải thiện ownership và khả năng lần theo request, chưa phải benchmark hiệu năng.

### Những điểm ưu tiên tối ưu

| Ưu tiên        | Cách thực hiện                                                                  | Cách kiểm tra                                  |
|----------------|---------------------------------------------------------------------------------|------------------------------------------------|
| SQL            | Index theo query thực tế; tránh N+1; chỉ lấy cột cần thiết; phân trang          | Query plans và slow-query logs                 |
| DB connections | Dùng chung `sql.DB`; đặt giới hạn phù hợp tổng số instance và DB capacity       | `DB.Stats()`, thời gian chờ connection, tải DB |
| Request        | Context timeout, giới hạn body, đóng rows, transaction ngắn                     | Latency p50/p95/p99, timeout/error rate        |
| Concurrency    | Giới hạn worker cho công việc nặng; tránh tạo goroutine không giới hạn          | CPU, goroutine count, contention, DB waits     |
| Frontend       | HTML tại server, component dùng lại, CSS/JS nhỏ, tải dữ liệu đủ dùng            | TTFB, dung lượng tải, thời gian tương tác      |
| Bộ nhớ         | Đo allocations; tránh giữ slice/cache lớn không giới hạn                        | Heap/CPU profiles, GC, RSS dưới tải            |
| Cache          | Thêm cho dữ liệu đọc nhiều khi đã đo được lợi ích; xác định TTL và invalidation | Hit rate, latency, correctness sau cập nhật    |

`sql.DB` đã cung cấp connection pool và an toàn cho nhiều goroutine sử dụng chung.
Không mở pool mới cho mỗi request. Pool quá lớn có thể làm DB quá tải; quá nhỏ làm request chờ.
Tham khảo [hướng dẫn connection pool chính thức của Go](https://go.dev/doc/database/manage-connections).

Dùng profiling để tìm hàm tốn CPU, bộ nhớ và tracing để xác định phần gây latency.
Go cung cấp pprof, tracing và runtime diagnostics; xem [Go Diagnostics](https://go.dev/doc/diagnostics).
Endpoint chẩn đoán cần nằm trên giao diện nội bộ có kiểm soát truy cập.

### Lựa chọn công nghệ khi bắt đầu

- HTTP: `net/http` là lựa chọn mặc định phù hợp repo này. Router riêng giúp nhìn rõ route và quyền;
  chỉ thêm router/framework khi cần tính năng cụ thể. Xem [net/http](https://pkg.go.dev/net/http).
- DB: PostgreSQL với `database/sql` + driver pgx; SQL rõ ràng để kiểm soát query. Có thể thêm sqlc
  nếu cần sinh mã typed từ SQL, sau khi cân nhắc workflow của nhóm.
- UI: Go templates + Tailwind + JavaScript cho tương tác như autocomplete. Chọn SPA nếu yêu cầu
  tương tác phía client đủ phức tạp; đo thêm chi phí bundle, API round trips và vận hành.
- Cache/queue: thêm khi có nhu cầu đã xác nhận, ví dụ job nền lâu, nhiều lần đọc cùng dữ liệu hoặc
  công việc cần retry. Đặt giới hạn và theo dõi tải trước khi tăng concurrency.
- Microservices: cân nhắc khi có ranh giới nghiệp vụ, đội ngũ và nhu cầu scale/deploy độc lập rõ ràng.
  Việc tách process mang thêm network calls và vận hành; không tự đảm bảo tốc độ tốt hơn.

### Quy trình chọn hướng tối ưu

1. Chọn tác vụ tiêu biểu: danh sách sản phẩm, mở form, xác nhận đơn, cập nhật kho.
2. Đặt mục tiêu latency và tải đồng thời theo nhu cầu thực tế; chuẩn bị dữ liệu có quy mô đại diện.
3. Benchmark/load test bằng dữ liệu test, đo HTTP, SQL, pool, CPU và RAM cùng lúc.
4. Sửa bottleneck lớn nhất, chạy lại cùng kịch bản và so sánh.
5. Chỉ thêm cache, job queue hoặc tách service khi kết quả đo và nhu cầu vận hành hỗ trợ quyết định đó.

Trong repo hiện tại, nên ưu tiên giảm truy vấn lấy toàn bộ options khi dữ liệu lớn, bổ sung tìm kiếm
phía server có giới hạn cho autocomplete, và đo các query dashboard/list trước. Autocomplete hiện lọc
options đã render trong browser; nó cải thiện thao tác chọn, chưa giảm lượng dữ liệu tải từ database.

### Cấu trúc web hiện đã áp dụng trong repo

`internal/server` là composition root. `internal/modules/identity`, `catalog`, `orders` và `inventory` sở hữu
routes/controllers theo feature; `internal/web` giữ middleware, shared HTTP/view helpers, workspace và embedded views.
Các nhóm dùng chung một `*sql.DB`, không mở pool theo controller/request.

Đây là thay đổi tổ chức và khả năng kiểm tra code; chưa có benchmark để khẳng định tốc độ được cải thiện. Typed SQL
repositories và transaction boundaries giữ nguyên. Xem [cấu trúc MVC](../architecture/README.md#modules)
và [request trace](../architecture/request-lifecycle.md#request-trace).

<a id="password"></a>

## Argon2id: benchmark password và chi phí tài nguyên

Ngày đo: 28/10/2026. Linux amd64, Intel i7-12700, Go 1.26.0, golang.org/x/crypto v0.58.0.

Password mới dùng Argon2id v19 với **m=19456 KiB (19 MiB), t=2, p=1**, salt ngẫu nhiên 16 byte, key 32 byte.
Cấu hình đạt mức tối thiểu Argon2id
của [OWASP](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html),
và có latency/allocation thấp nhất trong ba cấu hình Argon2id được thử ở đây. Đây là lựa chọn khởi đầu cho mục tiêu
latency và RAM của project, chưa chứng minh là cấu hình tối ưu trên mọi máy hoặc mọi mức tải.
Implementation dùng [argon2.IDKey của Go x/crypto](https://pkg.go.dev/golang.org/x/crypto/argon2).

### Kết quả

Chạy 3 lượt, mỗi benchmark tối thiểu 1 giây; cùng password, salt 16 byte và key 32 byte cho các KDF.
Các phép đo chạy tuần tự, không bật race detector, không có DB/HTTP.

| Benchmark                        | ms/op của 3 lượt           |                  B/op | allocs/op |
|----------------------------------|----------------------------|----------------------:|----------:|
| PBKDF2 SHA256, 600.000 vòng      | 73,897 / 73,819 / 74,213   |               796–803 |        11 |
| Argon2id 19 MiB, t=2, p=1        | 16,919 / 17,311 / 18,348   | 19.925.095–19.925.182 |        23 |
| Argon2id 32 MiB, t=2, p=1        | 31,123 / 30,640 / 31,414   | 33.556.579–33.556.592 |        23 |
| Argon2id 64 MiB, t=3, p=1        | 102,330 / 94,316 / 102,811 | 67.111.313–67.111.371 |        31 |
| CheckPassword, Argon2id mặc định | 17,834 / 17,308 / 17,124   | 19.930.717–19.930.734 |        36 |

Trong bảng: dấu phẩy là thập phân, dấu chấm phân cách hàng nghìn. `ms/op` là thời gian trung bình mỗi lần hash/verify
trong một lượt; không phải p50 hay p95. `B/op` là tổng byte Go cấp phát mỗi lần; `allocs/op` là số lần cấp phát.
Verify bao gồm parse hash, decode salt/key và so sánh constant time. KDF benchmarks chỉ đo phần dẫn xuất key.

Trung bình Argon2id 19 MiB khoảng **17,53 ms**, PBKDF2 khoảng **73,98 ms**: Argon2id giảm khoảng **76,3%** thời gian
KDF trên máy này (khoảng 4,2 lần nhanh hơn), nhưng cấp phát tăng từ khoảng 0,8 KiB lên 19 MiB mỗi lần.
Cấu hình và thuật toán khác nhau nên tốc độ này không biểu thị hai phương án có sức chống dò password tương đương.

### Áp dụng cho resource budget

- `m` là dung lượng bộ nhớ Argon2 sử dụng; `t` là số lần xử lý qua bộ nhớ; `p` là số lane song song.
- Với cấu hình hiện tại, 10 phép hash thực sự đang chạy đồng thời cần khoảng **190 MiB** riêng cho vùng nhớ Argon2;
  50 phép cần khoảng **950 MiB**, chưa gồm DB, HTTP, runtime và bộ nhớ chưa được GC thu hồi.
- `B/op` không phải RSS, peak heap hay RAM giữ lại sau request. Benchmark này chưa đo peak RSS, CPU utilization,
  p95 dưới tải đồng thời hoặc throughput của POST /login.
- Throttle email/IP hiện có giảm số lần hash do login liên tiếp từ cùng nguồn. Nó không giới hạn tổng hash đồng thời
  từ nhiều IP. Khi có mục tiêu tải/deployment cụ thể, cần đo load test và quyết định giới hạn hash đồng thời theo RAM.
- Hash password chỉ chạy khi đăng nhập/tạo/đổi mật khẩu. Request đã có session không hash lại password.

### Hash đã lưu và validation

Hash mới có định dạng PHC: `$argon2id$v=19$m=19456,t=2,p=1$<base64-salt>$<base64-key>`.
Hash PBKDF2 đã lưu vẫn đăng nhập được; tạo/đổi password sẽ ghi Argon2id. Không sửa trực tiếp database hoặc reset data,
và chưa tự động nâng hash PBKDF2 khi login. Mức RAM 19–64 MiB, t=2–4, p=1–4 và version/length/encoding được kiểm tra
trước khi chạy KDF để tránh hash hỏng yêu cầu tài nguyên không giới hạn. Password được giới hạn 1024 byte.

### Chạy lại

```sh
go test ./test/security -run '^$' -bench BenchmarkPassword -benchmem -benchtime=1s -count=3
make check build
```

Source: `internal/security/password.go`, tests/benchmarks: `test/security/password*_test.go`.

<a id="authorization"></a>

## Plan 06G — Local benchmark và production readiness

> Baseline này được đo trước refactor model/index tại [docs/rbac](../rbac/design.md#model); không dùng làm số đo HTTP
> sau refactor.

Cập nhật: 2026-10-30. **Local benchmark/automated evidence đã có; staging và production gates còn mở.**

### Kết quả chính

Redis warm cải thiện median p95 của resolver khoảng **30% với 1 role**, **42% với 8 roles**. Với HTTP products, p95 giảm
khoảng **8% / 19%** tương ứng trong ba lần chạy local. Khoảng dao động của HTTP 1 role còn chồng nhau, nên chưa đủ chứng
minh lợi ích ổn định cho cấu hình ít quyền. Cold/miss chậm hơn DB-only và thêm một query.

App CPU của resolver warm tăng trong số đo này dù latency giảm; lượng allocated bytes giảm nhẹ. Chưa đo CPU PostgreSQL,
nên không kết luận Redis tối ưu tổng tài nguyên hệ thống. Không thay đổi runtime/pool/TTL chỉ dựa trên kết quả local.

### Cách đo và dữ liệu

- Source: [performance_report_test.go](../../test/authorization/performance_report_test.go); command
  `make benchmark-authz`.
- [JSON đầy đủ: 3 runs, mọi metric và median](authorization-benchmark.json). Artifact ghi base commit
  và SHA256 của harness; harness là thay đổi chưa commit khi đo.
- Go 1.26.0, linux/amd64, 20 logical CPUs, GOMAXPROCS=20. PostgreSQL và Redis trên host, cùng máy benchmark.
- Mỗi run dùng schema PostgreSQL cô lập và Redis subprocess riêng. Không reset DB ứng dụng hoặc flush Redis host.
  Fixture có 180 products active, page_size=10; một account với 1 hoặc 8 roles, mỗi role cấp các canonical actions trong
  binding catalog với scope all; mode granular.
- 24 workloads/run; mỗi workload 300 samples, riêng cold 100 samples. Tổng 19.200 measured operations qua 3 runs, chưa
  tính warmup.
- Mỗi workload có 10 warmup requests tuần tự; khi chuyển sang concurrency 4, những connection bổ sung của DB/HTTP có thể
  được mở trong đầu workload, ảnh hưởng tail. Đây chưa phải steady-state staging load. SQL pool tối đa 10 connections;
  Redis config theo helper test (timeout 200ms), các giới hạn khác theo default. Đo không bật race detector.
- Resolver: session → authorization user. HTTP: TCP loopback qua net/http thật, cookie session, GET
  /products?page_size=10, drain response body. HTTP client và server ở cùng Go test process; không có TLS/reverse
  proxy/browser/JavaScript.
- `db-only`: query đầy đủ session/grants từ DB. `redis-warm`: snapshot/pool warm. `redis-miss`: DEL đúng key trong Redis
  test trước sample, giữ pool warm. `redis-cold`: key miss và Redis client/pool mới cho từng sample; PostgreSQL/Redis
  server vẫn warm. Không phải cold OS/disk/database.
- Concurrency 1 cho cả 4 modes; thêm concurrency 4 cho DB-only/warm. Đây là closed-loop load cục bộ, không phải số user
  tối đa hoặc sustained production capacity.
- Bảng là median của metric qua 3 runs, không phải gộp tất cả samples để tính percentile chung. Min/max p95 trong JSON
  cho biết dao động theo run.

### Latency và query count — concurrency 1

#### Authorization resolver

| Roles | Mode       | p50 ms | p95 ms | p95 min–max ms | Queries/request |
|-------|------------|-------:|-------:|---------------:|----------------:|
| 1     | db-only    |  0.293 |  0.583 |    0.570–0.639 |               1 |
| 1     | redis-cold |  0.886 |  1.458 |    1.439–1.580 |               2 |
| 1     | redis-miss |  0.647 |  1.185 |    1.147–1.326 |               2 |
| 1     | redis-warm |  0.203 |  0.407 |    0.337–0.416 |               1 |
| 8     | db-only    |  1.043 |  1.732 |    1.457–1.853 |               1 |
| 8     | redis-cold |  2.234 |  3.535 |    3.517–3.668 |               2 |
| 8     | redis-miss |  2.051 |  3.187 |    2.488–3.292 |               2 |
| 8     | redis-warm |  0.632 |  1.007 |    0.986–1.024 |               1 |

#### HTTP products

| Roles | Mode       | p50 ms | p95 ms | p95 min–max ms | Queries/request |
|-------|------------|-------:|-------:|---------------:|----------------:|
| 1     | db-only    |  1.874 |  2.987 |    2.659–3.111 |               6 |
| 1     | redis-cold |  2.589 |  4.017 |    3.875–4.212 |               7 |
| 1     | redis-miss |  2.331 |  3.582 |    3.116–3.958 |               7 |
| 1     | redis-warm |  1.738 |  2.754 |    2.711–3.132 |               6 |
| 8     | db-only    |  2.816 |  4.322 |    3.981–4.322 |               6 |
| 8     | redis-cold |  3.977 |  6.058 |    5.701–6.252 |               7 |
| 8     | redis-miss |  3.953 |  5.755 |    5.669–6.061 |               7 |
| 8     | redis-warm |  2.188 |  3.488 |    3.379–3.537 |               6 |

### CPU, allocations và concurrency

| Roles | Surface       | Mode       | App CPU µs/request | Allocated KiB/request | Allocations/request |
|-------|---------------|------------|-------------------:|----------------------:|--------------------:|
| 1     | resolver      | db-only    |                231 |                  59.1 |                 602 |
| 1     | resolver      | redis-warm |                279 |                  53.6 |                 679 |
| 1     | http-products | db-only    |               2491 |                 622.5 |               12632 |
| 1     | http-products | redis-warm |               2411 |                 605.5 |               12704 |
| 8     | resolver      | db-only    |                717 |                 201.8 |                2258 |
| 8     | resolver      | redis-warm |                825 |                 201.1 |                2337 |
| 8     | http-products | db-only    |               3039 |                 787.2 |               14290 |
| 8     | http-products | redis-warm |               2993 |                 754.2 |               14364 |

CPU là user+system CPU của Go test process, gồm app, HTTP client, tracing và harness. Allocated bytes là lượng cấp phát
tích lũy, không phải RAM giữ lại. Resolver warm có thêm decode/validation ở app, nên giảm thời gian đợi DB không đồng
nghĩa giảm app CPU.

| Roles | HTTP mode  | Concurrency | p95 ms | Requests/s |
|-------|------------|------------:|-------:|-----------:|
| 1     | db-only    |           1 |  2.987 |        480 |
| 1     | db-only    |           4 |  3.553 |       1423 |
| 1     | redis-warm |           1 |  2.754 |        528 |
| 1     | redis-warm |           4 |  3.372 |       1494 |
| 8     | db-only    |           1 |  4.322 |        334 |
| 8     | db-only    |           4 |  4.901 |       1057 |
| 8     | redis-warm |           1 |  3.488 |        411 |
| 8     | redis-warm |           4 |  4.076 |       1258 |

App RSS snapshot dao động **25.3–36.3 MiB**; peak RSS và từng sample có trong JSON. Các workloads chạy nối tiếp trong
cùng process, Go có thể giữ heap từ workload trước: không so RSS giữa hai rows để suy ra memory overhead riêng của
cache. CPU/allocations/throughput cold/miss gồm chi phí preparation/DEL/client lifecycle trong harness; request latency
và Redis operation latency không gồm bước DEL chuẩn bị.

### Redis và revoke

| Roles | Snapshot bytes/read | Warm resolver Redis p95 ms | Warm HTTP Redis p95 ms |
|-------|--------------------:|---------------------------:|-----------------------:|
| 1     |               10688 |                      0.060 |                  0.084 |
| 8     |               33433 |                      0.088 |                  0.111 |

Redis bytes là payload snapshot, chưa gồm RESP/TLS overhead. Cold/miss ghi một snapshot/request; warm không fill. Redis
CPU lấy delta INFO cpu, memory lấy INFO used_memory của cả Redis test process; số liệu raw trong JSON. Idle housekeeping
có thể làm DB-only row có một delta Redis CPU nhỏ. Redis memory gồm base server, connections và keys của các workload
trước, không phải footprint mỗi user.

**0 request được allow sau commit revoke** ở cả 3 runs × 2 role profiles × 2 resolver instances. Request denial đầu tiên
được quan sát trong tối đa **4.919 ms** sau commit. Hai probes chạy nối tiếp: đây là thời gian hoàn tất probe, không
phải chứng minh có cửa sổ stale permission tương ứng. Hai resolver instances vẫn nằm cùng process; multi-process staging
còn cần rehearsal.

### Ý nghĩa các chỉ số

| Chỉ số                    | Cách đọc                                                                                                                         |
|---------------------------|----------------------------------------------------------------------------------------------------------------------------------|
| p50                       | 50% request hoàn tất trong thời gian này; mô tả mức thường gặp.                                                                  |
| p95                       | 95% request không chậm hơn mức này; phản ánh phần đuôi chậm. p95 3.488 ms nghĩa là khoảng 95% samples trong run đó ≤ 3.488 ms.   |
| p99                       | 99% request không chậm hơn mức này; có trong JSON. Với 300 samples, tail estimate còn ít samples.                                |
| Queries/request           | Số SQL thực sự được pgx tracer ghi nhận chia số samples. Redis warm thay query nặng bằng query nhỏ, không giảm tổng query count. |
| Requests/s                | Samples chia tổng wall time của workload. Phụ thuộc concurrency và overhead harness; không là production SLO.                    |
| App CPU µs/request        | Tổng CPU process / samples, gồm cả HTTP client khi đo HTTP; không gồm PostgreSQL/Redis process.                                  |
| Allocated KiB/request     | Tổng heap allocation trong cửa sổ đo / samples / 1024; thấp hơn thường giảm áp lực GC.                                           |
| RSS / peak RSS            | Bộ nhớ resident hiện tại / high-water mark process trên Linux, không phải bytes được cấp phát mỗi request.                       |
| Redis p95                 | Percentile thời gian GETRANGE/SET qua adapter; không gồm SQL và decode projection.                                               |
| SnapshotLoads / CacheHits | Workload miss/cold phải load từng sample; warm phải hit từng sample. Harness kiểm tra các điều kiện này.                         |

### Tái lập

```sh
make benchmark-authz
make benchmark-authz AUTHZ_BENCH_SAMPLES=1000 AUTHZ_BENCH_REPORT=/tmp/catalog-authz-1000.json
make check build
```

Benchmark là opt-in; explicit benchmark thiếu TEST_DATABASE_URL hoặc redis-server sẽ fail, không âm thầm skip.
`make check` chạy correctness/race tests, không chạy load benchmark. Để so sánh release, giữ
dataset/config/toolchain/máy/concurrency và load pattern giống nhau; lặp tối thiểu ba lần.

### Acceptance và staging gates

Local evidence nằm trong [gate matrix](../deployment/ci_cd.md#readiness). Không có staging host/domain/deploy
credentials hoặc
pipeline được cấu hình trong checkout hiện tại; lượt này không deploy, restore hoặc đổi grants/owners trên DB ứng dụng.

Các bước còn phải có evidence trước production: ownership mapping thật, browser/SPA desktop/mobile, sustained
load/open-loop và Redis outage trên nhiều process, PostgreSQL CPU/I/O/locks/query plans, backup/restore + cache_epoch
rotation, binary rollback và last-admin checks. Quy trình cụ
thể: [staging rehearsal](../deployment/ci_cd.md#staging-rehearsal)
và [Plan 07](../plans/data_migration_cicd/plan-07-data-migration-cicd.md).

Khuyến nghị từ số đo local: giữ Redis optional; dùng warm hit/latency/miss-rate làm dữ liệu quyết định. Chưa có bằng
chứng để thêm cache business rows, tăng pool hoặc đổi resolver chỉ nhằm giảm query count.
