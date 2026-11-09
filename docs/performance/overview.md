# Hiệu năng — tổng quan

Đo trước khi tối ưu. SQL count không thay latency; allocations không phải RSS.
Benchmark local giữ theo ngày ghi nhận, không là SLO hoặc kết quả staging/production.

<a id="principles"></a>

## Nguyên tắc chính

- Giữ modular monolith, typed SQL, transaction boundaries và permission gates.
- Giới hạn dữ liệu theo trang; lookup/labels không tải toàn bộ resource.
- Redis có timeout/bounded DB fallback; session/mutation vẫn kiểm tra DB.
- Pool limits tính theo process; đo tổng app/PostgreSQL/Redis trước khi tăng tài nguyên.

<a id="plan09"></a>

## Kết quả đáng chú ý

Plan 09 hoàn tất local ngày 06/11/2026: cache lifecycle, inventory pagination,
bounded lookup, empty-search SQL, reference labels và outbox observer.
Tại 10.000 reference rows, product list 10 rows giữ 6 SQL/request nhưng handler p50
25,274 → 2,268 ms, allocations khoảng 12,33 → 0,62 MB/request.
Đây là fixture local qua httptest, không phải load test production.

[Evidence, contracts và lệnh tái lập Plan 09](plan-09/README.md).
Authorization benchmark 06G là baseline trước permission-only; không áp số đó cho code sau migration 0007.

## Báo cáo chi tiết — mở khi cần


<details>
<summary>Server benchmark — lịch sử local 28/10/2026</summary>

## Server benchmark — lịch sử local 28/10/2026

### Kết quả kiểm tra và phạm vi đo

Microbenchmark login, cùng HTML/fixture không dùng DB, Go 1.26 trên máy local i7-12700, 2 lượt; logger mới dùng output
discard để tách chi phí transport log:

| Chỉ số     | Trước refactor  | Sau refactor    |
|------------|-----------------|-----------------|
| mean ns/op | 238.663–318.535 | 230.148–230.978 |
| p50 ns     | 184.563–263.338 | 180.255–181.885 |
| p95 ns     | 515.195–686.361 | 484.340–491.031 |
| bytes/op   | 132.649–132.874 | 133.956–134.061 |
| allocs/op  | 2.097–2.098     | 2.112–2.113     |

Các số dùng dấu chấm để phân cách hàng nghìn. Có thêm khoảng 1,2–1,4 KB và 14–16 allocations/request cho context/request
ID/logging. Biến động local/GC/cache/CPU không cho phép kết luận package refactor làm ứng dụng nhanh hơn; benchmark
không đo stdout I/O, browser hoặc tải DB đồng thời.

Benchmark refresh ngày 28/10/2026 trên checkout hiện tại, cùng máy i7-12700 và Go 1.26, chạy
`go test ./test/web -run '^$' -bench '^BenchmarkLogin$' -benchmem -benchtime=2s -count=5`:

| Chỉ số     | Trung bình 5 lượt | Khoảng giữa các lượt |
|------------|------------------:|---------------------:|
| mean ns/op |           216.992 |      214.616–221.489 |
| p50 ns     |           172.647 |      170.246–176.536 |
| p95 ns     |           450.820 |      445.640–460.044 |
| bytes/op   |           134.040 |      133.985–134.078 |
| allocs/op  |             2.113 |          2.112–2.113 |

Benchmark riêng cho password hashing (PBKDF2 so với
Argon2id): [Password benchmark](#password).

#### Ý nghĩa các chỉ số

Trong bảng, dấu chấm phân cách hàng nghìn, không phải dấu thập phân: `216.992 ns/op` nghĩa là **216,992 ns/op**,
tương đương khoảng **217 microsecond (0,217 millisecond) cho một request**. `op` là một lần gọi handler
`GET /login` trong benchmark.

- **mean / ns/op** là thời gian trung bình mỗi request trong cả lượt benchmark. Kết quả hiện tại trung bình 5 lượt
  là **216.992 ns**; các lượt dao động từ **214.616 đến 221.489 ns**.
- **p50** là median: một nửa request được đo nhanh hơn hoặc bằng mức này, một nửa chậm hơn. **172.647 ns** mô tả
  request điển hình tốt hơn mean khi có một số request chậm kéo trung bình lên.
- **p95** là ngưỡng mà khoảng 95% request trong lượt đo hoàn thành tại hoặc dưới ngưỡng đó; khoảng 5% còn lại chậm
  hơn. Mức **450.820 ns** cho thấy phần đuôi chậm cao hơn median; đây là latency trong microbenchmark trên máy local,
  không phải cam kết p95 khi chạy production.
- **B/op** là số byte Go cấp phát trung bình cho một request: **134.040 byte**, xấp xỉ **131 KiB**. Đây là lượng
  allocation trong lúc xử lý request, không phải kích thước HTML trả về hay RAM giữ lại vĩnh viễn.
- **allocs/op** là số lần cấp phát object/buffer trung bình: khoảng **2.113 lần mỗi request**. Đây không phải số
  object còn sống sau request; garbage collector có thể thu hồi các allocation không còn được tham chiếu.

Mean, p50 và p95 được tính riêng cho từng lượt rồi hiển thị trung bình/khoảng giữa 5 lượt. Vì vậy, đây là thống kê
microbenchmark lặp lại, không phải phép đo phân phối latency của hàng triệu request trong production.

Đây là `GET /login` HTML public, không kết nối DB; nó không đo password hashing, throttle, tạo session hay
`POST /login`.
So với lượt “sau refactor” lịch sử trong bảng trên, trung bình lượt này thấp hơn khoảng 5,7%, nhưng độ nhiễu local
và khác thời điểm chạy khiến không thể quy mức chênh lệch đó cho Plan 05. Query tracer cho luồng sign-in hiện ghi
10 query; số truy vấn không phải latency đo được.

Request Products được đo thêm bằng pgx tracer trên schema test: **6 query**, pool max 10, connection in-use sau response
0, không có pool wait trong fixture một request. Cùng test tracer đã được chạy trên snapshot HEAD trước refactor và
source mới, đều trả cùng số liệu trên; không có SQL nghiệp vụ mới. Đây không phải kết quả load test production.

Chạy lại:

```sh
make check build
go test ./test/web -run TestProductsRequestQueryBudget -v -count=1
go test ./test/web -run '^$' -bench BenchmarkLogin -benchmem -count=2
```



</details>

<details>
<summary>Password benchmark — Argon2id</summary>

## Password benchmark — Argon2id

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



</details>

<details>
<summary>Authorization benchmark — 06G</summary>

## Authorization benchmark — 06G

> Baseline lịch sử trước permission-only; không phải số đo sau migration 0007 hay SLO production.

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



</details>
