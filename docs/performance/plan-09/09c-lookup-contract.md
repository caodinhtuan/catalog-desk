# 09C — Lookup contract và permission matrix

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

- [make check](09c-check.log), [build](09c-build.log) đạt.
- [HTTP contract/size](09c-contract-size.log): fixture 102 products, phân trang toàn bộ
  active products không trùng/thiếu; cursor numeric ID, hydrate ngoài trang đầu,
  filters, deny/direct URL, wildcard/binding/revocation và customer mismatch đạt.
- Dataset 1.002 → 10.002 products: HTML inventory **48.359 bytes** ở cả hai kích thước, **50 native options**; lookup
  JSON dưới 1.000 bytes cho query cụ thể, POST 422
  giữ lựa chọn ngoài trang đầu. Đây là size acceptance, không phải latency benchmark.
- [Chrome acceptance](09c-browser.log): desktop 1440×1000/mobile viewport 390×844,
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

[Final browser/contract/size log](final-browser.log) kiểm tra 1.000 → 10.000 generated
rows cho từng resource: products, customers, addresses, categories, brands, tags,
warehouses. Kết quả cùng HTML bytes/native options ở cả hai kích thước:

| Trang | HTML bytes | Native options |
|---|---:|---:|
| Inventory | 57.493 | 88 |
| New order | 47.771 | 44 |
| Orders filter | 34.942 | 29 |
| New product | 64.788 | 45 |
| New customer address | 40.846 | 21 |

Số inventory lớn hơn fixture products-only bên trên vì warehouse options cũng được
seed đủ lớn; không phải tăng theo 10.000 rows. Product tags render tối đa 20 initial
choices, độc lập toàn bộ tags table. POST 422 giữ customer/address ngoài initial
page và address đúng parent. Inventory/order filter có noscript hướng dẫn tìm đầy
đủ bằng JavaScript. Gate cuối cũng kiểm tra page-size auto-submit sau khi thay results.
