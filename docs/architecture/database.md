# Database — object map và migrations

Hợp nhất ngày 30/10/2026. Mục lục dưới đây là các phần trong cùng tài liệu.

- [Object mapping theo bảng](#object-map)
- [Migration runner và lịch sử schema](#migrations)

## Data contracts cần giữ khi phát triển

- Hiện có **7 migration files `0001`–`0007`**, được embed vào binary. Web startup không tự migrate; `make migrate` là
  command riêng.
  Runner theo filename trong `schema_migrations`, một transaction cho pending migrations, chưa có content checksum hoặc
  automatic down.
- Không sửa/gộp migration đã apply; append migration mới. Không sửa tracking bằng tay để ép rerun. Binary cũ không biết
  file version mới
  không được dùng chạy migrate; binary rollback vẫn cần compatibility với grants/scopes/versions.
- Tiền VND và quantity dùng integer/int64; tổng đơn kiểm tra overflow. Không đổi sang float hoặc parse formatted UI text
  trực tiếp làm canonical amount.
- Một số business timestamps lịch sử lưu UTC text qua `BaseModeRecord`; session/audit/versions có typed timestamps
  riêng.
  Không coi mọi column thời gian đều là TIMESTAMPTZ hoặc đổi type trong refactor mapping mà không migration.
- Orders giữ snapshot address và item name/SKU/unit-price. Draft có thể sửa; confirm/cancel khóa order/balances, cập
  nhật stock và movements cùng transaction.
- `UpdateItemQuantity` nhận **1–10.000**; flow `SetItem` riêng dùng **0 để xóa item**. Positive item writes hiện đều yêu
  cầu product active.
  Không gộp hai semantics này khi làm UI/API mới.
- Inventory Adjust cần delta khác 0, product/warehouse active, balance không âm/overflow và idempotency key.
  Retry cùng key/payload giữ kết quả; cùng key khác payload bị từ chối. Không split balance và movement thành hai
  transactions.
- Per-record access metadata đã bỏ; grants áp dụng toàn resource. Audit lịch sử được giữ trong `authorization_audit`.
- `make seed` tạo demo data trong transaction, giữ user/password đã tồn tại; `make seed-reset` là destructive trên DB
  target.
  Không xem seed demo là business import hoặc production bootstrap policy.

Source: [migrations](../../migrations), [orders service](../../internal/modules/orders/service.go),
[inventory service](../../internal/modules/inventory/service.go), [seed](../../internal/seed/seed.go).

<a id="object-map"></a>

## Mapping database → object → xử lý request

Cập nhật sau khi identity feature được chuyển vào module. Schema giữ nguyên
tại [0001_initial_schema.sql](../../migrations/0001_initial_schema.sql); thay đổi tổ chức Go, không có migration mới.

### 1. Cấu trúc đã áp dụng

Project nhóm Controller và use case theo feature trong `internal/modules`; `internal/model` giữ entity/error contract,
`internal/repository` giữ SQL, còn templates là View. Xem [MVC và feature modules](README.md#modules) để theo dõi cấu
trúc và request mẫu.

Các model/repository catalog/order/inventory/settings tiếp tục chia file theo object. Account/session/RBAC cũng theo
cùng cách tổ chức này. `internal/security` chỉ có password hashing và policy codes.

- `identity.Identity` xử lý login/session; `identity.Accounts` và `identity.RBAC` sở hữu mutation riêng. Không có
  generic repository nhận form `[]any` theo vị trí.
- Controller chuyển form thành typed input; repository nhận entity/command có kiểu.
- Controller không chứa SQL. `shared.Base.Render` hiện vẫn gọi repository gián tiếp qua `page_data.go` để nạp
  role/permission options.
- Transaction mutation account/RBAC dùng chung `*sql.Tx`, kiểm tra lại quyền actor và thu hồi session theo cùng quy tắc
  trước refactor.

### 2. Mapping đủ 19 table

| Table / khóa                                         | Entity                                                                                             | Repository / nơi sở hữu SQL                                                                                                                                                | HTTP / UI                                                                                                                                                                                                                                                      |
|------------------------------------------------------|----------------------------------------------------------------------------------------------------|----------------------------------------------------------------------------------------------------------------------------------------------------------------------------|----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `categories` / `id`                                  | [model.Category](../../internal/model/category.go)                                                 | [CategoryRepository](../../internal/repository/category.go)                                                                                                                | [category_resource.go](../../internal/modules/catalog/category_resource.go), CRUD `/categories`                                                                                                                                                                |
| `brands` / `id`                                      | [model.Brand](../../internal/model/brand.go)                                                       | [BrandRepository](../../internal/repository/brand.go)                                                                                                                      | [brand_resource.go](../../internal/modules/catalog/brand_resource.go), CRUD `/brands`                                                                                                                                                                          |
| `tags` / `id`                                        | [model.Tag](../../internal/model/tag.go)                                                           | [TagRepository](../../internal/repository/tag.go)                                                                                                                          | [tag_resource.go](../../internal/modules/catalog/tag_resource.go), CRUD `/tags`                                                                                                                                                                                |
| `products` / `id`                                    | [model.Product](../../internal/model/product.go)                                                   | [ProductRepository](../../internal/repository/product.go); `ProductForShare` cho transaction                                                                               | [product_resource.go](../../internal/modules/catalog/product_resource.go), CRUD `/products`; product status trong [controller.go](../../internal/modules/orders/controller.go)                                                                                 |
| `product_tags` / (`product_id`,`tag_id`)             | [model.ProductTag](../../internal/model/product_tag.go)                                            | [product_tag.go](../../internal/repository/product_tag.go), lưu cùng product                                                                                               | Tag picker trong product form/detail, không CRUD độc lập                                                                                                                                                                                                       |
| `customers` / `id`                                   | [model.Customer](../../internal/model/customer.go)                                                 | [CustomerRepository](../../internal/repository/customer.go); `CustomerForShare`                                                                                            | [customer_resource.go](../../internal/modules/catalog/customer_resource.go), CRUD `/customers`                                                                                                                                                                 |
| `customer_addresses` / `id`                          | [model.CustomerAddress](../../internal/model/customer_address.go)                                  | [CustomerAddressRepository](../../internal/repository/customer_address.go); copy snapshot tại [CreateOrder](../../internal/modules/orders/transaction_repository.go)       | [customer_address_resource.go](../../internal/modules/catalog/customer_address_resource.go), CRUD `/customer_addresses`                                                                                                                                        |
| `warehouses` / `id`                                  | [model.Warehouse](../../internal/model/warehouse.go)                                               | [WarehouseRepository](../../internal/repository/warehouse.go); `WarehouseForShare`                                                                                         | [warehouse_resource.go](../../internal/modules/catalog/warehouse_resource.go), CRUD `/warehouses`                                                                                                                                                              |
| `orders` / `id`                                      | [model.Order](../../internal/model/order.go); `OrderDetail` là projection                          | [orders.Repository](../../internal/modules/orders/repository.go), [transaction_repository.go](../../internal/modules/orders/transaction_repository.go)                     | [controller.go](../../internal/modules/orders/controller.go), `/orders`, create/detail/items/confirm/cancel                                                                                                                                                    |
| `order_items` / (`order_id`,`product_id`)            | [model.OrderItem](../../internal/model/order_item.go); `OrderLine` thêm product status             | [item_repository.go](../../internal/modules/orders/item_repository.go), detail JOIN trong [orders/repository.go](../../internal/modules/orders/repository.go)              | Đi cùng order, không CRUD table riêng                                                                                                                                                                                                                          |
| `inventory_balances` / (`warehouse_id`,`product_id`) | [model.InventoryBalance](../../internal/model/inventory_balance.go)                                | [balance_repository.go](../../internal/modules/inventory/balance_repository.go), list JOIN trong [inventory/repository.go](../../internal/modules/inventory/repository.go) | GET/POST `/inventory`; cập nhật từ confirm/cancel order                                                                                                                                                                                                        |
| `inventory_movements` / `id`                         | [model.InventoryMovement](../../internal/model/inventory_movement.go)                              | [movement_repository.go](../../internal/modules/inventory/movement_repository.go)                                                                                          | Phát sinh từ adjust/confirm/cancel; không CRUD trực tiếp                                                                                                                                                                                                       |
| `roles` / `code`                                     | [model.Role](../../internal/model/rbac.go), thêm projection permissions/member count               | [RoleRepository](../../internal/repository/role.go)                                                                                                                        | [role_controller.go](../../internal/modules/identity/role_controller.go), role form và danh sách trong `/users`                                                                                                                                                |
| `permissions` / `code`                               | [model.Permission](../../internal/model/rbac.go), thêm số role sử dụng                             | [PermissionRepository](../../internal/repository/permission.go)                                                                                                            | [permission_controller.go](../../internal/modules/identity/permission_controller.go), CRUD `/permissions`                                                                                                                                                      |
| `role_permissions` / (`role_code`,`permission_code`) | [model.RolePermission](../../internal/model/rbac.go)                                               | [role_permission.go](../../internal/repository/role_permission.go); đọc trong roles/session và kiểm tra quyền tại `identity.Identity`/`identity.RBAC`                      | Checkbox trong role form; không CRUD riêng                                                                                                                                                                                                                     |
| `users` / `id`                                       | [model.Account](../../internal/model/user.go) đầy đủ cột; `model.User` là projection không có hash | [user.go](../../internal/repository/user.go), [account.go](../../internal/modules/identity/account.go); login/session trong identity module                                | [user_controller.go](../../internal/modules/identity/user_controller.go), [profile_controller.go](../../internal/modules/identity/profile_controller.go), login/logout; [preferences_controller.go](../../internal/modules/identity/preferences_controller.go) |
| `user_sessions` / `token_hash`                       | [model.UserSession](../../internal/model/user_session.go)                                          | [session.go](../../internal/repository/session.go); thu hồi session trong account/RBAC operations                                                                          | Cookie đăng nhập, identify middleware, logout                                                                                                                                                                                                                  |
| `login_attempts` / `key_hash`                        | [model.LoginAttempt](../../internal/model/login_attempt.go)                                        | [login_attempt.go](../../internal/repository/login_attempt.go), [login.go](../../internal/modules/identity/login.go)                                                       | `POST /login`, không CRUD admin                                                                                                                                                                                                                                |
| `workspace_settings` / `id=1`                        | [model.WorkspaceSettings](../../internal/model/workspace_settings.go)                              | [WorkspaceRepository](../../internal/repository/workspace.go)                                                                                                              | [settings.go](../../internal/web/workspace/settings.go); identify nạp settings vào request context                                                                                                                                                             |

`schema_migrations` là table kỹ thuật do [migrations.go](../../migrations/migrations.go) quản lý; không có domain CRUD.

Các query JOIN dùng chung được gom rõ ràng:

- [DashboardRepository](../../internal/repository/dashboard.go): số liệu, đơn gần đây, tồn kho thấp.
- [CatalogOptions](../../internal/repository/catalog_options.go): autocomplete options từ whitelist query cố định.
- [orders.Repository](../../internal/modules/orders/repository.go): read projection cho danh sách/detail/order lines.

Các projection `Row`, `Option`, `Dashboard`, `OrderDetail`, `OrderLine`, `model.User`, `Page` không phải entity của một
table. Struct quan hệ như ProductTag/RolePermission không bắt buộc có CRUD riêng; thao tác quan hệ thuộc product/role.

### 3. Một request lưu product

```text
POST /products/{id}
  → protect: parse form, CSRF, timeout
  → identify: session + settings vào context
  → router → require("manage")
  → catalog.Controller.Update → save
  → validate field → decodeProduct trong product_resource.go
      CategoryID/PriceVND: int64
      BrandID: *int64 (nil nếu để trống)
  → ProductRepository.Save(ctx, product, tagIDs)
      BEGIN
      UPDATE products (args lấy từ field của Product)
      replaceProductTags trên cùng *sql.Tx
      COMMIT
  → redirect /products
```

Đọc product:
`catalog.Controller.Edit/Detail → productResource → ProductRepository.Get → scanProduct → model.Product → productValues → form/view`.
List chuyển entity sang cells theo tên field UI, không theo thứ tự cột SQL.

Nếu tag không tồn tại, cả update product và thay thế tags rollback. `Category.Description` dùng `*string`,
`Product.BrandID` dùng `*int64`; NULL không bị mất ở tầng persistence.

### 4. Order/inventory và bảo toàn transaction

[orders/service.go](../../internal/modules/orders/service.go)
và [inventory/service.go](../../internal/modules/inventory/service.go) giữ kiểm
tra nghiệp vụ, mở transaction, commit/rollback. [repository.Transaction](../../internal/repository/transaction.go) nhận
chính `*sql.Tx` đó và cung cấp thao tác theo object, không mở transaction phụ.

```text
orders.Service.Transition
  → BEGIN
  → OrderForUpdate
  → CustomerForShare / WarehouseForShare
  → OrderItems (ORDER BY product_id)
  → ProductForShare
  → BalanceForUpdate → ChangeBalance → AddMovement
  → SetOrderStatus
  → COMMIT
```

Giữ nguyên khóa theo product order, chống oversell, idempotency adjustment, snapshot tên/giá và địa chỉ, kiểm tra
overflow, rollback toàn bộ khi thiếu tồn. Table catalog/order vẫn dùng timestamp TEXT; account/settings dùng time.Time
tương ứng TIMESTAMPTZ. Refactor không đổi schema hoặc permission đang bảo vệ route.

### 5. Dữ liệu trước khi render

`identify` nạp session và workspace settings cho request đã xác thực. `page_data.go` chuẩn bị role/permission options
nếu trang cần bằng repository. `renderPage` trong `render.go` nhận dữ liệu có sẵn, format và execute template; bản thân
hàm này không gọi DB.

SPA navigation vẫn nhận HTML từ Go và thay nội dung trang như trước. Không đổi URL hoặc hợp đồng form, validation 422,
redirect hay asset frontend.

### 6. Tests

Toàn bộ Go tests và fixture nằm tại [test/](../../test/README.md), chia theo security, architecture, i18n, migrations,
repository, seed, service-use-case regressions, web.

```sh
make check
make build
make test TEST_ARGS=./test/web/...
```

Test mới xác minh typed CRUD của đủ 7 resource qua HTTP; mapping nullable; product/tag rollback; xóa record không tồn
tại. Các test order lifecycle, cạnh tranh tồn kho, idempotency, RBAC/session, migration và seed tiếp tục chạy với
PostgreSQL test trong schema cô lập.

### Nhóm object ở tầng web

| Nhóm                | Object/trang sở hữu                                                            |
|---------------------|--------------------------------------------------------------------------------|
| `modules/identity`  | Login/logout, user, profile, locale/theme, role, permission và form phân quyền |
| `modules/catalog`   | Product, category, brand, tag, customer, customer address, warehouse           |
| `modules/orders`    | Order, order items, confirm/cancel, đổi product status từ order                |
| `modules/inventory` | Inventory balances và adjustment                                               |
| `web/workspace`     | Dashboard và workspace settings                                                |
| `web/middleware`    | Session, authorization và bảo vệ request                                       |
| `web/shared`        | View models, fields/metadata, response helpers và render                       |
| `web/view`          | Templates/static assets được embed                                             |

`server.NewHandler(cfg.HTTP, deps)` khởi tạo các controller với cùng một `shared.Base` và connection pool. Package
object không import lẫn
nhau; cùng dùng helpers ở `shared`.

Public registration: `identity/registration_controller.go` → `Accounts.Register` → `UserRepository.Create` (`users`,
fixed viewer role), `LoginAttemptRepository.Record` (`login_attempts`, prefix register-ip). Không thay đổi schema; không
tạo session cho đến khi đăng nhập.

PostgreSQL pool do `internal/database/postgres.go` khởi tạo từ DatabaseConfig; CLI giữ ownership/cleanup, server và
controller dùng chung pool. `internal/server` chỉ composition/lifecycle, không thêm SQL/domain table. Request Products
vẫn nằm trong budget 6 queries (đo bằng pgx tracer trong `test/web/query_budget_test.go`); kết thúc request không giữ
connection.

Module order sở hữu SQL của orders/order_items tại `internal/modules/orders/*repository.go`; model.Order/OrderItem/Draft
vẫn là canonical trong internal/model để renderer và các luồng khác không phải import HTTP module. `orders.orderTx`
nhúng repository.Transaction, chia sẻ cùng *sql.Tx với product/customer/warehouse operations và inventory.Transaction;
không mở transaction riêng khi chuyển trạng thái. Các helper Collect/ScanRows/Affected/TimestampSQL ở
repository/common.go được tái sử dụng giữa module và các repository hiện có.

Inventory balance/movement SQL thuộc `modules/inventory`. Order confirm/cancel dùng inventory.Transaction trên cùng *
sql.Tx với orders.orderTx; việc hết stock hoặc overflow rollback cả order status và mọi balance/movement. Adjustment giữ
advisory lock theo warehouse/idempotency key, row lock balance và unique movement như trước.

Inventory UI hỗ trợ filter warehouse_id/product_id trên GET /inventory; Repository.List áp dụng filter SQL trước giới
hạn 200 rows. Warehouse/product đã chọn được giữ sau adjustment và đồng bộ với form qua inventory-filters.ts.
Current-user authorization áp qua GraphWhere trước filter/LIMIT trong 06C; warehouse AND product phải thuộc scope. Query
filters không thay authorization.

Permission catalog được bổ sung metadata resource trong migration 0002, role editor nhóm theo resource từ catalog.
Xem [luồng Go migration](database.md#migrations). Không đổi grants tự động hoặc thêm bảng/owner trong migration này.

Bảng user_roles đã thêm bằng migration
0003: [model.UserRole](../../internal/model/user_role.go), [UserRoleRepository](../../internal/repository/user_role.go).
Trigger đồng bộ users.role → user_roles trong compatibility phase; session/guards đã đọc union từ user_roles, giữ
provenance từng role; users.role chỉ là primary compatibility/display.

Runtime 06B: UserInput.Roles → Accounts.SaveUser → UserRoleRepository.Replace trên cùng transaction với user
update/session revoke. SessionRepository trả RoleCodes/Roles và permission union; RoleRepository.Members/InUse tính theo
assignments. Current-user record scope đã enforce ở 06C (migration 0004).

### Object mapping bổ sung ở migration 0004

Đã loại bỏ theo yêu cầu Tuan trong migration 0007: không còn owner/shared/assigned hoặc giới hạn từng bản ghi.
Hiện kiểm tra `HasPermission(code)` cho toàn resource/action; xem [RBAC hiện tại](../rbac/design.md#model).

### Object mapping migration 0005

| Object               | Model                | Repository                                     |
|----------------------|----------------------|------------------------------------------------|
| authorization_policy | AuthorizationPolicy  | ResourcePermissionRepository (mode/cutover)    |
| resource_permissions | ResourcePermission   | ResourcePermissionRepository (bindings)        |
| rbac_role_allows     | SQL invariant helper | AccessRepository/UserRepository/RoleRepository |

SessionRepository tải bindings/mode trong một query. identity/policy.go sở hữu transaction orchestration/access
diff/audit,
không chứa SQL. Code-owned registry chỉ liệt kê executable actions; catalog/grants vẫn do DB quản lý.
Xem [06D](../plans/dynamic_rbac/implementation.md#06d).

UI decisions dùng permission gate trong `web/shared/authorization.go`, không query theo row. Cache versions vẫn do migration 0006 quản lý.

06F: users có authorization_version/authorization_epoch; authorization_policy có version/cache_epoch.
`SessionRepository.SessionState` đọc metadata/session/version; `AuthorizationSnapshot` đọc grants và versions cùng
statement. Trigger invalidation: migrations/0006_authorization_cache_versions.sql.

<a id="migrations"></a>

## Go quản lý migrations: ví dụ thêm permission resource

Migration mới: [0002_resource_permissions.sql](../../migrations/0002_resource_permissions.sql).
File này bổ sung 38 permission cho resource hiện có, không đổi grants/role assignments, không tạo bảng RBAC mới.
Nó dùng ON CONFLICT (code) DO NOTHING để giữ code/name/group mà admin có thể đã tạo trước đó.
Baseline [0001_initial_schema.sql](../../migrations/0001_initial_schema.sql) giữ nguyên.

### Luồng Go chạy migration

```text
make migrate
 → go run ./cmd/web -migrate
 → cmd/web/run.go: load .env/config, logger, pool
 → migrations.Apply: BEGIN
 → ApplyTx: advisory lock để serialize các migrator
 → CREATE schema_migrations IF NOT EXISTS
 → đọc các version đã apply một lần
 → đối chiếu mọi version với file SQL được embed trong binary
 → duyệt file theo tên tăng dần (0001, 0002, ...)
 → skip file đã có version
 → execute SQL file pending
 → insert version vào schema_migrations
 → COMMIT; CLI đóng pool và exit
```

SQL được embed qua `//go:embed *.sql`, không đọc từ filesystem runtime. `make migrate` compile source hiện tại;
nếu dùng binary có sẵn thì cần `make build` trước để binary chứa migration mới. Web startup không tự migrate.
Toàn bộ pending files chạy trong một transaction hiện tại: file sau lỗi thì SQL/tracking của các file pending trước
trong cùng lần chạy cũng rollback. Advisory lock không phải deploy lock; xem Plan 07 cho deployment.

### Tuan kiểm tra trên database local

Kết nối đúng database/schema trong DATABASE_URL bằng SQL client. Trước khi chạy:

```sql
SELECT version, applied_at
FROM schema_migrations
ORDER BY version;
SELECT count(*)
FROM role_permissions;
SELECT code, name, group_name
FROM permissions
WHERE code LIKE 'catalog.%'
ORDER BY code;
```

Chạy từ project root:

```sh
make migrate
```

Sau đó chạy lại các SELECT trên. Nếu DB trước đó chỉ có baseline, thêm một dòng `0002_resource_permissions.sql`;
permission catalog có thêm tối đa 38 code (ít hơn nếu admin đã tạo một số code trùng), số role_permissions không đổi.
Admin mở role form sẽ thấy các resource mới thành block; quyền mới chưa được role chọn sẽ vẫn unchecked.
Chạy `make migrate` lần thứ hai phải không nhân bản data hoặc tạo thêm version.

Trên database fresh hoàn toàn: runner apply lần lượt 0001, 0002, 0003, 0004 và 0005. Với dữ liệu baseline chưa tùy
chỉnh,
permissions có 62 rows, roles có 3 rows và role_permissions giữ 29 rows.
Không sửa version tracking bằng tay trên DB thật để ép chạy lại file; test upgrade có schema riêng cho mô phỏng đó.

### Bài học khi phát triển

- Tạo file nối tiếp theo version mới nhất (hiện tại `0006_...sql`) cho thay đổi sau; không sửa/gộp file đã apply trên
  môi trường dùng chung.
- Runner hiện theo dõi filename, chưa có checksum nội dung: sửa file đã apply không khiến runner chạy lại nó.
- Build SQL/auto-reload Air không thay thế bước apply migration. Không chạy seed-reset để thay cho migrate.
- Không có automatic down migration. Rollback binary cần schema tương thích; data restore là thao tác riêng có backup.
- Schema_migrations có version không tồn tại trong binary → runner báo lỗi trước khi execute file pending.
- Group UI dựa vào catalog query hiện có, không tạo thêm query mỗi block và không thay permission enforcement runtime.

### Validation

`test/migrations/migrations_test.go` kiểm tra fresh + repeat, simulated upgrade từ baseline, giữ custom metadata/grants
và history mismatch. Tests dùng PostgreSQL schema cô lập qua TEST_DATABASE_URL. HTTP tests kiểm tra role grouping/422;
frontend tests kiểm tra group check-all, partial state, locked grants và SPA listener cleanup.

```sh
make test TEST_ARGS=./test/migrations
make check build
```

### Migration 0003: user_roles đã được tạo

[0003_user_roles.sql](../../migrations/0003_user_roles.sql) tạo user_roles (user_id,role_code,assigned_at), primary key
cặp,
FK user cascade, FK role restrict, index role_code. Backfill từng users.role thành assignment; khóa ghi users trong
transaction để không có insert/update lọt giữa backfill và cài trigger.

Trigger users_sync_legacy_role phản chiếu user INSERT và UPDATE role vào user_roles; đổi primary role xóa mapping
primary cũ, giữ assignment khác. Seeder/registration/admin CRUD hiện có được đồng bộ mà không cần đổi API.
UserRole model và UserRoleRepository map bảng mới theo convention object/table hiện tại.

Schema 0003 đã được runtime 06B sử dụng từ 29/10/2026: session/guards đọc tất cả user_roles; user UI chọn nhiều role.
users.role chỉ là primary role cho tương thích/hiển thị. Admin save update primary trước rồi Replace assignments trong
cùng transaction và revoke sessions. Ghi trực tiếp DB bỏ qua app guard/session revocation, nên dùng admin UI.
Không sửa migration 0003 đã apply; phase runtime này không cần thêm migration. Rollback về binary chỉ hiểu role đơn
không bảo toàn quyền sau khi có secondary assignments. Data scope đã có ở 0004/06C; wildcard/bindings đã có ở 0005/06D;
Redis theo phase 06F.

Đã apply vào DB local catalog-desk trong lượt này. Để Tuan xem data:

```sql
SELECT version, applied_at
FROM schema_migrations
ORDER BY version;
SELECT u.id, u.email, u.role AS primary_role, ur.role_code, ur.assigned_at
FROM users u
         JOIN user_roles ur ON ur.user_id = u.id
ORDER BY u.id, ur.role_code;
```

Chạy make migrate lần nữa sẽ skip 0003. Không thay đổi users/passwords/sessions hoặc role_permissions khi backfill.
Tests upgrade mô phỏng DB chỉ có 0002, verify đủ assignments, duplicate/FK/cascade và trigger khi user đổi primary role.

### Migration 0004: record scopes và audit

Đã loại bỏ theo yêu cầu Tuan trong migration 0007: không còn owner/shared/assigned hoặc giới hạn từng bản ghi.
Hiện kiểm tra `HasPermission(code)` cho toàn resource/action; xem [RBAC hiện tại](../rbac/design.md#model).

### Migration 0005: expand granular authorization

Thêm authorization_policy, resource_permissions (54 actions), effective-admin SQL helper và constraint hỗ trợ wildcard.
16 permission definitions identity được thêm bằng ON CONFLICT DO NOTHING, không đổi custom labels/grants/users.
Mode khởi đầu compatibility. Cutover là thao tác service/UI riêng có access diff, không nằm trong migration.
FK chặn delete bound permission; seed-reset biết tables/function mới. Sau cutover không rollback binary unscoped/legacy.
Xem [runbook 06D](../plans/dynamic_rbac/implementation.md#06d).

06F bổ sung migration additive `0006_authorization_cache_versions.sql` (không sửa 0005): user/global versions, epochs và
triggers. Chạy `make migrate` trước khi bật
REDIS_URL. [Cache migration/restore notes](../plans/dynamic_rbac/implementation.md#06f).


### Migration 0007 — permission-only

[0007](../../migrations/0007_permission_only_authorization.sql) drop synchronization triggers/function, record_access,
record_assignments và data_scope; giữ business rows, users, role/permission assignments, bindings và authorization_audit.
Rotate cache_epoch/version cùng transaction. Tests [upgrade preservation](../../test/migrations/permission_only_test.go)
kiểm tra grants/counts/audit giữ nguyên và schema metadata đã bỏ; record create không còn side-table writes.
Đây là contract migration có chủ đích; binary cũ phụ thuộc các bảng/cột đã drop không phải rollback target hợp lệ.


Xác nhận local 30/10/2026 13:17 (+07): `make migrate` thành công với migration set 0001–0007.
`make check build` pass; preservation/upgrade tests chạy trên schema PostgreSQL cô lập. Không reset/seed lại DB ứng dụng.
