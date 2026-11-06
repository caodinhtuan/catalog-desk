# 09D — Search contract và lựa chọn query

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

[Raw EXPLAIN plans](09d-query-plans.json): 162 samples với SQL/args thực lấy từ pgx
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
repository/web regression đạt. Gate `make check`/build được lưu cùng report phase.
