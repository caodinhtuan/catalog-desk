# Plan 08 — Redis cache cho các truy vấn DB lặp lại

Ngày lập: 05/11/2026. **Trạng thái: 08A–08C đã triển khai; 08D đã xác minh local, còn rollout staging/production.**

## 1. Mục tiêu và hiện trạng

Giảm số lần query và thời gian mượn connection PostgreSQL cho các dữ liệu đọc thường xuyên.
PostgreSQL vẫn là nguồn dữ liệu chính; Redis lưu kết quả đọc có thể tái tạo.

Các điểm đã đối chiếu trong source khi lập phương án:

- `internal/web/middleware/identity.go`: mỗi request có user đều gọi `WorkspaceRepository.Get`.
- `internal/web/workspace/settings.go`: trang settings đọc workspace thêm lần nữa sau middleware.
- `internal/repository/catalog_options.go`: các form tải lại options từ DB.
- `internal/authorization/`: đã có Redis authorization cache; session gate vẫn kiểm tra DB mỗi request.
- `internal/config/redis.go`, `cmd/web/run.go`: đã có Redis config/lifecycle và dependency `go-redis/v9`.

Cache hit workspace/options phải bỏ được query các bảng tương ứng. Request vẫn có thể sử dụng DB cho
session gate, dữ liệu trang và transaction nghiệp vụ. Cache không thay thế connection pool.

## 2. Phạm vi và ownership

| Dữ liệu cache                       | Nơi đọc                                               | Thay đổi cần invalidation                                         | TTL đề xuất |
|-------------------------------------|-------------------------------------------------------|-------------------------------------------------------------------|-------------|
| Workspace settings                  | `WorkspaceRepository.Get`, middleware, trang settings | `WorkspaceRepository.Save`                                        | 5 phút      |
| Category options                    | `CatalogOptions.List`                                 | `CategoryRepository.Save/Delete`                                  | 1 phút      |
| Brand options                       | `CatalogOptions.List`                                 | `BrandRepository.Save/Delete`                                     | 1 phút      |
| Tag options                         | `CatalogOptions.List`                                 | `TagRepository.Save/Delete`                                       | 1 phút      |
| Product options: all và active-only | `CatalogOptions.List/ActiveProducts`                  | `ProductRepository.Save/Delete`                                   | 1 phút      |
| Customer options                    | `CatalogOptions.List`                                 | `CustomerRepository.Save/Delete`                                  | 1 phút      |
| Customer address options            | `CatalogOptions.List`                                 | `CustomerAddressRepository.Save/Delete`, cascade khi xóa customer | 1 phút      |
| Warehouse options                   | `CatalogOptions.List`                                 | `WarehouseRepository.Save/Delete`                                 | 1 phút      |

TTL là lớp bảo vệ cuối cùng; cập nhật chính bằng invalidation sau commit.
Chỉ cache projection options hiện có, không tự động cache mọi SQL hoặc bản ghi.

Dashboard, bảng phân trang/tìm kiếm, chi tiết đơn hàng và các phép đọc giá/tồn kho dùng để quyết định
nghiệp vụ trong transaction chưa nằm trong đợt này. Giữ session/authorization gate và mutation recheck.

## 3. Kiến trúc cache-aside

```text
Request → session/permission gate → repository
                                      ├─ Redis hit → decode → trả dữ liệu
                                      └─ miss/lỗi → PostgreSQL → trả dữ liệu
                                                       └─ cache nếu load thành công và token hợp lệ
```

- Tạo `internal/cache` cho business read cache; inject qua composition root, `shared.Base` và repository.
- API typed tại repository, JSON phía dưới; controller không tự quản lý Redis keys.
- Cache dependency rỗng hoặc feature tắt: đọc DB trực tiếp, giữ tương thích callers/tests hiện có.
- Trang settings dùng workspace trong request context nếu middleware đã tải, tránh query lặp.
- Options kiểm tra `ResourcePredicate` trước khi đọc cache. Không có quyền thì trả danh sách rỗng
  theo hành vi hiện tại, không ghi kết quả bị từ chối vào cache dùng chung.
- Chỉ dùng chung cache giữa users với projection toàn resource trong mô hình permission-only hiện tại.
  Nếu thêm tenant/row scope, phải đổi key và thiết kế authorization trước khi tiếp tục dùng cache chung.
- Không cache lỗi DB; cache business không được vượt qua lỗi xác minh session/quyền.

### Key và chống ghi lại dữ liệu cũ

Namespace riêng theo environment/database và schema version, ví dụ:

```text
catalog-desk:dev:db:v1:workspace:settings
catalog-desk:dev:db:v1:options:products:all
catalog-desk:dev:db:v1:options:products:active
```

Mỗi key là Redis hash chứa token ngẫu nhiên và payload:

1. Lua read: key chưa tồn tại thì tạo token mới với TTL; trả token và payload nếu có.
2. Miss: đọc DB; Lua fill chỉ ghi payload khi token hiện tại vẫn bằng token trước lúc đọc DB.
3. Invalidate: `DEL` các key cố định của resource. Lần đọc tiếp theo tạo token mới.
4. Query bắt đầu trước invalidation không được ghi payload vào key đã mất hoặc có token mới.

Không dùng token mặc định cố định: sau delete/eviction, token cũ không được tái sử dụng.
TTL áp dụng cả key đang chờ load; cache hit không gia hạn TTL. Fill thành công đặt TTL cho payload.
Đọc phải giới hạn kích thước trước khi trả payload; JSON lỗi được coi là miss và sửa bằng DB.
Script cần ngắn và có kiểm tra kiểu dữ liệu để entry lỗi không gây panic hoặc chiếm tài nguyên lớn.

Gộp miss bằng `singleflight` trong mỗi process, theo **key + token**. Request sau invalidation không
tham gia load của token cũ. Giới hạn số DB loads đồng thời, timeout và số waiter theo request lifecycle;
không tạo queue/goroutine không giới hạn. Singleflight không phải distributed lock giữa các instances.

Tham khảo tính nguyên tử của
script: [Redis — Scripting with Lua](https://redis.io/docs/latest/develop/programmability/eval-intro/).

## 4. Invalidation sau commit và retry bền vững

```text
DB transaction: mutation + invalidation event → COMMIT
                                                   ├─ xóa cache ngay, có timeout
                                                   └─ worker đọc event → DEL → ack event
```

- Chỉ xóa sau commit thành công; rollback không xóa cache đang đúng.
- Repository xóa ngay để giảm cửa sổ dữ liệu cũ sau thao tác UI.
- Thêm migration mới tạo `cache_invalidation_outbox` và trigger theo statement trên các bảng trong
  phạm vi, bao phủ INSERT/UPDATE/DELETE/TRUNCATE. Event được ghi trong cùng transaction với mutation.
- Trigger bao phủ SQL trực tiếp, seed/job và cascade customer → customer_addresses; phải test từng
  đường ghi. Kiểm tra seed-reset có tái tạo trigger/outbox đúng sau reset schema.
- Worker poll theo batch, đề xuất mỗi 1 giây. Nhiều instances dùng `FOR UPDATE SKIP LOCKED`.
  Xóa theo resource whitelist; chỉ ack/xóa đúng event IDs đã xử lý sau khi Redis thành công.
- Crash sau commit hoặc Redis outage: event còn trong DB để retry. Crash sau `DEL` trước ack chỉ
  dẫn đến xóa lặp; thao tác này phải idempotent.
- Worker có batch limit, timeout ngắn, backoff và shutdown theo context. Không giữ transaction DB
  trong thời gian backoff; không giữ lock chờ Redis lâu.
- Theo dõi backlog/tuổi event; ack bằng xóa event sau thành công để không giữ lịch sử vô hạn.
  Outage kéo dài vẫn có thể tăng backlog, cần cảnh báo và runbook, không tự bỏ event chưa xử lý.
- Product mutation xóa cả all/active keys. Customer delete phải invalidation address options liên quan.
- Không dùng `KEYS`, wildcard scan toàn Redis hoặc `FLUSHDB`.

**Mức nhất quán:** có khoảng ngắn giữa DB commit và cache delete; request đã bắt đầu có thể trả dữ
liệu cũ. Direct SQL được xử lý theo worker poll interval khi hệ thống khỏe. Redis lỗi/worker chậm có
thể để dữ liệu cũ tới TTL; load đang chạy còn chịu load timeout. Không cam kết tính mới tức thời
xuyên PostgreSQL và Redis. Quyết định nghiệp vụ trong transaction tiếp tục đọc DB.

## 5. Redis outage và giới hạn tài nguyên

- Redis timeout ngắn, không retry liên tục trong request; lỗi cache chuyển sang DB.
- Circuit breaker/backoff tránh request nào cũng chờ timeout trong outage.
- Giới hạn fallback loads; quá tải trả lỗi tạm thời theo quy ước project, không mở thêm connection.
- Invalidation sau commit dùng context độc lập có timeout để request cancellation không bỏ qua xóa.
  Xóa thất bại thì log có kiểm soát và outbox retry; không báo mutation thất bại khi DB đã commit.
- Chưa thêm cache memory giữ business data giữa các request, tránh thêm tầng invalidation.
- Dùng Redis config/pool conventions và dependency hiện có. Chốt client ownership/Close ở startup;
  business cache có namespace riêng với authorization/rate-limit.
- Sau Plan 09, forms dùng bounded lookup DB, cache runtime chủ yếu workspace; legacy options keys giữ cho binary cũ.
- Feature tắt thì business reads dùng DB và worker không chạy; DB-only observer vẫn chạy
  ([09F runbook](../../performance/plan-09/09f-outbox-operations.md)). Trigger vẫn ghi event để giữ tính bền
  vững; theo dõi backlog cả lúc tắt. Khi bật lại, xoay namespace và xử lý backlog trước khi nhận hits.
- Namespace phải riêng cho environment/database; xoay sau restore để không dùng dữ liệu Redis cũ.

## 6. Cấu hình và quan sát

Giữ `REDIS_URL`, `REDIS_TIMEOUT`, `REDIS_POOL_SIZE`; thêm cấu hình riêng, validate khi startup:

| Biến đề xuất                     | Default / yêu cầu                                 |
|----------------------------------|---------------------------------------------------|
| `DB_CACHE_ENABLED`               | `false`; chỉ bật sau migration/checks             |
| `DB_CACHE_KEY_PREFIX`            | Bắt buộc khi bật, riêng theo environment/database |
| `DB_CACHE_WORKSPACE_TTL`         | `5m`                                              |
| `DB_CACHE_OPTIONS_TTL`           | `1m`                                              |
| `DB_CACHE_LOAD_TIMEOUT`          | `2s`                                              |
| `DB_CACHE_MAX_LOADS`             | `4`                                               |
| `DB_CACHE_MAX_BYTES`             | `1048576`                                         |
| `DB_CACHE_INVALIDATION_INTERVAL` | `1s`                                              |

Payload vượt giới hạn: trả kết quả DB nhưng bỏ cache, không truncate options. Nếu thường xuyên quá lớn,
tách lookup API phân trang trong plan riêng.

Theo dõi hit/miss/error, loads/shared/rejected, invalidation failures, backlog và tuổi event cũ nhất.
Labels chỉ theo resource cố định, không dùng user ID/query/token. Bổ sung metrics theo conventions
`/metrics` hiện tại. Benchmark ghi query count và `sql.DB.Stats`, tính cả overhead worker polling.

## 7. Các phase triển khai

- [x] **08A — Baseline và nền tảng:** đo query workspace/options; tạo cache package, config/lifecycle,
  token/Lua, singleflight, giới hạn fallback; kiểm thử hit/miss/concurrency/outage.
- [x] **08B — Workspace hoàn chỉnh:** migration/outbox/worker; cache `Get`, invalidation `Save`,
  bỏ query lặp ở settings; kiểm thử commit/rollback, outage và crash-retry.
- [x] **08C — Options:** permission gate trước cache; inject dependencies tại catalog/order/inventory;
  bao phủ Save/Delete, active products, cascade, seed/reset và direct SQL.
- [ ] **08D — Verification và rollout:** checks/integration cô lập, benchmark DB-only/cache,
  README/runbook; bật staging, quan sát DB load/backlog rồi mới production.

Mỗi phase cần evidence riêng. Test bị skip không được coi là đã xác minh integration.

## 8. Acceptance và kiểm thử

1. Workspace warm hit không query `workspace_settings`; settings page không query thêm lần nữa;
   TTL hết hạn đọc lại DB.
2. Workspace save thành công: request sau invalidation thấy tên/email/threshold mới. Rollback và
   validation failure không ghi dữ liệu mới vào cache.
3. Options warm hit không query bảng nguồn; Save/Delete xóa đúng resource; product all/active cùng
   refresh; customer cascade không để lại address options cũ.
4. User thiếu quyền không nhận options từ cache user khác đã warm; lookup dependencies của
   orders/inventory giữ hành vi authorization hiện tại.
5. Chặn load cũ → commit mutation → invalidate → thả load: cache không chứa payload cũ; request đến
   sau invalidation không bị gộp vào singleflight cũ. Bao phủ delete/eviction và token tái tạo.
6. Redis down/timeout/corrupt/oversized: fallback có giới hạn, không panic, không cache DB error;
   kiểm tra cancellation và concurrent miss với race detector.
7. Hai instances thấy invalidation; outage/crash được outbox retry; ack không xóa event mới;
   direct SQL/TRUNCATE/seed/cascade sinh event đúng.
8. Benchmark cùng workload/dataset/concurrency: query count, pool waits, p50/p95, hit rate và worker
   overhead. Mục tiêu loại bỏ ít nhất **90% query workspace/options trong workload đọc đã warm**;
   không suy ra giảm 90% tổng DB traffic. Bỏ thời gian warm-up khỏi mẫu đo steady-state và báo riêng.

Chạy `make check`, `make build`. Redis integration dùng process tạm; PostgreSQL dùng
`TEST_DATABASE_URL` disposable/schema cô lập. Ghi rõ pass/skip và phạm vi chưa xác minh.

## 9. Rollout và rollback

Apply migration mới trước; deploy với feature tắt; kiểm tra config/worker rồi bật staging để đo.
Không đổi host PostgreSQL sang Docker. Production cần theo dõi fallback capacity và outbox lag.

Rollback: `DB_CACHE_ENABLED=false`, restart, quay về DB-only business reads. Không đổi authorization
Redis flag, không xóa business data; giữ migration/outbox để không mất events. Theo dõi backlog khi
feature tắt; trước khi bật lại hoặc sau restore, xoay namespace và xử lý backlog.

## 10. Evidence hiện tại

Ngày 05/11/2026:

- Đã có `internal/cache`, config, composition/lifecycle, workspace/options integration và migration
  `0008_business_cache_outbox.sql`. Save/Delete xóa sau commit; worker retry event theo batch.
- Trigger/outbox đã kiểm thử với direct SQL, rollback, TRUNCATE, cascade và seed reset.
- Race tests bao phủ cache hit/TTL, corrupt/oversized payload, Redis lỗi, canceled waiter, giới hạn
  loads, token chống stale fill, startup gate, hai cache clients và ack không xóa event đang locked.
  Hai clients mô phỏng instances trong cùng process; chưa phải rehearsal hai OS processes.
- HTTP tests xác minh settings tái dùng request context, cache capacity trả 503 và metrics vẫn Basic Auth.
- `make check build` pass với PostgreSQL tạm riêng tại cổng 55441, schema cô lập theo test và Redis
  process tạm. Benchmark opt-in được chạy riêng không dùng race instrumentation; skip mặc định của
  benchmark trong full suite là có chủ ý, integration cache/migration/seed đã thực sự chạy.
- [Benchmark JSON](benchmark-local-2026-11-05.json): 502 products, 1.000 requests, concurrency 8;
  mỗi request gọi workspace + product options qua production repository API. pgx tracer ghi nhận
  DB-only **2.000 SQL calls**, warm cache **0**; cả hai không có DB pool waits.
- DB-only p50/p95 **0,629 / 1,029 ms**; cache **1,036 / 1,543 ms**. Redis/JSON làm latency tăng ở
  workload local này; bằng chứng chứng minh giảm query, không chứng minh cải thiện latency.
- Idle outbox poll trung bình **0,103 ms** trong 10 polls local, gồm Redis PING, hai SELECT và
  transaction BEGIN/COMMIT; workload đo reads không chạy background worker song song.
- Đã bổ sung `.env.example`, README/runbook, metrics và `make benchmark-db-cache`.

Chưa bật feature trên DB ứng dụng hoặc deploy. 08D còn staging/production load/outage rehearsal,
metrics alert wiring, browser với live cache và multi-process verification trên môi trường triển khai.
Không đánh dấu toàn bộ Plan 08 hoàn tất trước khi có các evidence đó.

### Bổ sung khi triển khai luồng orders

`customer_addresses` options thêm `ParentValue` để frontend lọc theo customer. Projection mới dùng
entry `options:customer_addresses:v2:all`; invalidation xóa cả entry cũ và mới để không đọc thiếu
metadata từ payload release trước. Tạo địa chỉ trong draft transaction cũng invalidation sau commit,
và có outbox retry như CRUD address. Không thay đổi permission-only authorization.

Browser local đã chạy app thực với `DB_CACHE_ENABLED=true` trên PostgreSQL/Redis tạm: tự chọn địa chỉ,
đổi customer, tạo địa chỉ mới cùng draft, filters và layout mobile light/dark pass. Staging/production
rollout và multi-process outage rehearsal vẫn chưa được thực hiện.
