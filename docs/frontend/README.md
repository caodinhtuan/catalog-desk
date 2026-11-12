# Frontend — tổng quan

Go render HTML; TypeScript xử lý tương tác và điều hướng SPA. Tailwind quản lý giao diện.
Không có frontend server riêng ở runtime.

<a id="frontend"></a>

## Source và build

| Thư mục/file                  | Mục đích                                                |
|-------------------------------|---------------------------------------------------------|
| `frontend/src/main.ts`        | Đăng ký components                                      |
| `frontend/src/app`            | Navigation và page lifecycle                            |
| `frontend/src/components`     | Forms, autocomplete, orders, inventory, sidebar, tags   |
| `frontend/src/shared`         | DOM/types, number formatting, quantity validation       |
| `frontend/styles`             | CSS source: base, layout, components, validation, theme |
| `frontend/build.ts`           | esbuild bundle, copy favicon                            |
| `internal/web/view/templates` | Go HTML templates                                       |
| `internal/web/view/static`    | Generated assets được Go embed                          |

```sh
npm ci
npm run typecheck
npm run test:frontend
make build
make run
```

Sửa source, không sửa `static/app.js` hoặc CSS đã build. Restart Go để dùng assets mới.
TypeScript strict kiểm tra cả source/build script/tests; không dùng `any` hoặc `@ts-ignore` để bỏ lỗi.
Air dùng `make build` cho cả frontend và Go; build không tự apply SQL migrations.
Nếu GoLand Make không tìm thấy npm, kiểm tra PATH của IDE/launcher.

<a id="spa"></a>

## SPA và forms

Navigation fetch HTML → DOMParser → thay nội dung trang → cập nhật URL/title/history/scroll.
Runtime hủy listeners/request cũ bằng AbortController rồi init components của trang mới.
Direct URL và full reload vẫn hoạt động.

POST/CSRF/authorization/validation do backend quyết định. Lỗi 422 phải giữ input và lỗi theo field;
lỗi 429 hiển thị thông báo throttle; không submit lặp khi request đang chạy.

## Sort trong danh sách

Bấm tiêu đề cột theo chu kỳ **asc → desc → none**; none dùng thứ tự mặc định của danh sách.
Icon 20px nằm bên phải, cùng hàng với tên cột; header đánh dấu trạng thái hiện tại và có `aria-sort`.
Catalog, Orders, Inventory, Users, Roles và Permissions dùng sort phía server trước phân trang;
search/filters/page size được giữ, đổi sort về page 1. Users và Roles có trạng thái sort riêng.
Inventory chỉ thay vùng kết quả để giữ adjustment draft và idempotency key.
Pagination dùng First/Last và chọn trang trực tiếp; giữ bộ lọc, sort và page size.
Có tối đa 100 trang dùng dropdown; nhiều hơn dùng ô nhập trang có giới hạn. Các control cùng chiều cao 32px.
Orders/Inventory đếm bản ghi theo đúng quyền/filters để xác định trang cuối; list vẫn dùng LIMIT page size + 1.
Mobile rút gọn các nút số trang phụ, giữ trang hiện tại và phần chọn trang.

## Các hành vi chính

### Invoice order

Từ danh sách order chọn **View invoice**, hoặc mở order và chọn **Preview invoice**.
Trang preview khổ A4 hiển thị snapshot sản phẩm, giá, số lượng và địa chỉ giao hàng đã lưu
trong order cùng tên workspace/khách hàng hiện tại. Nhãn draft/confirmed/cancelled luôn
hiện dạng text. **In / Lưu PDF** mở print dialog của browser; chọn A4 hoặc **Save as PDF**.
Tắt browser headers/footers để bỏ ngày và URL do browser tự thêm. Đây là bản tham chiếu order,
không phải hóa đơn thuế hoặc bằng chứng thanh toán; dữ liệu bên bán/khách hiện tại có thể đổi
giữa những lần xem lại. Không có file PDF lưu sẵn trên server.

- Pagination giữ filters/page size; mặc định 10, lựa chọn 10/20/50/100.
- Remote lookup debounce 250ms, abort/generation chống response cũ ghi đè;
  server trả 20 items mặc định, tối đa 50, query tối đa 200 ký tự, hydrate tối đa 50 IDs.
- Đổi customer xóa address cũ; address lookup luôn theo customer. Tạo address mới cùng draft order
  cần quyền riêng và commit/rollback cùng order.
- Order chỉ thêm product active; giá/tồn kho vẫn recheck trong transaction.
  Inline quantity nhận 1–10.000; modal lỗi giữ giá trị đã nhập.
- Inventory filters giữ adjustment draft/request key; đổi filter về page 1,
  save về trang đầu của bộ lọc đang chọn.
- Orders filter theo status/customer/ngày, giữ qua pagination; ngày tính UTC+7.
- Tags chọn tối đa 50; số có dấu phân cách chỉ để hiển thị, payload giữ integer chuẩn.
- Sidebar, bảng responsive, password toggle và validation dùng components chung.
- Ẩn nút theo permission hỗ trợ UX; backend vẫn enforce quyền cho mọi request.

<a id="localization"></a>

## Locale và theme

Built-in `en`/`vi` được embed. Thêm JSON pack vào `LOCALES_DIR` rồi restart để có ngôn ngữ mới;
không cần rebuild prebuilt binary. Muốn embed pack thì thêm vào `internal/i18n/locales` và build lại.

```json
{
  "name": "日本語",
  "direction": "ltr",
  "messages": {
    "Overview": "概要",
    "Products": "商品"
  }
}
```

Tên file là language code, ví dụ `ja.json`; thiếu key fallback English source text.
Giữ placeholders `{max}`, `{min}`, `{count}`, `{id}` khi dịch; pack lỗi làm startup báo lỗi.
Pack này là ví dụ tối thiểu; tham khảo `internal/i18n/locales/vi.json` để có đầy đủ keys.

Account lưu locale/theme cho user đã đăng nhập; login page dùng HTTP-only cookies.
`POST /preferences` validate locale/theme/CSRF và redirect local path.
Go render `lang`, `dir`, `data-theme` trước khi trả HTML; RTL vẫn cần review layout riêng.

[Docs](../README.md)
