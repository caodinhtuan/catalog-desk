# Frontend TypeScript

Code nguồn được viết bằng `.ts`, chia thành các module có kiểu rõ ràng. Entry point là [src/main.ts](src/main.ts).

```text
frontend/
  src/
    main.ts                    # Đăng ký component và bắt đầu SPA
    app/
      runtime.ts               # Lifecycle trang, AbortController
      navigation.ts            # Fetch HTML, History, scroll, submit, theme
    components/
      autocomplete.ts         # Options nhỏ, tĩnh (status/page size)
      remote-autocomplete.ts  # Server lookup có giới hạn
      remote-lookup.ts        # Request generation/abort
      forms.ts                 # Validation và thông báo theo field
      numbers.ts               # Input số có phân cách hàng nghìn
      order-product-dialog.ts  # Modal sửa status và quantity
      order-items.ts           # Double-click sửa quantity của đơn draft
      passwords.ts             # Hiện/ẩn mọi input password
      pagination.ts
      sidebar.ts
      tags.ts
    shared/
      types.ts                 # FormControl, navigation/scroll contracts
      dom.ts                   # Truy cập form có kiểm tra kiểu
      number-format.ts         # Format integer không mất precision
      order-quantity.ts        # Kiểm tra quantity nguyên dương 1..10000
    env.d.ts                   # Kiểu dữ liệu mở rộng Window/DOM
  styles/                      # Tailwind source
  images/                      # Favicon source
  build.ts                     # Bundle TypeScript bằng esbuild, copy favicon
```

CSS có một nơi quản lý cho mỗi nhóm: `app.css` chỉ import/khai báo Tailwind; `base.css` cho HTML defaults;
`layout.css` cho app shell/sidebar/table layout; `components.css` cho component dùng chung;
`validation.css` cho fields, lỗi và trạng thái validation; `theme.css` cho dark utility fallbacks.
Không thêm lại `.field-error` hoặc `[aria-invalid]` vào base/components. Component hidden states được
gom một chỗ; giữ specificity và thứ tự layers khi sửa. Sửa source rồi `npm run build`, không sửa CSS build.

Orders dùng `components/order-address.ts` để chọn địa chỉ theo customer và bật fieldset tạo mới;
`components/order-filters.ts` thu gọn bộ lọc trên mobile. Remote autocomplete tìm từ server với debounce 250ms và AbortSignal/generation;
đổi customer xóa address cũ và hủy lookup cũ. Local autocomplete chỉ còn cho tập nhỏ như status/page size.
Contract và evidence: [Plan 09C](../docs/performance/plan-09/09c-lookup-contract.md).

Ví dụ component:

```ts
export function initializeSidebar(signal: AbortSignal): void {
    // Tìm element bằng kiểu HTMLElement/HTMLButtonElement cụ thể.
    // Gắn listener với signal để runtime hủy khi thay trang SPA.
}
```

Không sửa trực tiếp `internal/web/view/static/app.js`: đây là artifact do build sinh ra để trình duyệt chạy. Go tiếp tục
embed artifact này, nên URL/script tag và hợp đồng HTTP không thay đổi. Source và tests frontend không còn file `.js`/
`.mjs`.

## Lệnh sử dụng

Cần Node.js 24+ và npm:

```sh
npm ci
npm run typecheck
npm run test:frontend
npm run build
make run
```

`tsconfig.json` bật strict và kiểm tra cả source, build script lẫn frontend tests. Build dừng nếu sai kiểu; không dùng
`any` hoặc `@ts-ignore` để bỏ qua lỗi của ứng dụng. `build.ts` dùng esbuild bundle/minify source thành một artifact;
Tailwind build CSS riêng.

`test/frontend` chứa tests `.test.ts`, chạy bằng Node và kiểm tra kiểu trước. Khi đổi source/assets, build và restart
process Go để nhận bản embed mới.

Khi GoLand mở từ desktop, Make runner dùng PATH của IDE, không tự đọc `~/.zshrc`. Nếu terminal chạy npm được nhưng Make
báo `npm: No such file or directory`, kiểm tra PATH của IDE và launcher local. Load NVM trước khi khởi động IDE, rồi
đóng/mở lại toàn bộ GoLand; Node interpreter trong Settings không tự thay đổi PATH của Make.
