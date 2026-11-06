# Frontend — UI flows và localization

Hợp nhất ngày 30/10/2026. Mục lục dưới đây là các phần trong cùng tài liệu.

- [Frontend và UI flows](#frontend)
- [Locale và dịch thuật](#localization)

## Contract frontend cần nhớ

Source behavior ở `frontend/src/**/*.ts`, strict/noEmit typecheck; esbuild bundle/minify thành
`internal/web/view/static/app.js` (IIFE, ES2022). Browser vẫn chạy JavaScript; generated bundle không phải nơi sửa code.
CSS từ `frontend/styles`, favicon từ `frontend/images`; Go embed cả static và `.gohtml` templates.

SPA ở đây là **server-rendered HTML navigation**, không phải client router/data API độc lập: fetch HTML, thay page
content,
đồng bộ history/title/scroll và init/cleanup components. Giữ direct URL/full reload hoạt động và không tích lũy
listeners qua SPA transitions.
POST/CSRF/authorization/validation vẫn do backend quyết định; 422 phải giữ lỗi/input state, 429 phải hiện thông báo
throttle.

UI contracts: page size mặc định 10, choices 10/20/50/100; table wrapper chịu scroll; sidebar state và tooltip khi
collapsed;
positive inline quantity; order product selector chỉ active và không thêm status suffix. Formatting thousand separators
chỉ là presentation,
giữ canonical integer input và độ chính xác int64. Password toggle dùng component chung cho password inputs.

Locale built-in `en`/`vi` được embed; JSON packs bổ sung từ `LOCALES_DIR` đọc lúc startup, không hot reload tự động.
Missing translation fallback English source text; dùng shared translation/PolicyName thay hardcode label theo role name.
Xem [runtime/navigation](../../frontend/src/app), [components](../../frontend/src/components), [i18n](../../internal/i18n).

<a id="frontend"></a>

## Frontend: TypeScript, Go HTML và SPA

Frontend source hiện dùng **TypeScript**, không còn source `.js`/`.mjs`. HTML vẫn được render bởi Go; SPA nhận HTML qua
Fetch, không cần một JSON API/frontend framework riêng. Hướng dẫn source chi
tiết: [frontend/README.md](../../frontend/README.md).

### Bounded lookups (Plan 09)

Form/filter dùng `select[data-lookup-url]`: server render tối đa 20 items đầu cộng
IDs đang chọn; search/hydrate có cùng permission binding theo luồng gọi. Không nhúng
full products/customers/addresses/reference options vào HTML. Query limit 20/max 50,
q tối đa 200 ký tự, hydrate tối đa 50 IDs; customer addresses phải có customer_id.
[Permission matrix/contract](../performance/plan-09/09c-lookup-contract.md).

`remote-lookup.ts` quản lý abort/generation; `remote-autocomplete.ts` debounce 250ms,
loading/empty/error/retry, keyboard/ARIA và PageDown tải trang tiếp. Response cũ
không ghi đè lựa chọn mới, AbortSignal SPA hủy request/timer. Đổi customer xóa address
cũ và vẫn giữ action thêm địa chỉ mới. Tag picker giữ tối đa 50 checked tags khi
search/page; native select/listbox chỉ giữ selection và một trang kết quả. Không JS
có hướng dẫn bật JS để tìm toàn bộ dữ liệu, không full-load fallback.

Inventory dùng page/page_size, LIMIT size+1; Next/Previous giữ filters/size. Đổi
filter reset page 1, giữ adjustment draft/key; save redirect về trang đầu bộ filter
đã chọn. Pagination change listener được delegate để vẫn chạy sau khi thay results.
Labels catalog list/detail đọc batch IDs theo trang, không dùng full options.

### Các module cần mở

| Mục đích                                         | File                                                                                                                                                                   |
|--------------------------------------------------|------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| Đăng ký component                                | [main.ts](../../frontend/src/main.ts)                                                                                                                                  |
| Lifecycle/AbortController                        | [runtime.ts](../../frontend/src/app/runtime.ts)                                                                                                                        |
| Fetch, navigation, History, scroll, submit/theme | [navigation.ts](../../frontend/src/app/navigation.ts)                                                                                                                  |
| Autocomplete                                     | [autocomplete.ts](../../frontend/src/components/autocomplete.ts), [remote-autocomplete.ts](../../frontend/src/components/remote-autocomplete.ts), [remote-lookup.ts](../../frontend/src/components/remote-lookup.ts)                                                                                                       |
| Validation/feedback                              | [forms.ts](../../frontend/src/components/forms.ts)                                                                                                                     |
| Integer inputs                                   | [numbers.ts](../../frontend/src/components/numbers.ts), [number-format.ts](../../frontend/src/shared/number-format.ts)                                                 |
| Sidebar, tag picker, paging                      | [sidebar.ts](../../frontend/src/components/sidebar.ts), [tags.ts](../../frontend/src/components/tags.ts), [pagination.ts](../../frontend/src/components/pagination.ts) |
| Kiểu dữ liệu và DOM helpers                      | [types.ts](../../frontend/src/shared/types.ts), [dom.ts](../../frontend/src/shared/dom.ts)                                                                             |
| Build                                            | [build.ts](../../frontend/build.ts), [tsconfig.json](../../tsconfig.json)                                                                                              |

`npm run typecheck` kiểm tra strict source, build script và tests; `npm run build` kiểm tra kiểu trước khi sinh
CSS/bundle. JavaScript đã biên dịch ở `internal/web/view/static/app.js` là artifact cho trình duyệt, không phải nơi sửa
source. Build dùng Node.js 24+ và esbuild, không ghép chuỗi file nữa.

Development auto-reload: `./bin/air -c .air.toml` chạy `make build` cho cả frontend và Go ở mỗi lần khởi động/reload,
rồi chạy `bin/web` chứa assets mới. Theo dõi `.gohtml`, TypeScript, CSS, images, JSON, Go, SQL, module files,
Makefile và `.env`; bỏ qua generated static/bin/tmp/node_modules để không tự rebuild lặp. Khi build lỗi,
server cũ dừng để tránh chạy nhầm binary. Go tự load `.env`, không shell-source. Cần restart Air sau khi đổi
`.air.toml`; thay đổi dependencies cần `npm ci`. Build SQL không tự apply migration.

### Luồng trang

`main.ts → startNavigation → app.refresh → component initializers`. Chuyển trang SPA fetch HTML, DOMParser thay body,
cập nhật History rồi refresh component. Runtime hủy listeners dùng AbortSignal của trang cũ; các listener global điều
hướng được cài một lần. GET cũ bị abort khi có navigation mới; POST đang gửi được bảo vệ khỏi submit lặp.

Form có kiểu riêng `FormControl` và helpers đọc named controls bằng kiểm tra runtime. `formParameters` chuyển các giá
trị text từ FormData sang URLSearchParams. Native POST/redirect/validation vẫn là hợp đồng của backend.

Thông báo login 422/429 dùng alert toàn form, độc lập với validation summary; HTML lỗi vẫn được SPA hiển thị. Logout
notice không che lỗi POST.

### Sidebar

Desktop: 240px khi mở, 72px khi thu gọn; transition width 180ms và tôn trọng reduced motion. Collapse ẩn logo/tên
workspace/labels, giữ toggle đầu sidebar, icon và avatar. Expand phục hồi chúng. Brand gồm mark 32px, tên 13px có
truncate và subtitle nhẹ, hỗ trợ light/dark.

Tooltip của menu, account, logout và toggle **chỉ có khi collapsed**; expanded bỏ title nhưng giữ accessible labels.
State lưu tại `catalog_sidebar_collapsed` trong localStorage; fallback hoạt động nếu storage bị chặn. AbortSignal tránh
toggle lặp sau SPA refresh.

### Số, autocomplete và tags

Integer input hiển thị `1,234,567`, giữ nguyên int64 precision bằng xử lý string. FormData gửi `1234567`; validation
kiểm tra raw integer và min/max. Hỗ trợ số âm khi điều chỉnh kho, caret và form reset. IDs, phone và SKU không bị
format.

Autocomplete giữ native select làm dữ liệu gốc, search input/listbox làm UI, hỗ trợ keyboard và reset. Tag picker lọc
các tag option hiện tại. Paging giữ page_size, mặc định 10, options 10/20/50/100.

### Templates/assets và kiểm tra

Templates: `internal/web/view/templates`. Artifacts: `internal/web/view/static`. Browser URLs giữ `/static/app.css`,
`/static/app.js`, `/static/favicon.ico`, `/static/favicon.svg`.

```sh
npm run typecheck
npm run test:frontend
make check
make build
make run
```

Frontend tests `.test.ts` nằm trong `test/frontend`. Go HTTP/RBAC/database tests tiếp tục ở `test/web` và các nhóm tương
ứng. Restart Go sau khi build vì templates/assets được embed.

### Sửa quantity trong Order items

Đơn draft với quyền quản lý cho phép double-click quantity để mở editor. Enter hoặc Save lưu; Escape hoặc Cancel khôi
phục giá trị đang lưu. Chỉ một ô mở tại một thời điểm.

[order-items.ts](../../frontend/src/components/order-items.ts) quản lý editor và lifecycle
SPA; [order-quantity.ts](../../frontend/src/shared/order-quantity.ts) kiểm tra số nguyên từ 1 đến 10.000. Nhập 0 hiển
thị lỗi ngay tại field và chặn submit, không xóa item. Backend kiểm tra lại cùng giới hạn.

POST `/orders/{id}/quantity` trả 422 giữ giá trị và lỗi trong editor; thành công redirect về detail, SPA cập nhật
quantity và tổng tiền. Đơn confirmed/cancelled không có editor và lỗi POST vẫn hiển thị ở cấp trang.

### Modal chỉnh sửa sản phẩm trong đơn

[order-product-dialog.ts](../../frontend/src/components/order-product-dialog.ts) quản lý mở/đóng, focus, chọn status và
quantity. Status dùng hai radio card, tránh dropdown chồng lên footer. Modal có chiều cao giới hạn và cuộn trên màn hình
nhỏ, hỗ trợ dark theme và Escape.

Status thay đổi sản phẩm trong toàn danh mục; quantity chỉ thay đổi dòng đơn draft, giới hạn 1..10000. POST
`/products/{id}/status` lưu hai giá trị cùng transaction qua `orders.Service.UpdateOrderProduct`, giữ giá snapshot và
tính lại tổng. Lỗi 422 mở lại modal với dữ liệu đã nhập. Đơn confirmed/cancelled chỉ cho sửa status.

### Hiện/ẩn mật khẩu

[passwords.ts](../../frontend/src/components/passwords.ts) thêm nút mắt cho mọi input password sau khi forms khởi tạo
wrapper. Mỗi ô có state riêng, mặc định ẩn, hỗ trợ bàn phím và nhãn EN/VI. Nút không submit form, không thay đổi
value/name/autocomplete hay dữ liệu gửi đi. Reset form và refresh SPA đưa mật khẩu về trạng thái ẩn; AbortSignal hủy
listener cũ. CSS chừa chỗ riêng cho nút mắt và icon validation ở cả light/dark theme.

### Đăng ký tài khoản

`GET /register` hiển thị form họ tên, email, mật khẩu (ít nhất 12 ký tự, tối đa 1.024 bytes) và xác nhận. Login/register
dùng chung [auth/layout.gohtml](../../internal/web/view/templates/auth/layout.gohtml), có liên kết qua lại và cùng
component hiện/ẩn mật khẩu. Validation client/server trả lỗi theo field; 422 giữ họ tên/email và luôn xóa giá trị
password khỏi HTML trả về.

POST qua CSRF
middleware → [registration_controller.go](../../internal/modules/identity/registration_controller.go) → [Accounts.Register](../../internal/modules/identity/registration.go) →
hash password → tạo user bằng repository. Role cố định `viewer`, active; form không nhận role/quyền. Unique index email
xử lý đăng ký trùng, kể cả request đồng thời. Giới hạn 5 lần đăng ký hợp lệ về mặt cú pháp mỗi IP/15 phút qua bảng
login_attempts, key riêng `register-ip:`; vượt giới hạn trả 429 + Retry-After.

Thành công dùng 303 về `/login?notice=registered`, hiển thị thông báo tài khoản đã tạo; người dùng đăng nhập bằng luồng
hiện có. Hiện không có email verification hay mail provider.

HTTP composition hiện nằm trong `internal/server/router.go`, static/favicon tại `internal/server/assets.go`; từng nhóm
web có routes.go. Việc refactor hạ tầng giữ URL, nội dung HTML, 303/422/429, cookie/CSRF và lifecycle TypeScript/SPA
hiện tại.

### Inventory: Warehouse/Product scope

`inventory-filters.ts` đồng bộ hai chiều giữa filter Current stock và selectors của Adjust stock. Đổi lựa chọn hoặc
Apply filters fetch GET `/inventory?warehouse_id=...&product_id=...`, chỉ thay vùng bảng kết quả, giữ delta và request
key
của adjustment. URL cập nhật bằng replaceState để reload/share cùng scope. AbortController hủy request cũ và listeners
khi SPA chuyển trang; response cũ không ghi đè lựa chọn mới. Khi fetch lỗi, bảng cũ được ẩn và có thông báo retry.
Clear filters xóa cả hai lựa chọn. Viewer vẫn có bộ lọc dù không có form adjustment.

GET form vẫn hoạt động khi không có JavaScript (reload cả trang). POST thành công redirect giữ Warehouse/Product;
POST 422 render lại cùng scope và input. Repository lọc bằng parameterized SQL trước ORDER/LIMIT 200; query ID sai
định dạng trả 400. Đây là filter thao tác, không thay thế data authorization theo current user ở Plan 06 mục 7.1.

### Role form: permission blocks

Role create/edit nhóm permission theo resource trước dấu `:`; ví dụ catalog.products hoặc projects. Legacy codes
read/profile/manage/admin vào General access. Mỗi block hiển thị title, resource key, selected/total và checkbox Check
all bên phải bộ đếm trong header block.
Grid 2–3 cột theo chiều rộng; vùng quyền scroll tối đa 60vh để Save role không bị đẩy xuống quá xa.
`permission-groups.ts` đồng bộ checked/indeterminate/count, giữ required grants khi chọn/bỏ cả nhóm, và cleanup
listeners
qua AbortSignal khi SPA refresh. Không cần JS vẫn có thể chọn từng quyền rồi submit.
Nhóm lấy từ catalog hiện có, không query từng block; validation 422 giữ grant đã chọn. Migration 0002 thêm resource
catalog
nhưng không cấp thêm quyền cho role. UI check-all cấp các checkbox hiện tại; wildcard/multi-role/Redis vẫn theo Plan 06.

### User form: nhiều role

User create/edit dùng checkbox roles[] (1–32 role), hiển thị tên/code, giữ lựa chọn khi 422. Edit load mọi assignment
hiện tại; account save replace toàn bộ lựa chọn và revoke sessions. Users table/search hiển thị/tìm cả secondary role.
Role editor không tự ép legacy read/profile cho role thường; chỉ core grants của built-in admin bị khóa theo invariant.
Sidebar/buttons dùng unified authorization ở 06E; data isolation vẫn được backend kiểm tra độc lập.

### Role scopes và Data access — 06C

Đã loại bỏ theo yêu cầu Tuan trong migration 0007: không còn owner/shared/assigned hoặc giới hạn từng bản ghi.
Hiện kiểm tra `HasPermission(code)` cho toàn resource/action; xem [RBAC hiện tại](../rbac/design.md#model).

### Authorization UI — 06D

Trang /authorization hiển thị mode/preview/conflicts và bảng binding action → permission. Edit mở một autocomplete
cho binding được chọn; không tạo 54 combobox cùng lúc. Save cần checkbox xác nhận tác động. Switch mode cần nhập
CUTOVER, backend luôn recompute/validate trong transaction và giữ nguyên mode/grants nếu fail.
Role form chỉ chọn permission; không còn scope selector. Custom code vẫn bind được vào business action. Wildcard là
grant theo resource, không là
binding target; không có explicit deny. Row actions/sidebar dùng unified resolver trong 06E.
Xem [06D](../plans/dynamic_rbac/implementation.md#06d).

### Inventory — nhãn Product trong Adjust stock

GET /inventory → inventory/routes.go (inventory.stock:read) → Controller.List/inventoryPage → Base.Options ("products")
→ CatalogOptions.List → Page.Options → prepareBusinessForm → inventory.gohtml → resource-field trong
partials/common.gohtml
→ frontend/src/components/autocomplete.ts đọc option.textContent để hiển thị/search.

SQL trong internal/repository/catalog_options.go trả label SKU · Name và status thành hai field riêng. Trước đây
template
resource-field nối `· {{$.T .Status}}` vào text của option; autocomplete chỉ đọc text đã render, không tự ghép status.
Hiện FormField.HideOptionStatus=true riêng cho inventory Product field, template không render suffix status khi flag này
bật. Label của Product trong Adjust stock là SKU · Name; data-status vẫn có trên option. Các form khác giữ behavior
riêng.

### Order — chỉ thêm product active

Order detail dùng CatalogOptions.ActiveProducts: SQL lọc products.status='active' cùng action permission predicate trước
khi
trả options cho form Add product. Product inactive không xuất hiện trong autocomplete; items đã có vẫn hiển thị status
hiện tại. Khi active lại, product xuất hiện ở lần tải trang tiếp theo. Orders.Service.setItem đã kiểm tra status dưới
transaction/product row lock, nên gửi trực tiếp ID inactive hoặc đổi status sau lúc mở form vẫn bị từ chối.

### Authorization preflight

/authorization hiển thị action thiếu binding và disable switch khi chưa đủ coverage; backend vẫn kiểm tra khi POST trực
tiếp.
Ở compatibility mode, cutover union legacy-derived permissions và verify action decisions, không có scope conflicts.

### Effective authorization UI — 06E

`Page.Can` gọi `User.Allows` cho canonical intent; sidebar, mobile navigation, header, footer,
widgets và nút thao tác kiểm tra từng action. Account thiếu dashboard/profile không bị ép vào các trang này:
login chuyển qua `/access`, chọn trang đọc được đầu tiên hoặc hiển thị thông báo liên hệ admin.

`shared/authorization.go` gom record decisions; `repository.RecordDecisions` kiểm tra bằng một batch SQL,
không query theo từng row/nút. Có update permission thì hiện Edit trên mọi row. Quantity cần order update;
modal đổi status cần thêm product update. Backend tiếp tục kiểm tra lại trong transaction.

Add product của order chỉ chọn product active, nhãn không nối status. Inventory dùng tập lựa chọn riêng
cho Adjust Stock theo action permission; không còn lọc theo owner.
Role editor có bảng effective actions, nguồn grant (direct/custom binding/wildcard/legacy compatibility) ; không còn
scope selector.
Bảng này là snapshot phía server; sau thay đổi checkbox cần submit để tính lại. Wildcard không tạo explicit deny.

Chi tiết và validation: [06E report](../plans/dynamic_rbac/implementation.md#06e).

<a id="localization"></a>

## Extensible locales and themes

English (`en`) and Vietnamese (`vi`) are bundled. Language packs are discovered from JSON filenames; the language menu
is generated from that registry. There is no switch statement or hardcoded language list to update.

Use standard language codes: Japanese is `ja`, Russian is `ru`, Serbian is `sr` (`jp` and `rs` are country
abbreviations).
Region variants such as `pt-BR` are also supported.

### Add a language without rebuilding

Create a directory for your custom packs, then add a JSON file named after its language code. For example,
`locales/ja.json` can start with:

```json
{
  "name": "日本語",
  "direction": "ltr",
  "messages": {
    "Overview": "概要",
    "Products": "商品",
    "Customers": "顧客",
    "Orders": "注文",
    "Welcome back": "おかえりなさい",
    "Sign in to workspace": "ワークスペースにログイン",
    "This field is required.": "この項目は必須です。",
    "Use at most {max} characters.": "{max}文字以内で入力してください。"
  }
}
```

This is a starter example, not a complete Japanese translation. Missing strings fall back to readable English.
Use `internal/i18n/locales/vi.json` as the full reference for source keys, including validation, role labels and help
text.
Keep placeholders such as `{max}`, `{min}`, `{count}` and `{id}` intact.

Set the directory in your ignored `.env` file:

```dotenv
LOCALES_DIR=/var/www/html/go-project-simple/locales
```

Restart the application:

```sh
make run
```

The menu now includes 日本語 automatically. The same process works for `ru.json`, `sr.json`, or another language.
Custom files are loaded at server startup; changing them requires a restart, but no Go rebuild is required when running
a prebuilt binary. To bundle a language with the binary, add it under `internal/i18n/locales/` and run `make build`.

Each pack must have a native `name`, optional `direction` (`ltr` or `rtl`) and a `messages` object.
Malformed packs stop startup with an error. Unsupported language values are rejected by the preferences endpoint.
User-entered catalog/customer data is kept as entered; it is not translated.

### Preference storage

The topbar and login page provide language and light/dark controls. Signed-in preferences are stored on the user account
and survive a new session/device. Login-page preferences use HTTP-only cookies. Account preferences take precedence
once the user signs in. A removed/unavailable locale falls back to English.

`POST /preferences` validates supported locales, themes and CSRF before saving. Redirects are restricted to local paths.
The document receives `lang`, `dir` and `data-theme` before rendering, so choosing dark mode does not depend on a
JavaScript theme switch after page load. UI layout currently targets LTR languages; RTL packs set document direction
but should receive a separate layout review.

### Current web locations

Locale/theme updates are handled in `internal/modules/identity/preferences_controller.go`; cookie/user preference
resolution is shared
in `internal/web/shared/preferences.go`. Rendering and translation helpers are in `internal/web/shared/render.go`;
templates are embedded from `internal/web/view/templates`.

Credential and throttle errors use the existing English catalog keys, so both the 422 sign-in error and 429 retry
guidance translate correctly into Vietnamese.

### Data access: quản lý phạm vi bản ghi

Đã loại bỏ theo yêu cầu Tuan trong migration 0007: không còn owner/shared/assigned hoặc giới hạn từng bản ghi.
Hiện kiểm tra `HasPermission(code)` cho toàn resource/action; xem [RBAC hiện tại](../rbac/design.md#model).

### Orders: địa chỉ và bộ lọc — 05/11/2026

Form tạo đơn tự chọn địa chỉ mới nhất (ID giảm dần) của customer đang chọn; giữ lựa chọn hợp lệ khi
render lại 422. Autocomplete chỉ hiện địa chỉ thuộc customer đó. `+ Thêm địa chỉ mới` bật fieldset ngay
trong form nếu user có `catalog.customer_addresses:create`; địa chỉ được gắn vào customer được chọn
và commit cùng draft order. Backend vẫn kiểm tra ownership/quyền; lỗi tạo đơn rollback cả địa chỉ.
Không có primary-address field nên chưa tự suy luận địa chỉ ưu tiên theo nghiệp vụ khác.

Danh sách orders lọc bằng GET theo `status`, `customer_id`, `created_from`, `created_to` (tính ngày
UTC+7, bao gồm hết ngày kết thúc). Filter kết hợp bằng AND; được giữ trong pagination/page size.
Ngày hoặc ID không hợp lệ trả 422 thay vì bỏ filter. Mobile thu gọn panel để giữ chiều cao bảng;
validation errors tự mở panel. Desktop hiển thị panel; người dùng có thể đóng/mở thủ công.

CSS đã gom sidebar về layout, fields/error về validation, tách theme và hợp nhất các rule trùng.
Computed styles của 576 element/state comparisons khớp baseline light/dark, desktop/mobile,
sidebar expanded/collapsed; reduced-motion run cũng không có khác biệt. Đây là fixture comparison,
không thay cho kiểm tra mọi trang. Browser local với Redis bật đã kiểm tra tạo draft, đổi customer,
địa chỉ mới, filters, mobile table viewport và light/dark.
