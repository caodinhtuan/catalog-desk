# 09E — Reference labels theo dữ liệu trang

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
