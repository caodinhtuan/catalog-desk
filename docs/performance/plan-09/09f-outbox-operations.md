# 09F — Outbox observer và vận hành dài hạn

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
