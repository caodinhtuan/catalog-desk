# 09A — Cache lifecycle test harness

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
  [raw log](09a-cache-race.log), PASS, 38.011s. PostgreSQL test schema và
  Redis disposable thực chạy. Chỉ opt-in benchmark skip vì chưa đặt biến report.
- `go test -race -count=1 ./...`: [raw log](09a-go-suite.log), PASS toàn bộ.
  Integration dùng TEST_DATABASE_URL trong `.env`, schema tự xóa sau test;
  không dùng database ứng dụng. Các benchmark opt-in không chạy trong gate này.
- Lượt trong sandbox ban đầu không kết nối được local sockets; đã chạy lại ngoài
  sandbox. Không dùng lỗi môi trường làm evidence pass.

Không có thay đổi runtime/HTML/assets ở 09A nên không cần browser hay đo tải HTTP.
09A sửa tính đúng đắn của harness, không tuyên bố tăng tốc production.

Benchmark harness đã chạy riêng sau toàn bộ thay đổi:
`DB_CACHE_BENCH_REPORT=... go test -count=1 -run '^TestReadCachePerformanceReport$' -v ./test/cache`
đạt ([log](09a-legacy-harness.log), [report](09a-legacy-cache-harness.json)). Workload
workspace + full product options là API legacy, không đại diện production lookup
hiện tại; mục đích xác minh harness Start/drain trước warm hit.
