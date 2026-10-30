# Request lifecycle — Go và SPA

Hợp nhất ngày 30/10/2026. Mục lục dưới đây là các phần trong cùng tài liệu.

- [Luồng Go: middleware → controller → render](#go-flow)
- [Theo dấu request Products và SPA](#request-trace)

<a id="go-flow"></a>

## Luồng xử lý web và request lifecycle trong Go

Project dùng `net/http`, `database/sql` và `html/template`. HTTP và use case được nhóm theo feature trong
`internal/modules`; model,
repository và web platform/shared nằm ở package riêng. Hướng dẫn file/dòng cho request Products và kỹ thuật SPA chi tiết
nằm
trong [Request trace và SPA](request-lifecycle.md#request-trace).

### 1. Từ process đến server

`cmd/web/main.go` xử lý flags/signal và gọi `run()` trong `cmd/web/run.go`: load config/locale/logger, mở một pool
PostgreSQL rồi gọi `server.New(cfg.HTTP, handler, logger).Run(ctx)`.
Migration và seed là lệnh riêng. `internal/web/view/assets.go` embed templates/static; `shared/render.go` parse template
một lần khi khởi động.

`server.NewHandler(cfg.HTTP, deps)` trong `internal/server/router.go` tạo `shared.Base{DB, Logger}` dùng chung; từng
nhóm đăng ký routes qua `RegisterRoutes(shared.Routes)`. Assets và health có file riêng; server không chứa CRUD object.

| Package                                | Trách nhiệm                                                                  |
|----------------------------------------|------------------------------------------------------------------------------|
| `modules/identity`                     | Login/session, registration, users, profile, preferences, roles, permissions |
| `modules/catalog`                      | CRUD và typed adapters cho 7 resource                                        |
| `modules/orders` / `modules/inventory` | Đơn hàng và tồn kho                                                          |
| `web/workspace`                        | Dashboard, settings                                                          |
| `web/middleware`                       | Header/CSRF/timeout, session, route authorization                            |
| `web/shared`                           | Request context, view model, fields, response helpers, render                |
| `web/view`                             | Embedded HTML templates và static assets                                     |

### 2. Các kiểu Go trong request

| Kiểu                  | Ý nghĩa                                                                            |
|-----------------------|------------------------------------------------------------------------------------|
| `http.Handler`        | Interface có `ServeHTTP(w,r)`; router, middleware và server ghép qua interface này |
| `http.HandlerFunc`    | Kiểu adapter biến hàm `func(w,r)` thành Handler                                    |
| `*http.Request`       | Method, URL/query, path values, cookie, body và context                            |
| `http.ResponseWriter` | Ghi headers, status và body gửi về client                                          |
| `context.Context`     | User/settings/CSRF và deadline/cancellation của request                            |
| `*sql.DB`             | Connection pool dùng chung, không phải một connection cố định                      |
| `*sql.Tx`             | Một transaction cho nhóm thao tác phải commit/rollback cùng nhau                   |
| `shared.Page`         | View model tổng hợp dữ liệu cho HTML, không phải entity của một table              |

### 3. Middleware: tạo từ trong ra ngoài, chạy từ ngoài vào trong

Router trả về:

```go
return middleware.Observe(log, auth.Protect(auth.Identify(shared.RouteErrors(mux))))
```

Một request protected chạy như sau:

```text
HTTP server
  → Observe (request ID, recovery, status/duration log)
  → Protect
  → Identify
  → RouteErrors / ServeMux
  → Require(permission)
  → Feature Controller
  → Feature use case (khi có nghiệp vụ/transaction) → typed Repository
  → shared.Base.Render → renderPage → template
  → ResponseWriter
```

Middleware có dạng `func(next http.Handler) http.Handler`:

```go
func (a *Controller) Identify(next http.Handler) http.Handler {
return http.HandlerFunc(func (w http.ResponseWriter, r *http.Request) {
// Đọc session, kiểm tra lỗi, đưa user/settings vào request context.
next.ServeHTTP(w, r)
})
}
```

`next.ServeHTTP` chuyển xử lý vào lớp bên trong. Nếu middleware ghi lỗi/redirect rồi return trước lời gọi này,
controller không chạy. Khi controller return, stack quay ngược ra middleware ngoài cùng; các defer cleanup chạy ở từng
lớp.

#### Protect

`web/middleware/security.go` đặt security/cache headers, lấy CSRF cookie, giới hạn body POST, gọi ParseForm và kiểm tra
CSRF. Nó tạo context timeout 20 giây, gắn CSRF rồi truyền request mới xuống dưới. Sai CSRF hoặc form quá lớn dừng trước
controller.

#### Identify

`web/middleware/identity.go` đọc session cookie và gọi interface `SessionResolver`, được server inject từ
`identity.Identity.Session`. Repository JOIN session/user/role và
đọc grants hiện tại. Session không tồn tại/hết hạn được xóa khỏi cookie; lỗi DB thật trả 500. User hợp lệ và workspace
settings được đặt trong context bằng các key có kiểu riêng trong shared.

Context là dữ liệu theo request, không phải biến global. `r.WithContext(ctx)` trả bản sao request chứa context mới.
Controller dùng `shared.CurrentUser(r)` để lấy user; repository dùng cùng `r.Context()` cho SQL, để query có thể hủy khi
deadline hết.

#### Router và Require

ServeMux chọn handler, gán path values như ID/code. CRUD resource wrapper gán thêm `resource=products`.
`Require(permission, handler)` trả một HandlerFunc: chưa đăng nhập thì redirect, thiếu quyền thì 403, hợp lệ mới gọi
controller.

Quyền route hiện vẫn là `read`, `profile`, `manage`, `admin`. Policy code `resource:action` trong catalog chưa tự động
bảo vệ route: route phải đăng ký đúng code khi triển khai feature tương ứng.

### 4. Controller → dữ liệu có kiểu → Page

Ví dụ `GET /products?page=1&page_size=10`:

1. `catalog.Controller.List` đọc pagination/query và UI metadata.
2. Typed adapter chọn ProductRepository, gọi List và Count theo cùng bộ lọc.
3. Repository scan thành `model.Product` có ID/price int64, BrandID nullable.
4. Adapter chuyển dữ liệu thành rows/cells cho component HTML; nhãn category/brand được đọc qua options repository.
5. Controller dựng `shared.Page{Kind: "list", Rows: ..., PageSize: 10}`; có thể lấy 11 rows để biết còn trang sau rồi
   chỉ render 10.
6. `shared.Base.Render` chuẩn bị dữ liệu liên quan nếu trang cần; `renderPage` format và execute HTML.

Controller đọc dữ liệu đơn giản có thể gọi repository trực tiếp. Feature use case được dùng khi có quy tắc nghiệp vụ
hoặc transaction, không tạo thêm lớp chỉ để chuyển tiếp mọi truy vấn.

### 5. Render và ghi response

`web/shared.Base.Render` gọi `page_data.go` để nạp role/permission options khi Page yêu cầu; sau đó `renderPage` trong
`web/shared/render.go` chỉ format dữ liệu đã có: CSRF/user/settings từ context, locale/theme, navigation, form fields,
bản dịch và notice.

```text
Page đã đủ dữ liệu
  → ExecuteTemplate("layout") vào bytes.Buffer
  → nếu lỗi: Fail → RenderError(500)
  → Content-Type: text/html; charset=utf-8
  → WriteHeader(status)
  → Write(buffer.Bytes())
```

Buffer tránh việc trả HTML thành công bị dở dang khi execute template lỗi. Phải đặt header trước WriteHeader/Write; lần
Write đầu nếu chưa đặt status sẽ mặc định 200. Sau khi headers đã gửi, không thể đổi status một cách đáng tin cậy.

Cây template trong `web/view/templates`:

```text
layouts/app.gohtml
  ├── auth/login.gohtml
  └── app shell
      ├── components/sidebar + header + mobile-navigation
      ├── page-header và alerts
      ├── page-content chọn theo Page.Kind
      │   ├── resources/list, form, detail
      │   └── pages/order, inventory, profile, users, roles, permissions, settings…
      └── footer
```

`html/template` tự escape giá trị thông thường. View nhận model.User không chứa password hash; field password không được
điền lại khi trả lỗi.

### 6. Các luồng mutation

#### CRUD catalog

`Create/Update → save → ValidateFields → typed decode → object repository`. Product và product_tags lưu trong cùng
transaction. Field lỗi trả 422; FK chặn xóa trả 409; thành công trả redirect 303. Số dùng int64, NULL được giữ ở entity;
map string chỉ ở biên form/view.

#### Account/RBAC

Identity controller gọi `identity.Accounts` hoặc `identity.RBAC`. `adminTransaction` khóa và kiểm tra lại quyền
actor trong transaction. Xóa role/permission dùng chung kiểm tra system/in-use nhưng giữ error riêng. Đổi
account/profile nhạy cảm thu hồi session; chặn tự demote/disable và bảo vệ admin cuối cùng.

#### Order/inventory

Controller order gọi orders.Service.CreateDraft/SetItem/Transition; inventory gọi inventory.Service.Adjust. Service mở
transaction, khóa order/balance và gọi object
repositories cùng một `*sql.Tx`. Giữ snapshot địa chỉ/tên/giá, idempotency, kiểm tra overflow và rollback toàn bộ khi
thiếu tồn. Không commit order rồi mới trừ stock bằng transaction khác.

### 7. Đăng nhập, 422 và 429

Login controller parse form → `identity.Identity.Login` → persistent email/IP throttle → kiểm tra password → NewSession
kiểm tra
lại credential version → cookie + 303. Session lưu digest token, có thời hạn 8 giờ.

- Thiếu input: 422, lỗi theo field.
- Sai email/password hoặc account không khả dụng: 422, alert toàn form với thông báo chung.
- Quá 8 lần/email hoặc 30 lần/IP trong cửa sổ 15 phút: 429 với Retry-After 900, thông báo retry. Không gán lỗi field
  khiến client chặn gửi lại cùng credentials sau khi hết hạn.
- `notice=signed-out` chỉ hiện ở GET thành công, không che lỗi POST.

Các thông báo dùng key locale đã có; frontend SPA nhận cả HTML 422/429 và hiển thị trang trả về.

### 8. Ranh giới Go và SPA

Lần tải đầu là document HTML bình thường. `frontend/src/app/navigation.ts` chặn link/form nội bộ, fetch HTML, dùng
DOMParser, thay nội dung body và cập nhật History API. Không có JSON API riêng cho các trang hiện tại.

`CatalogDesk.refresh()` hủy listeners của trang cũ qua AbortController rồi chạy lại initializer cho autocomplete, tags,
sidebar, numbers và validation. Trạng thái sidebar lưu trong localStorage; collapse ẩn toàn bộ brand và labels, giữ
toggle/icon; expand phục hồi chúng.

Định dạng số `1,234,567` chỉ ở UI; FormData gửi số nguyên không dấu phân cách. Backend tiếp tục validate lại và kiểm tra
quyền.

### 9. Lỗi, build và kiểm tra

RenderError dùng locale/theme và embedded template, không query DB. RouteErrors giữ matching/path values/Allow header
của ServeMux và thay trang 404/405 mặc định. Health check trả 503 khi DB không hoạt động.

```sh
make check
make build
make run
```

`make check` chạy frontend unit tests, vet và Go race tests. Database tests dùng TEST_DATABASE_URL với schema cô lập.
Assets được build vào `internal/web/view/static` rồi embed, nên cần restart process sau khi build để nhận CSS/JS mới.

Tham
khảo [MVC structure](README.md#modules), [database object map](database.md#object-map), [request trace](request-lifecycle.md#request-trace), [frontend](../frontend/README.md#frontend), [access control](../rbac/design.md#accounts).

#### Request sửa quantity của order item

Double-click quantity → component `frontend/src/components/order-items.ts` → kiểm tra số nguyên 1..10000 → POST
`/orders/{id}/quantity` qua middleware xác thực/quyền quản lý → `orders.Controller.Action` →
`orders.Service.UpdateItemQuantity` → transaction khóa đơn draft → `orders.orderTx.UpdateOrderItemQuantity` → tính lại
tổng → commit → redirect detail → render HTML → SPA thay body và khởi tạo lại editor. Giá đơn vị snapshot giữ nguyên;
item không tồn tại trả 404.

Quantity 0 bị từ chối bằng lỗi field, không xóa item. Luồng form thêm/cập nhật item cũ qua `SetItem` vẫn hỗ trợ 0 để chủ
động xóa. Lỗi sửa đơn không còn draft hiển thị ở cấp trang.

Modal Edit order item gửi POST `/products/{id}/status` → `order.Controller.ProductStatus` →
`orders.Service.UpdateOrderProduct`: khóa order, cập nhật quantity nếu có (chỉ draft), tính lại total và cập nhật
product status trong cùng transaction. Rollback toàn bộ khi lỗi; 422 render lại detail và mở modal với dữ liệu đã nhập.

#### Register

`GET /register` → `identity.Controller.RegisterForm` → shared Render → auth layout/register form. `POST /register` →
Protect (CSRF, body limit, timeout) → Identify → Register (normalize, validate, confirm password) → Accounts.Register
(IP throttle, hash, fixed viewer) → UserRepository.Create → users. Trùng email trả 422; throttled trả 429; thành công
303 về login với notice registered. Password không được lưu trong Page.Values. Người đã đăng nhập được redirect về
dashboard.

#### Load cấu hình Go

`cmd/web` / `cmd/seed` → `config.Load` → `config.LoadEnv` → đọc dotenv bằng godotenv → bổ sung biến chưa tồn tại vào
process → validate Config → kết nối PostgreSQL. Make chỉ gọi lệnh, không include `.env`. File được tìm từ working
directory lên đến module root; không có file vẫn chạy bằng process environment. Dùng nháy đơn để giữ nguyên ký tự `$`,
`#` trong password. Integration tests gọi cùng LoadEnv qua testutil.Database, chỉ dùng TEST_DATABASE_URL.

Hạ tầng chi tiết, config defaults và shutdown: [Server infrastructure](README.md#server). Observe không log query
string, body hay cookie; request ID được truyền trong context và header. Server chờ Shutdown hoàn tất trước khi CLI đóng
DB, bao gồm nhánh listener failure.

Luồng adjustment: server.NewHandler → inventory.Controller.RegisterRoutes → Require (manage) →
inventory.Controller.Adjust → inventory.Service.Adjust → repository.Transaction (kiểm tra warehouse/product) +
inventory.Transaction (idempotency lock, balance, movement) trên cùng tx → commit → 303 về
/inventory?notice=adjusted&warehouse_id=...&product_id=.... Order transition gọi inventory.Transaction trực tiếp trong
transaction order, không gọi Inventory.Service để tránh mở transaction lồng.

Inventory list nhận warehouse_id/product_id từ query string và filter tại modules/inventory/repository.go trước LIMIT

200. Frontend inventory-filters.ts đồng bộ scope với Adjust stock, chỉ refresh results để giữ delta/request key. POST
     lỗi giữ scope, thành công redirect về scope đã adjust. Filter không thay authorization; GraphWhere áp scope
     warehouse
     AND product ở backend từ 06C.

Ngày 29/10/2026, Identify load session theo user_roles → role_permissions, dedup permission union và giữ nguồn role
trong model.User.Roles. RoleName hiển thị các role được gán. User form roles[] → Accounts.SaveUser → lock
actor/effective admin check → user update + assignments replace + session revoke → commit. Query budgets vẫn Products 6,
login 10, Users 5, role-new 3; user có 17 roles không tăng query count. Ownership/row scope đã có ở 06C; granular
cutover và Redis
vẫn thuộc các bước sau.

### Backend data scopes — 06C (29/10/2026)

Đã loại bỏ theo yêu cầu Tuan trong migration 0007: không còn owner/shared/assigned hoặc giới hạn từng bản ghi.
Hiện kiểm tra `HasPermission(code)` cho toàn resource/action; xem [RBAC hiện tại](../rbac/design.md#model).

### Granular resolver và cutover — 06D

Session query tải mode và 54 action bindings cùng role/grant/scope snapshot. Require gọi User.Allows canonical action;
missing registered action/binding deny. Exact hoặc resource wildcard vẫn chịu scope của grant match. Chỉ compatibility
xét legacy_code; granular mode không dùng read/manage/admin/profile fallback. Identity routes đã dùng canonical actions;
admin mutations recheck governance và action trong transaction, last-admin invariant xét effective bindings.
/authorization có preview/rebind/checked cutover và audit. Không thêm query cho mỗi nút; UI từng row/action chờ 06E.
[Implementation và rollout](../plans/dynamic_rbac/implementation.md#06d).

Authorization UI: `Base.Render` → `preparePageData` → `prepareAuthorization` → batch `RecordDecisions` → template.
`Page.Can` dùng effective intent; record buttons dùng snapshot theo ID.
Xem [06E](../plans/dynamic_rbac/implementation.md#06e).

06F thêm optional Redis resolver trước route middleware; không cache business rows.
Xem [luồng cache và revoke](../plans/dynamic_rbac/implementation.md#06f).

<a id="request-trace"></a>

## Vòng đời request web và điều hướng SPA: file → dòng code → kết quả

Đối chiếu source sau khi nhóm web theo object, ngày 2026-10-28. Request mẫu: **GET /products?page=1&page_size=10** với
session hợp lệ và quyền `read`. Đây là trace từ source, không phải kết quả profiling. Khi code đổi số dòng, tìm theo tên
hàm ở bảng.

SPA sử dụng TypeScript biên dịch thành JavaScript, Fetch, DOMParser và History API. Go vẫn nhận từng HTTP request, kiểm
tra session/quyền, truy vấn database và trả HTML. `server.NewHandler(cfg.HTTP, deps)` là composition root; các
controller dùng chung một DB
pool qua `shared.Base`.

### 1. Chỉ chạy khi khởi động

| Source                                                                     | Công việc                                                     |
|----------------------------------------------------------------------------|---------------------------------------------------------------|
| [internal/web/view/assets.go:9](../../internal/web/view/assets.go:9)       | Embed templates/static khi build.                             |
| [internal/web/shared/render.go:68](../../internal/web/shared/render.go:68) | Parse templates một lần ở cấp package.                        |
| [cmd/web/run.go](../../cmd/web/run.go)                                     | Mở connection pool dùng chung.                                |
| [internal/server/router.go](../../internal/server/router.go)               | Tạo shared.Base và các controller, đăng ký routes/middleware. |
| [internal/server/server.go](../../internal/server/server.go)               | Tạo HTTP server và quản lý drain/shutdown.                    |

Chuỗi handler được lắp tại router:

```go
return middleware.Observe(log, auth.Protect(auth.Identify(shared.RouteErrors(mux))))
```

Wrapper được dựng từ trong ra ngoài, request chạy từ ngoài vào trong. Chỉ khi middleware gọi `next.ServeHTTP(w,r)` thì
lớp tiếp theo mới chạy. Nhánh lỗi ghi response và return sẽ kết thúc chuỗi ở đó.

### 2. Đường đi nhanh

```mermaid
sequenceDiagram
    participant B as Browser
    participant M as Middleware / Router
    participant C as catalog.Controller
    participant R as Typed repositories
    participant D as PostgreSQL
    participant V as shared.Render / templates
    B ->> M: GET /products?page=1&page_size=10
    M ->> R: Session và workspace settings
    R ->> D: Read user, grants, settings
    M ->> C: Require(read), resource=products
    C ->> R: Product.List + Count, category/brand options
    R ->> D: SELECT products LIMIT 11 OFFSET 0
    R -->> C: Typed records + count + labels
    C ->> V: Page chứa tối đa 10 rows và pagination
    V -->> B: HTTP 200 + HTML
    Note over B: SPA thay DOM, cập nhật URL và khởi tạo component
```

Observe chạy trước Protect: tạo X-Request-ID, recovery và log status/duration khi toàn bộ chuỗi
return. [observe.go](../../internal/web/middleware/observe.go).

### 3. Theo từng file và dòng code

| Bước | Source                                                                                                   | Hàm                         | Xử lý                                                                                   |
|------|----------------------------------------------------------------------------------------------------------|-----------------------------|-----------------------------------------------------------------------------------------|
| 1    | [internal/web/middleware/security.go:13](../../internal/web/middleware/security.go:13)                   | `middleware.Protect`        | Header, CSRF, parse POST và timeout; truyền context xuống handler.                      |
| 2    | [internal/web/middleware/identity.go:15](../../internal/web/middleware/identity.go:15)                   | `middleware.Identify`       | Đọc cookie, gọi `SessionResolver` được inject từ server; nạp User/settings vào context. |
| 3    | [internal/modules/identity/session.go:15](../../internal/modules/identity/session.go:15)                 | `Identity.Session`          | Đọc session thông qua typed SessionRepository.                                          |
| 4    | [internal/repository/session.go:14](../../internal/repository/session.go:14)                             | `SessionRepository.Session` | JOIN session/user/role, lấy grants hiện tại từ role_permissions.                        |
| 5    | [internal/repository/workspace.go:12](../../internal/repository/workspace.go:12)                         | `WorkspaceRepository.Get`   | Đọc settings trước handler; render không query lại.                                     |
| 6    | [internal/modules/catalog/routes.go](../../internal/modules/catalog/routes.go)                           | `resource route wrapper`    | SetPathValue(resource,products) cho route GET /products, qua Require(read).             |
| 7    | [internal/web/middleware/identity.go:40](../../internal/web/middleware/identity.go:40)                   | `middleware.Require`        | Lấy model.User từ context, kiểm tra exact grant read.                                   |
| 8    | [internal/modules/catalog/controller.go:24](../../internal/modules/catalog/controller.go:24)             | `catalog.Controller.List`   | Đọc page/page_size/q; dựng headers; gọi catalogList.                                    |
| 9    | [internal/web/shared/pagination.go:10](../../internal/web/shared/pagination.go:10)                       | `shared.Pagination`         | Giới hạn page và page size 10/20/50/100.                                                |
| 10   | [internal/modules/catalog/catalog_mapping.go:89](../../internal/modules/catalog/catalog_mapping.go:89)   | `catalogList`               | Chọn typed adapter của products, list/count rồi map cells theo tên field.               |
| 11   | [internal/modules/catalog/product_resource.go:36](../../internal/modules/catalog/product_resource.go:36) | `productResource`           | ProductRepository và mapping Product/form/view.                                         |
| 12   | [internal/repository/product.go:22](../../internal/repository/product.go:22)                             | `ProductRepository.List`    | Query products LIMIT 11 OFFSET 0, scan thành []model.Product.                           |
| 13   | [internal/repository/product.go:31](../../internal/repository/product.go:31)                             | `ProductRepository.Count`   | Count theo cùng search predicate.                                                       |
| 14   | [internal/web/shared/http.go:77](../../internal/web/shared/http.go:77)                                   | `shared.Base.Options`       | Gọi CatalogOptions để thay category/brand ID bằng nhãn trong table.                     |
| 15   | [internal/web/shared/page_data.go:10](../../internal/web/shared/page_data.go:10)                         | `shared.Base.Render`        | Chuẩn bị dữ liệu liên quan; products list không cần role/permission options.            |
| 16   | [internal/web/shared/render.go:68](../../internal/web/shared/render.go:68)                               | `renderPage`                | Đọc context, format Page, execute layout vào buffer; ghi status/HTML.                   |

Request đọc đơn giản gọi repository trực tiếp. Mutation order/inventory và account/RBAC dùng service để giữ transaction
và kiểm tra quyền nghiệp vụ. Các package controller không viết SQL.

### 4. Giá trị cần quan sát

```text
PathValue(resource) = products
page = 1; pageSize = 10; query = ""
Product.List args: query="", limit=11, offset=0
repository result: []model.Product, BrandID nullable, PriceVND int64
catalog adapter: []shared.Row, cells theo tên field
Page.Rows: tối đa 10 dòng, Next=2 nếu có dòng thứ 11
```

Products list thực hiện 6 query theo thứ tự: session → workspace settings → product list → product count → category
options → brand options. Không tải tags ở list và không query settings trong renderer. Sau response, các wrapper return
ngược ra ngoài; defer cancel trong Protect hủy request context.

### 5. HTML chạy qua những template nào?

Template không tự query DB; nó đọc `Page` đã được handler/render chuẩn bị.

| Thứ tự | Template / dòng                                                                                                                    | Vai trò                                                                                       |
|--------|------------------------------------------------------------------------------------------------------------------------------------|-----------------------------------------------------------------------------------------------|
| 1      | [internal/web/view/templates/layouts/app.gohtml:17](../../internal/web/view/templates/layouts/app.gohtml:17)                       | Tạo app shell; gọi sidebar, header, mobile navigation, page-header và alerts.                 |
| 2      | [internal/web/view/templates/layouts/app.gohtml:26](../../internal/web/view/templates/layouts/app.gohtml:26)                       | Gọi template `page-content` với cùng biến `Page`.                                             |
| 3      | [internal/web/view/templates/components/page-content.gohtml:3](../../internal/web/view/templates/components/page-content.gohtml:3) | Do `Kind="list"`, chọn template `resource-list`.                                              |
| 4      | [internal/web/view/templates/resources/list.gohtml:35](../../internal/web/view/templates/resources/list.gohtml:35)                 | Lặp `Page.Rows`, đọc từng ô và tạo các dòng bảng. Quyền manage quyết định hiển thị link Edit. |
| 5      | [internal/web/view/templates/resources/list.gohtml:87](../../internal/web/view/templates/resources/list.gohtml:87)                 | Gọi partial pagination.                                                                       |
| 6      | [internal/web/view/templates/partials/common.gohtml:30](../../internal/web/view/templates/partials/common.gohtml:30)               | Dựng page size, Previous/Next; dùng PageNumber/PageSize/Query/Next/Previous.                  |
| 7      | [internal/web/view/templates/layouts/app.gohtml:28](../../internal/web/view/templates/layouts/app.gohtml:28)                       | Render footer, hoàn tất khung HTML.                                                           |

### 6. Kỹ thuật SPA: browser gửi request và cập nhật trang như thế nào?

#### 6.1. Kiến trúc đang dùng

Ứng dụng dùng **SPA navigation trên HTML render bởi Go**. Frontend điều phối chuyển trang bằng JavaScript;
Go vẫn dựng HTML của trang đích bằng `html/template`. Vì vậy, một lần chuyển trang SPA vẫn chạy lại đầy đủ
middleware → quyền → handler → DB → template ở phần 3.

| Thành phần kỹ thuật                   | Vai trò trong ứng dụng                                                    | Vị trí source                                                              |
|---------------------------------------|---------------------------------------------------------------------------|----------------------------------------------------------------------------|
| TypeScript biên dịch thành JavaScript | Bắt click/submit bằng event delegation ở document; điều khiển điều hướng. | [frontend/src/app/navigation.ts:5](../../frontend/src/app/navigation.ts:5) |
| Fetch API                             | Gửi GET/POST cùng cookie session; nhận response HTML.                     | [frontend/src/app/navigation.ts:5](../../frontend/src/app/navigation.ts:5) |
| DOMParser                             | Parse HTML server trả về thành document tạm trong bộ nhớ.                 | [frontend/src/app/navigation.ts:5](../../frontend/src/app/navigation.ts:5) |
| DOM API                               | Đồng bộ title, locale/theme, attributes và thay nội dung body.            | [frontend/src/app/navigation.ts:5](../../frontend/src/app/navigation.ts:5) |
| History API                           | Cập nhật URL; Back/Forward fetch lại trang và khôi phục scroll.           | [frontend/src/app/navigation.ts:5](../../frontend/src/app/navigation.ts:5) |
| AbortController + revision            | Hủy GET trước khi có điều hướng mới; bỏ qua response cũ tới muộn.         | [frontend/src/app/navigation.ts:5](../../frontend/src/app/navigation.ts:5) |
| Lifecycle component                   | Thu hồi listener của trang cũ và khởi tạo tương tác cho DOM mới.          | [frontend/src/app/runtime.ts:10](../../frontend/src/app/runtime.ts:10)     |
| Go + html/template                    | Tạo HTML response sau khi kiểm tra quyền và lấy dữ liệu.                  | [internal/web/shared/render.go:68](../../internal/web/shared/render.go:68) |
| Build JavaScript                      | Ghép runtime và các module thành static/app.js, tải qua script defer.     | [frontend/build.ts:1](../../frontend/build.ts:1)                           |

Response phục vụ chuyển trang có `Content-Type: text/html`. Dữ liệu được Go đưa vào template rồi trả về
thành HTML; luồng này không gọi một API JSON riêng để JavaScript tự dựng toàn bộ bảng.

#### 6.2. Lần mở web đầu tiên và lần chuyển trang SPA

| Tình huống                            | Luồng thực tế                                                                                              |
|---------------------------------------|------------------------------------------------------------------------------------------------------------|
| Nhập URL hoặc refresh                 | Browser tải document HTML, CSS và bundle JavaScript. Bundle khởi tạo các component và listener điều hướng. |
| Click link nội bộ đủ điều kiện        | JavaScript chặn điều hướng mặc định, fetch HTML trang đích và cập nhật giao diện trong document đang mở.   |
| Thay page size hoặc gửi form tìm kiếm | Submit được chuyển thành GET query string, rồi dùng cùng hàm navigate().                                   |
| Back/Forward                          | popstate gọi navigate() với URL trong history; fetch lại HTML và khôi phục vị trí cuộn đã lưu.             |

Điểm bắt đầu tải bundle nằm
ở [internal/web/view/templates/layouts/app.gohtml:11](../../internal/web/view/templates/layouts/app.gohtml:11).
Thứ tự ghép module trong [frontend/build.ts:1](../../frontend/build.ts:1) là:

```text
runtime → autocomplete → tags → sidebar → forms → navigation
```

Các module đăng ký initializer trước. Khi module navigation chạy,
`CatalogDesk.refresh()` khởi tạo tương tác của trang đầu tiên rồi document được gắn listener điều hướng.

#### 6.3. Theo dấu một lần click link nội bộ

```mermaid
sequenceDiagram
    participant U as Người dùng
    participant N as navigation.js
    participant G as Go HTTP handlers
    participant D as DOM / History
    participant C as runtime.js / components
    U ->> N: Click link nội bộ
    N ->> N: Kiểm tra URL, preventDefault(), lưu scroll
    N ->> G: fetch GET, cookie session, Accept text/html
    G -->> N: Status + HTML đã render
    N ->> N: Kiểm tra response, DOMParser
    N ->> D: Cập nhật title, theme, body và URL
    N ->> C: CatalogDesk.refresh()
    C ->> C: Abort listener cũ, khởi tạo DOM mới
    N ->> D: Focus phù hợp / khôi phục scroll khi Back
    N -->> U: catalog:navigated, kết thúc loading
```

| Bước | File : dòng                                                                | Việc thực hiện                                                                                                   |
|------|----------------------------------------------------------------------------|------------------------------------------------------------------------------------------------------------------|
| 1    | [frontend/src/app/navigation.ts:5](../../frontend/src/app/navigation.ts:5) | Lấy link được click; kiểm tra target/download/native navigation và cùng origin, rồi preventDefault() ở dòng 216. |
| 2    | [frontend/src/app/navigation.ts:5](../../frontend/src/app/navigation.ts:5) | Gọi navigate(url.href); đây là điểm chuyển từ sự kiện UI sang luồng điều hướng.                                  |
| 3    | [frontend/src/app/navigation.ts:5](../../frontend/src/app/navigation.ts:5) | Tăng revision, lưu scroll của trang hiện tại, hủy request GET trước nếu còn chạy; bật trạng thái loading.        |
| 4    | [frontend/src/app/navigation.ts:5](../../frontend/src/app/navigation.ts:5) | fetch() gửi cookie qua credentials: same-origin, nhận HTML. **Backend bắt đầu chạy luồng ở phần 3 từ đây.**      |
| 5    | [frontend/src/app/navigation.ts:5](../../frontend/src/app/navigation.ts:5) | Đọc response.text(); kiểm tra revision để response cũ không ghi đè giao diện của lần điều hướng mới.             |
| 6    | [frontend/src/app/navigation.ts:5](../../frontend/src/app/navigation.ts:5) | DOMParser tạo document tạm; kiểm tra cấu trúc trang và origin của URL sau redirect.                              |
| 7    | [frontend/src/app/navigation.ts:5](../../frontend/src/app/navigation.ts:5) | Đồng bộ title, lang, dir, data-theme và attributes của body.                                                     |
| 8    | [frontend/src/app/navigation.ts:5](../../frontend/src/app/navigation.ts:5) | body.replaceChildren(...) thay các node giao diện bằng HTML mới.                                                 |
| 9    | [frontend/src/app/navigation.ts:5](../../frontend/src/app/navigation.ts:5) | pushState/replaceState đồng bộ URL mà không tạo một document navigation mới.                                     |
| 10   | [frontend/src/app/navigation.ts:5](../../frontend/src/app/navigation.ts:5) | Gọi CatalogDesk.refresh() sau khi DOM đã thay xong.                                                              |
| 11   | [frontend/src/app/navigation.ts:5](../../frontend/src/app/navigation.ts:5) | Khôi phục scroll khi Back/Forward; điều hướng mới đặt focus vào tiêu đề hoặc field lỗi 422.                      |
| 12   | [frontend/src/app/navigation.ts:5](../../frontend/src/app/navigation.ts:5) | Phát catalog:navigated với URL và status; finally bỏ trạng thái loading ở dòng 175.                              |

**Phạm vi cập nhật DOM hiện tại:** code thay các node con của `document.body`, bao gồm sidebar, header
và main. Document đang mở, runtime JavaScript và listener cấp document vẫn tồn tại. Các node component
được tạo lại từ HTML mới; không có bước diff từng component hoặc giữ nguyên mọi node giao diện.

#### 6.4. Tại sao phải khởi tạo lại component?

Sau `body.replaceChildren()`, các input/button/select trên trang cũ đã bị thay thế. Những tương tác như
autocomplete, tag picker, sidebar toggle và validation cần gắn với các node mới.

Tại [frontend/src/app/runtime.ts:10](../../frontend/src/app/runtime.ts:10),
`CatalogDesk.refresh()` làm ba việc:

1. Gọi `pageController.abort()` để thu hồi các listener đã đăng ký bằng signal của trang cũ.
2. Tạo AbortController mới cho vòng đời trang vừa render.
3. Chạy từng initializer đã đăng ký, truyền signal mới để component thiết lập tương tác.

Ví dụ listener validation cấp document dùng `{signal}` tại
[frontend/src/components/forms.ts:4](../../frontend/src/components/forms.ts:4). Listener gắn trực tiếp
trên node cũ sẽ mất cùng node;
listener cấp document cần được thu hồi rõ ràng để tránh xử lý lặp sau nhiều lần chuyển trang.

Sidebar lưu lựa chọn collapse vào localStorage, còn history lưu vị trí cuộn.
Code hiện tại không tự lưu toàn bộ dữ liệu form chưa submit khi người dùng chuyển sang trang khác.

#### 6.5. Form GET, POST, validation và theme

| Tương tác              | Luồng SPA                                                                                                                   | Vị trí source                                                                  |
|------------------------|-----------------------------------------------------------------------------------------------------------------------------|--------------------------------------------------------------------------------|
| Tìm kiếm / GET form    | FormData → URLSearchParams → gán url.search → navigate(url.href).                                                           | [frontend/src/app/navigation.ts:5](../../frontend/src/app/navigation.ts:5)     |
| Đổi page size          | Change của select gọi requestSubmit(); form GET không gửi page nên backend về trang 1, giữ q nếu có.                        | [frontend/src/components/forms.ts:4](../../frontend/src/components/forms.ts:4) |
| Form POST thông thường | Chụp dữ liệu và submitter vào URLSearchParams, khóa nút submit rồi fetch POST bằng navigate().                              | [frontend/src/app/navigation.ts:5](../../frontend/src/app/navigation.ts:5)     |
| Lỗi client             | Validation trên form chạy trước listener submit của document; khi có field lỗi, preventDefault() nên không gửi request.     | [frontend/src/components/forms.ts:4](../../frontend/src/components/forms.ts:4) |
| Lỗi server 422         | Render lại form bằng HTML server; giữ URL form đang mở, focus field lỗi. Nhánh POST lỗi không push URL của endpoint submit. | [frontend/src/app/navigation.ts:5](../../frontend/src/app/navigation.ts:5)     |
| POST thành công và 303 | Fetch theo redirect của server; response.url là URL trang kết quả để cập nhật giao diện/history.                            | [frontend/src/app/navigation.ts:5](../../frontend/src/app/navigation.ts:5)     |
| Chống submit lặp       | WeakSet submitting theo dõi form đang gửi, đồng thời khóa các nút submit.                                                   | [frontend/src/app/navigation.ts:5](../../frontend/src/app/navigation.ts:5)     |
| Đổi theme              | Nhánh data-theme-toggle gọi saveTheme(): cập nhật theme ngay, POST để lưu; lỗi thì khôi phục theme trước.                   | [frontend/src/app/navigation.ts:5](../../frontend/src/app/navigation.ts:5)     |

Nếu Tuan debug việc đổi page size, lần theo chuỗi này:

```text
autocomplete.choose()
  → select phát change
  → forms.js gọi requestSubmit()
  → navigation.js bắt submit GET
  → navigate() / fetch()
  → Go xử lý lại request danh sách
  → HTML mới → replaceChildren() → refresh()
```

Điểm chọn option
ở [frontend/src/components/autocomplete.ts:1](../../frontend/src/components/autocomplete.ts:1).
Ví dụ chọn 50 tạo `GET /products?page_size=50`; backend mặc định `page=1`.

#### 6.6. History, vị trí cuộn và xử lý lỗi

- [frontend/src/app/navigation.ts:5](../../frontend/src/app/navigation.ts:5): scrollState ()
  đọc scrollTop/scrollLeft của main và từng table-container.
- [frontend/src/app/navigation.ts:5](../../frontend/src/app/navigation.ts:5): rememberScroll () lưu các vị trí đó vào
  history.state.
- [frontend/src/app/navigation.ts:5](../../frontend/src/app/navigation.ts:5): popstate
  fetch lại trang theo URL history; restoreScroll () ở dòng 25 áp dụng vị trí đã lưu.
- [frontend/src/app/navigation.ts:5](../../frontend/src/app/navigation.ts:5):
  AbortController quản lý request fetch; revision loại response tới muộn. Cơ chế này không phải lệnh rollback
  transaction ở backend.
- [frontend/src/app/navigation.ts:5](../../frontend/src/app/navigation.ts:5): lỗi GET có
  thể fallback sang location.assign (); POST lỗi hiển thị thông báo và mở lại nút để người dùng quyết định gửi tiếp.

Các lần nhập URL/refresh, link ngoài origin, download, link/form có `data-native-navigation` và trường hợp
fallback vẫn có thể dùng điều hướng browser thông thường. Vì vậy, "không reload" áp dụng cho các lần
điều hướng nội bộ được lớp SPA xử lý thành công.

#### 6.7. Backend vẫn là nơi kiểm soát request

Cookie session đi theo fetch. Middleware `identify` vẫn lấy user và quyền, `require` vẫn kiểm tra RBAC,
POST vẫn phải qua CSRF và server validation. Ẩn nút hoặc validation JavaScript chỉ hỗ trợ giao diện;
request gửi trực tiếp đến endpoint cũng phải vượt qua cùng kiểm tra ở Go.

HTML và CSS/JavaScript là các response khác nhau. Khi chuyển trang SPA thành công, runtime đang chạy
được giữ lại và các initializer chạy lại; bundle không được tải/chạy lại như một lần refresh document.

#### 6.8. Cách Tuan tự kiểm tra SPA trong DevTools

1. Mở web, đăng nhập và mở DevTools → Network. Bật Preserve log để theo dõi các request.
2. Trong Console, chạy một lần:

```js
window.__spaTrace = {marker: 'same-document', timeOrigin: performance.timeOrigin};
document.addEventListener('catalog:navigated', event => console.log('SPA completed', event.detail));
```

3. Click menu nội bộ, tìm kiếm hoặc đổi page size. Trong Network, tìm request thuộc Fetch/XHR và xem
   tab Response: nội dung là HTML; sau khi cập nhật trang có event `catalog:navigated`.
4. Trong Console, kiểm tra:

```js
window.__spaTrace
performance.timeOrigin === window.__spaTrace?.timeOrigin
```

Marker còn và kết quả so sánh bằng `true` cho biết document/runtime chưa được tải lại trong lần thao tác đó.
Nếu refresh bằng browser, marker sẽ được tạo mới chỉ khi Tuan chạy lại đoạn Console.

5. Cuộn bảng, mở một trang khác rồi bấm Back để kiểm tra URL và vị trí cuộn được khôi phục.
6. Gửi form lỗi để phân biệt hai trường hợp: client chặn nên chưa có request, hoặc server trả HTML 422
   và giao diện hiển thị lỗi inline.

### 7. Các nhánh dừng request

| Trường hợp                             | Kết quả                                                 |
|----------------------------------------|---------------------------------------------------------|
| Session không hợp lệ hoặc hết hạn      | Require redirect 303 đến `/login`                       |
| Thiếu grant của route                  | HTTP 403                                                |
| Resource/ID không tồn tại              | HTTP 404                                                |
| Validation CRUD/profile/login thất bại | HTTP 422 và HTML chứa lỗi                               |
| Login vượt giới hạn                    | HTTP 429, Retry-After 900, thông báo retry riêng        |
| SQL/template lỗi                       | Fail log lỗi nội bộ và render 500 không lộ thông tin DB |

Lỗi login 422/429 có alert riêng, không bị field-summary JavaScript thay thế. Notice `signed-out` chỉ hiện khi GET thành
công; POST lỗi không mang thông báo đăng xuất cũ.

### 8. Breakpoint theo cấu trúc mới

1. [internal/web/middleware/security.go:13](../../internal/web/middleware/security.go:13) — `middleware.Protect`.
2. [internal/web/middleware/identity.go:15](../../internal/web/middleware/identity.go:15) — `middleware.Identify`.
3. [internal/modules/identity/session.go:15](../../internal/modules/identity/session.go:15) — `Identity.Session`.
4. [internal/repository/session.go:14](../../internal/repository/session.go:14) — `SessionRepository.Session`.
5. [internal/repository/workspace.go:12](../../internal/repository/workspace.go:12) — `WorkspaceRepository.Get`.
6. [internal/modules/catalog/routes.go](../../internal/modules/catalog/routes.go) — `resource route wrapper`.
7. [internal/web/middleware/identity.go:40](../../internal/web/middleware/identity.go:40) — `middleware.Require`.
8. [internal/modules/catalog/controller.go:24](../../internal/modules/catalog/controller.go:24) —
   `catalog.Controller.List`.
9. [internal/web/shared/pagination.go:10](../../internal/web/shared/pagination.go:10) — `shared.Pagination`.
10. [internal/modules/catalog/catalog_mapping.go:89](../../internal/modules/catalog/catalog_mapping.go:89) —
    `catalogList`.
11. [internal/modules/catalog/product_resource.go:36](../../internal/modules/catalog/product_resource.go:36) —
    `productResource`.
12. [internal/repository/product.go:22](../../internal/repository/product.go:22) — `ProductRepository.List`.
13. [internal/repository/product.go:31](../../internal/repository/product.go:31) — `ProductRepository.Count`.
14. [internal/web/shared/http.go:77](../../internal/web/shared/http.go:77) — `shared.Base.Options`.
15. [internal/web/shared/page_data.go:10](../../internal/web/shared/page_data.go:10) — `shared.Base.Render`.
16. [internal/web/shared/render.go:68](../../internal/web/shared/render.go:68) — `renderPage`.

Template/static hiện ở `internal/web/view`; URL `/static/...` giữ nguyên. Xem
thêm [MVC](README.md#modules), [mapping table](database.md#object-map), [frontend](../frontend/README.md#frontend).

Cấu hình được nạp trước request lifecycle: `config.Load()` tự đọc `.env` bằng Go (process environment có ưu tiên), rồi
mới mở DB và tạo router. Make không parse `.env`; `go run ./cmd/web` và binary chạy trực tiếp từ project root dùng cùng
cấu hình. Loader nằm tại [environment.go](../../internal/config/environment.go).

Multi-role update 29/10/2026: SessionRepository.Session trong bước Identify aggregate roles/grants qua user_roles trong
cùng một query, giữ provenance và union grants. users.role chỉ là primary display/compatibility, không là nguồn
effective quyền. User save là một transaction gồm assignment replacement và session revocation; no additional DB query
per rendered button. Data-scope enforcement đã có ở 06C; Redis theo phase 06F của Plan 06.

### Backend data scopes — 06C (29/10/2026)

Đã loại bỏ theo yêu cầu Tuan trong migration 0007: không còn owner/shared/assigned hoặc giới hạn từng bản ghi.
Hiện kiểm tra `HasPermission(code)` cho toàn resource/action; xem [RBAC hiện tại](../rbac/design.md#model).

### Granular resolver và cutover — 06D

Session query tải mode và 54 action bindings cùng role/grant/scope snapshot. Require gọi User.Allows canonical action;
missing registered action/binding deny. Exact hoặc resource wildcard vẫn chịu scope của grant match. Chỉ compatibility
xét legacy_code; granular mode không dùng read/manage/admin/profile fallback. Identity routes đã dùng canonical actions;
admin mutations recheck governance và action trong transaction, last-admin invariant xét effective bindings.
/authorization có preview/rebind/checked cutover và audit. Không thêm query cho mỗi nút; UI từng row/action chờ 06E.
[Implementation và rollout](../plans/dynamic_rbac/implementation.md#06d).

Render bổ sung bước `prepareAuthorization`: lấy actor hiện tại, gom action/record graph, kiểm tra scope trong một batch
SQL rồi truyền `RecordPermissions` vào template. Đây là presentation snapshot; middleware/service vẫn kiểm tra
authorization khi request thực hiện mutation.

06F: composition root inject `authorization.Resolver` khi có REDIS_URL. Identify → session/version gate PostgreSQL →
Redis snapshot hit hoặc bounded singleflight DB snapshot → request context. UI/backend dùng cùng User projection;
mutation transaction vẫn reload DB. [Chi tiết](../plans/dynamic_rbac/implementation.md#06f).
