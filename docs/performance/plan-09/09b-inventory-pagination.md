# 09B — Inventory pagination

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
- `make check`: [log](09b-check.log), PASS (frontend/typecheck, vet, race Go suite).
  Các package không bị ảnh hưởng có cached result; fresh full-suite ở 09A là gate trước đó.
- `make build`: [log](09b-build.log), PASS.
- `PLAN09_BROWSER=1 go test -count=1 -run '^TestPlan09Browser$' -v ./test/web`:
  [log](09b-browser.log), PASS với Chrome headless desktop 1440×1000 và mobile
  viewport 390×844; Next/Previous qua SPA, history back/forward, đổi filter reset
  page và giữ size/draft, không overflow ngang toàn trang. Test sở hữu server
  dùng production handler/templates/assets được embed lúc compile mới, schema DB
  và Chrome profile riêng. Đây là viewport emulation, chưa phải thiết bị vật lý.

Tái lập browser: `make assets` trước lệnh trên; yêu cầu node, google-chrome và
TEST_DATABASE_URL disposable. Test browser mặc định opt-in để không ép môi trường CI có GUI.
Không đo tải latency ở phase này; acceptance là dữ liệu đầy đủ và hành vi phân trang.
