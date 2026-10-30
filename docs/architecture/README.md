# Architecture — cấu trúc và server lifecycle

Hợp nhất ngày 30/10/2026. Mục lục dưới đây là các phần trong cùng tài liệu.

- [Kiến trúc hiện tại](#overview)
- [MVC và feature modules](#modules)
- [Server, config và tài nguyên](#server)

<a id="tech-stack"></a>

## Tech stack và boundaries hiện tại

Versions dưới đây lấy từ `go.mod`, `package.json` và `package-lock.json` ngày 30/10/2026, không phải yêu cầu tự nâng cấp
lên bản mới nhất.

| Layer           | Công nghệ / dependency                                           | Vai trò                                                                                                    |
|-----------------|------------------------------------------------------------------|------------------------------------------------------------------------------------------------------------|
| Backend         | Go **1.26.0**, `net/http`, `html/template`, `log/slog`           | Router/HTTP, SSR, structured request logs                                                                  |
| SQL             | `database/sql` + `pgx/v5` **5.11.0**                             | Typed repositories/parameterized SQL; không dùng ORM                                                       |
| Storage         | PostgreSQL trên host                                             | Business rows, sessions, rate limits, RBAC/catalog/audit; version server không được pin trong source |
| Cache           | `go-redis/v9` **9.17.3**, `x/sync` **0.24.0**                    | Optional snapshots, singleflight/bounded DB fallback; không dùng Redis thay business DB                    |
| Password/config | `x/crypto` **0.58.0**, `godotenv` **1.5.1**                      | Argon2id, legacy PBKDF2 verify, Go dotenv parsing                                                          |
| Frontend        | TypeScript **7.0.2**, Tailwind/CLI **4.3.3**, esbuild **0.28.2** | Strict typecheck, component behavior, CSS và bundle; versions được lock bằng npm lockfile                  |
| Tooling         | Node **>=24**, npm; Make; Air tùy chọn                           | Build/test assets và rebuild development; Node không cần ở app runtime                                     |
| Testing         | Go testing/race/vet, Node test runner                            | PostgreSQL schemas/Redis subprocess cô lập; tests nằm dưới `test/`                                         |

Source: [go.mod](../../go.mod), [package.json](../../package.json), [lockfile](../../package-lock.json),
[Makefile](../../Makefile), [.env.example](../../.env.example), [.air.toml](../../.air.toml).

`cmd/web/run.go` là application composition root: config → logger/locales → PostgreSQL → optional Redis/resolver → HTTP
server.
`internal/server/router.go` compose HTTP handlers/routes. `cmd/seed` là command riêng, không chạy trong web startup.
Không có Gin/GORM/JWT, frontend framework hoặc Node server runtime trong kiến trúc hiện tại.

| Business boundary      | Ownership                                                                                        |
|------------------------|--------------------------------------------------------------------------------------------------|
| `modules/catalog`      | Categories/brands/tags/products/customers/addresses/warehouses, form/table adapters              |
| `modules/orders`       | Draft, items/quantity, confirm/cancel, snapshot prices/address, coordinate inventory transaction |
| `modules/inventory`    | Stock adjustment, balances/movements và idempotency                                              |
| `modules/identity`     | Login/register/profile/preferences, users/roles/permissions, bindings/cutover và Data access     |
| `web/workspace`        | Dashboard/settings; chưa cần module riêng cho scope nhỏ                                          |
| `model` / `repository` | Canonical entities/contracts và SQL theo object dùng chung; không copy entity vào từng module    |

### Request và resource lifecycle

`Observe → Protect → Identify → route/Require → controller → service/repository → shared render → HTML`.
Assets và health cùng qua outer middleware; Identify bỏ session lookup cho `/static/` và `/healthz`.
Business mutations refresh authorization trong SQL transaction; UI cache/snapshot không bỏ qua bước này.
Server chờ graceful shutdown trước khi đóng pool; connection limits tính **theo process**, cần cộng tất cả instances khi
sizing.

### Workflow local và configuration

`npm ci` → chuẩn bị PostgreSQL development/test riêng → copy `.env.example` và chỉnh giá trị → `make migrate` →
`make seed` khi cần demo → `make run` hoặc Air. Không chạy seed/reset cho DB có data cần giữ.

- `make run` build assets rồi `go run`; `make build` build assets + `bin/web`.
- `make css-watch` chỉ build CSS; cần rebuild/restart Go để embed bản mới. Air dùng `make build`, loại generated assets
  khỏi watch loop.
- Go tìm `.env` gần nhất khi đi lên tới module root. Process env thắng cả khi rỗng; chạy binary ngoài checkout cần cấp
  env rõ ràng.
- `DATABASE_URL` bắt buộc; `TEST_DATABASE_URL` dành riêng tests. Password chứa `$`, `#`, khoảng trắng nên đặt trong
  single quotes của dotenv.
  Seed chỉ tạo user còn thiếu, không tự đổi password user đã có khi sửa `DEMO_PASSWORD`.
- Default HTTP `127.0.0.1:8080`; request timeout 20s, write 30s, health 2s, startup 30s, shutdown 10s.
- PostgreSQL pool mặc định max-open 10/max-idle 5; lifetime 30m/idle 5m. Redis khi bật: pool 10, timeout 100ms,
  max concurrent snapshot loads 4, load timeout 2s, TTL 10m + jitter, max snapshot 1 MiB.
- `/healthz` kiểm tra PostgreSQL, không chứng minh Redis/authorization/all business flows đang khỏe.
  `/authorization/cache` chỉ đăng ký khi cache resolver được inject và cần quyền `identity.rbac:manage`.

Thông số đầy đủ do [config](../../internal/config) validate; không kéo dài timeout hoặc tăng pool theo cảm tính.

<a id="overview"></a>

## Architecture overview

Catalog Desk dùng Go net/http, HTML templates với SPA navigation, database/sql + pgx và PostgreSQL local.
Server composition/lifecycle nằm trong internal/server; config, DB pool và logging có package riêng.
Feature modules identity/catalog/orders/inventory giữ routes/controllers/use cases; repositories sở hữu SQL và models
mapping theo object/table. Authorization snapshot giữ role/grant provenance, mode và action bindings.
UI resolver thống nhất đã có ở 06E; Redis snapshot cache/version/invalidation đã có ở 06F. Benchmark và staging
readiness theo 06G.

### Tài liệu hiện tại

- [MVC và ranh giới package](README.md#modules)
- [Database object map](database.md#object-map)
- [Server/config/pool/lifecycle](README.md#server)
- [Luồng web và SPA](request-lifecycle.md#go-flow)
- [Request lifecycle thuần Go](request-lifecycle.md#request-trace)
- [Kiến trúc và performance Go web](../performance/overview.md#principles)
- [RBAC design](../rbac/design.md#model)
- [Plan server infrastructure](../plans/server_infrastructure/completed-refactors.md#plan-01)

[Documentation home](../README.md)

06F: optional Redis authorization snapshot resolver được compose trong cmd/web, với DB-version gate và transaction
recheck. [Implementation/runbook](../plans/dynamic_rbac/implementation.md#06f).

<a id="modules"></a>

## MVC và cấu trúc theo feature

Catalog Desk dùng MVC nhẹ trên `net/http`, `html/template`, `database/sql` và PostgreSQL. Controller nhận HTTP, feature
module điều phối use case, repository sở hữu SQL theo bảng, `model` giữ entity/input/error contract canonical, còn
`web/shared` chuẩn bị và render view. Không thêm framework MVC.

### Cây thư mục hiện tại

```text
internal/
  config/                     # typed HTTP/database/logging settings và dotenv
  database/postgres.go        # pool constructor, Ping và cleanup
  logger/                     # slog constructor
  server/                     # composition root, routes, lifecycle, health/assets
  modules/
    catalog/                  # CRUD controllers/routes và typed form/table adapters
    identity/                 # login/session/account/profile/user và RBAC
    orders/                   # order HTTP, use case và repository SQL
    inventory/                # adjustment HTTP, use case và repository SQL
  model/                      # entity, typed inputs, RuleError và identity errors
  repository/                 # SQL theo table, scanner và transaction adapters dùng chung
  security/                   # password hashing và permission policy code
  web/
    middleware/               # Protect, Identify, Require, observe
    shared/                   # context, Page, response, form metadata và renderer
    workspace/                # dashboard và workspace settings
    view/                     # embedded templates/static assets
```

`internal/service` và `internal/web/account`/`internal/web/access` đã được gom vào `internal/modules/identity`.
Repository và entity không bị copy sang module. `server.NewHandler` đăng ký mỗi feature bằng `RegisterRoutes`; module
không import ngược composition root.

### Permission-only authorization

Runtime không còn Data access; `User.HasPermission` là public gate, `Require`/`Page.Can`/transaction refresh dùng cùng API.
`repository.PermissionPredicate` và `ResourcePredicate` áp action gate cho list/detail/count/options/dashboard; không query per-row ACL.
Model scopes và row access tables đã bỏ bởi migration 0007; Redis snapshot schema 2/namespace permission-2.

### Tra cứu theo luồng nghiệp vụ

| Luồng                       | HTTP boundary                                                                                                                                                                                                                                                    | Use case                                                                                                                                                                   | SQL/data                                                                                                                                                         |
|-----------------------------|------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|----------------------------------------------------------------------------------------------------------------------------------------------------------------------------|------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| Login/logout/session        | [session_controller.go](../../internal/modules/identity/session_controller.go), [middleware/identity.go](../../internal/web/middleware/identity.go)                                                                                                              | [login.go](../../internal/modules/identity/login.go), [session.go](../../internal/modules/identity/session.go)                                                             | [user.go](../../internal/repository/user.go), [session.go](../../internal/repository/session.go), [login_attempt.go](../../internal/repository/login_attempt.go) |
| Đăng ký/profile/preferences | [registration_controller.go](../../internal/modules/identity/registration_controller.go), [profile_controller.go](../../internal/modules/identity/profile_controller.go), [preferences_controller.go](../../internal/modules/identity/preferences_controller.go) | [registration.go](../../internal/modules/identity/registration.go), [account.go](../../internal/modules/identity/account.go)                                               | UserRepository, SessionRepository, LoginAttemptRepository                                                                                                        |
| Quản lý user                | [user_controller.go](../../internal/modules/identity/user_controller.go)                                                                                                                                                                                         | `Accounts.SaveUser` trong [account.go](../../internal/modules/identity/account.go)                                                                                         | UserRepository, RoleRepository, SessionRepository                                                                                                                |
| Role/permission             | [role_controller.go](../../internal/modules/identity/role_controller.go), [permission_controller.go](../../internal/modules/identity/permission_controller.go)                                                                                                   | [role.go](../../internal/modules/identity/role.go), [permission.go](../../internal/modules/identity/permission.go), [access.go](../../internal/modules/identity/access.go) | RoleRepository, PermissionRepository, RolePermissionRepository, AccessRepository                                                                                 |
| Catalog CRUD                | Controller/routes và typed adapters trong [modules/catalog](../../internal/modules/catalog)                                                                                                                                                                      | Validation ở HTTP boundary; repository điều phối typed save                                                                                                                | Các repository theo object trong `internal/repository`                                                                                                           |
| Orders                      | Controller/use case trong [modules/orders](../../internal/modules/orders)                                                                                                                                                                                        | `orders.Service`                                                                                                                                                           | Order repositories; dùng `inventory.Transaction` trên cùng transaction                                                                                           |
| Inventory                   | Controller/use case trong [modules/inventory](../../internal/modules/inventory)                                                                                                                                                                                  | `inventory.Service.Adjust`                                                                                                                                                 | Balance/movement repositories; typed transaction adapter                                                                                                         |
| Workspace                   | [web/workspace](../../internal/web/workspace)                                                                                                                                                                                                                    | Dashboard/settings use case còn nhỏ                                                                                                                                        | DashboardRepository, WorkspaceRepository                                                                                                                         |

### Luồng mutation RBAC

```text
POST /roles/{code}
  → Protect → Identify → Require(admin)
  → identity.Controller.RoleSave: validate form
  → identity.RBAC.SaveRole
      → BEGIN
      → lock actor và kiểm tra grant admin hiện tại
      → validate permissions + role constraints
      → RoleRepository.Save
      → RolePermissionRepository.Replace
      → COMMIT
  → 303 redirect hoặc render 422/403
```

Các mutation user/role/permission dùng chung transaction guard, khóa actor và xác minh quyền ở trong transaction. Update
credential/account thu hồi session cùng transaction. `middleware.Identity` không tạo concrete service; server inject
`identity.Identity` qua `middleware.SessionResolver`.

### Quy tắc ownership

- `model` không import repository, module hoặc web. `model.RuleError` và các sentinel identity errors là contract độc
  lập.
- `repository` chứa SQL và scan mapping theo table; module dùng repository typed, không truyền table/args tùy ý từ form.
- `modules/identity` sở hữu use case và HTTP routes/controllers cho account/session/RBAC. Identity hiện là một module vì
  các thao tác admin chia sẻ transaction lock/policy.
- `modules/orders` sở hữu transaction order; `modules/inventory` cung cấp `Transaction{Tx}` dùng lại transaction hiện
  có.
- `web/middleware` nhận interface cần thiết và không import feature module. `web/shared` không import application
  service.
- `web/shared.Base.Render` hiện vẫn chuẩn bị một số permission/role page data qua repositories. Việc chuyển toàn bộ data
  loading ra khỏi shared chưa thuộc plan 05.
- `workspace` vẫn là package web nhỏ; không tạo module chỉ để khớp cây thư mục API tham khảo.

### Tests và docs

Go tests nằm trong `test/`. Identity lifecycle/concurrency tests hiện ở `test/service` và HTTP tests ở `test/web`;
architecture boundaries ở `test/architecture`. Test database dùng `TEST_DATABASE_URL` và schema cô lập.

```sh
make check build
make test TEST_ARGS=./test/service/...
make test TEST_ARGS=./test/web/...
```

Đối chiếu table tại [Database object map](database.md#object-map), RBAC
tại [Accounts và access control](../rbac/design.md#accounts) và [Security policy](../security/policy.md), request Go
tại [Luồng Go](request-lifecycle.md#go-flow). Plan triển
khai: [Plan 05](../plans/server_infrastructure/completed-refactors.md#plan-05).

Multi-role 06B: identity user controller nhận roles[], account use case normalize/dedup/validate và replace assignments
trong admin transaction. SessionRepository aggregate mọi assigned role/grant trong một query, model.User giữ provenance
Roles và Permissions union. AccessRepository/ActiveAdminCount kiểm tra quyền hiệu lực thay vì role name/primary role.
Data scope đã enforce ở 06C; unified UI resolver theo phase 06E trong Plan 06.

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

`internal/authorization` sở hữu Redis adapter và session snapshot resolver (model/repository/config); không phụ thuộc
HTTP. Composition root inject resolver vào middleware qua server.Dependencies.Authorization. SQL vẫn trong repository;
mutation services không dùng cache.

<a id="server"></a>

## Server, config và tài nguyên dùng chung

Catalog Desk giữ `net/http`, Go templates/SPA HTML, database/sql + pgx, cookie session và RBAC. Server tổ chức theo cùng
trách nhiệm hạ tầng của task-manager-go; không chuyển sang Echo/JWT hoặc thêm Redis.

### File và ownership

| File/package                                                                       | Trách nhiệm                                                                        |
|------------------------------------------------------------------------------------|------------------------------------------------------------------------------------|
| [cmd/web/main.go](../../cmd/web/main.go)                                           | Flags và signal; chỉ exit sau khi run() cleanup                                    |
| [cmd/web/run.go](../../cmd/web/run.go)                                             | Load config/logger/locale, mở DB, migrate hoặc chạy server, đóng pool              |
| [cmd/seed/run.go](../../cmd/seed/run.go)                                           | Seed/reset với pool và timeout; không mở listener                                  |
| [config](../../internal/config)                                                    | Dotenv và typed HTTP/Database/Logging config; Validate trước khi mở tài nguyên     |
| [database/postgres.go](../../internal/database/postgres.go)                        | Pool settings, bounded Ping theo context của caller; close-on-failure, giữ lỗi gốc |
| [logger](../../internal/logger/logger.go)                                          | slog text/JSON, level filter, ghi đồng bộ; không goroutine theo log                |
| [server/server.go](../../internal/server/server.go)                                | Listener và HTTP lifecycle; không mở hoặc đóng DB                                  |
| [server/router.go](../../internal/server/router.go)                                | Dependencies, controller composition và middleware                                 |
| [server/assets.go](../../internal/server/assets.go)                                | Đọc embedded assets khi dựng handler, giữ URL/favicon hiện có                      |
| [server/health.go](../../internal/server/health.go)                                | `/healthz`, Ping DB có timeout riêng, 503 khi DB không sẵn sàng                    |
| `modules/{identity,catalog,orders,inventory}/routes.go`; `web/workspace/routes.go` | Method/path/permission/handler theo feature                                        |
| [web/shared/routes.go](../../internal/web/shared/routes.go)                        | Registrar với Public và Protected, không bỏ qua authorization ngầm                 |
| [middleware/observe.go](../../internal/web/middleware/observe.go)                  | Request ID, recovery, response status/bytes/duration                               |

Entrypoint mở đúng một pool. Controller/use case/repository dùng chung pool hoặc transaction; không tự mở thêm pool.
Test
không cần listener dùng `server.NewHandler(config.DefaultHTTP(), deps)`; lifecycle test inject handler vào
`server.New(httpCfg, handler, log)` và dùng listener localhost ephemeral.

### Config

`.env` do Go đọc; process environment đã tồn tại được ưu tiên. Không có `.env` thì dùng process variables; khi file tồn
tại nhưng sai cú pháp, startup báo lỗi đã loại giá trị secret. Mật khẩu chứa `$`/`#` dùng nháy đơn, không dùng escape
của Make.

| Biến                     | Default        | Validation                                                |
|--------------------------|----------------|-----------------------------------------------------------|
| HTTP_ADDR                | 127.0.0.1:8080 | host:port; port 0–65535 (0 hỗ trợ ephemeral listener)     |
| HTTP_STARTUP_TIMEOUT     | 30s            | duration dương                                            |
| HTTP_READ_HEADER_TIMEOUT | 5s             | duration dương                                            |
| HTTP_READ_TIMEOUT        | 15s            | duration dương                                            |
| HTTP_WRITE_TIMEOUT       | 30s            | dương và lớn hơn HTTP_REQUEST_TIMEOUT                     |
| HTTP_IDLE_TIMEOUT        | 60s            | duration dương                                            |
| HTTP_SHUTDOWN_TIMEOUT    | 10s            | duration dương                                            |
| HTTP_REQUEST_TIMEOUT     | 20s            | duration dương                                            |
| HTTP_HEALTH_TIMEOUT      | 2s             | duration dương; request context vẫn là giới hạn ngoài     |
| DATABASE_URL             | required       | pool constructor kiểm tra cấu hình kết nối                |
| DB_MAX_OPEN_CONNS        | 10             | số nguyên dương; không dùng unlimited                     |
| DB_MAX_IDLE_CONNS        | 5              | từ 0 đến max open                                         |
| DB_CONN_MAX_LIFETIME     | 30m            | duration dương                                            |
| DB_CONN_MAX_IDLE_TIME    | 5m             | duration dương                                            |
| LOG_LEVEL                | INFO           | slog level: DEBUG/INFO/WARN/ERROR và level offsets hợp lệ |
| LOG_FORMAT               | text           | text hoặc json                                            |
| LOCALES_DIR              | trống          | load locale packs nếu có                                  |

Explicit HTTP_ADDR rỗng bị từ chối; unset biến nếu muốn dùng default. TEST_DATABASE_URL chỉ dùng cho integration tests,
không fallback sang DATABASE_URL. DEMO_PASSWORD vẫn chỉ dùng cho seeder. Giữ `make run HTTP_ADDR=127.0.0.1:8081`; Make
tự forward biến command-line, không export biến undefined thành rỗng.

### Luồng HTTP và shutdown

```mermaid
flowchart LR
    A[HTTP listener] --> B[Observe: request ID / recover / access log]
    B --> C[Protect: headers / CSRF / body limit / request timeout]
    C --> D[Identify: session / current grants / settings]
    D --> E[RouteErrors / Require]
    E --> F[Feature controller → use case hoặc repository]
F --> G[Render HTML / redirect / lỗi]
```

Observe tạo request ID của server, trả `X-Request-ID` và lưu trong context. Shared error logger dùng cùng ID. Access log
không ghi query string, body, cookie, token hay panic payload. Response wrapper theo dõi status thực tế, hỗ trợ
ResponseController unwrap, flush, hijack, push và ReaderFrom; unsupported transport trả lỗi chuẩn. Panic sau khi đã
commit response sẽ abort transport thay vì ghi chồng trang 500.

Khi nhận SIGINT/SIGTERM, server ngừng nhận request mới và gọi Shutdown với context riêng. Không hủy request đang chạy
ngay bằng signal context. Run chỉ trả về sau khi drain xong; nếu hết shutdown timeout thì Close connection và trả lỗi.
Listener gặp lỗi trong lúc có request cũng đi qua drain. CLI đóng DB sau bước này. Logger stdout/stderr không cần worker
hoặc flush queue.

`/healthz` vẫn có timeout DB riêng và không hydrate session. Không thêm `/livez` vì hiện chưa có deployment probe cần
tách; không thêm health Ping vào request nghiệp vụ.

### Kết quả kiểm tra và phạm vi đo

Microbenchmark login, cùng HTML/fixture không dùng DB, Go 1.26 trên máy local i7-12700, 2 lượt; logger mới dùng output
discard để tách chi phí transport log:

| Chỉ số     | Trước refactor  | Sau refactor    |
|------------|-----------------|-----------------|
| mean ns/op | 238.663–318.535 | 230.148–230.978 |
| p50 ns     | 184.563–263.338 | 180.255–181.885 |
| p95 ns     | 515.195–686.361 | 484.340–491.031 |
| bytes/op   | 132.649–132.874 | 133.956–134.061 |
| allocs/op  | 2.097–2.098     | 2.112–2.113     |

Các số dùng dấu chấm để phân cách hàng nghìn. Có thêm khoảng 1,2–1,4 KB và 14–16 allocations/request cho context/request
ID/logging. Biến động local/GC/cache/CPU không cho phép kết luận package refactor làm ứng dụng nhanh hơn; benchmark
không đo stdout I/O, browser hoặc tải DB đồng thời.

Benchmark refresh ngày 28/10/2026 trên checkout hiện tại, cùng máy i7-12700 và Go 1.26, chạy
`go test ./test/web -run '^$' -bench '^BenchmarkLogin$' -benchmem -benchtime=2s -count=5`:

| Chỉ số     | Trung bình 5 lượt | Khoảng giữa các lượt |
|------------|------------------:|---------------------:|
| mean ns/op |           216.992 |      214.616–221.489 |
| p50 ns     |           172.647 |      170.246–176.536 |
| p95 ns     |           450.820 |      445.640–460.044 |
| bytes/op   |           134.040 |      133.985–134.078 |
| allocs/op  |             2.113 |          2.112–2.113 |

Benchmark riêng cho password hashing (PBKDF2 so với
Argon2id): [Password benchmark](../performance/overview.md#password).

#### Ý nghĩa các chỉ số

Trong bảng, dấu chấm phân cách hàng nghìn, không phải dấu thập phân: `216.992 ns/op` nghĩa là **216,992 ns/op**,
tương đương khoảng **217 microsecond (0,217 millisecond) cho một request**. `op` là một lần gọi handler
`GET /login` trong benchmark.

- **mean / ns/op** là thời gian trung bình mỗi request trong cả lượt benchmark. Kết quả hiện tại trung bình 5 lượt
  là **216.992 ns**; các lượt dao động từ **214.616 đến 221.489 ns**.
- **p50** là median: một nửa request được đo nhanh hơn hoặc bằng mức này, một nửa chậm hơn. **172.647 ns** mô tả
  request điển hình tốt hơn mean khi có một số request chậm kéo trung bình lên.
- **p95** là ngưỡng mà khoảng 95% request trong lượt đo hoàn thành tại hoặc dưới ngưỡng đó; khoảng 5% còn lại chậm
  hơn. Mức **450.820 ns** cho thấy phần đuôi chậm cao hơn median; đây là latency trong microbenchmark trên máy local,
  không phải cam kết p95 khi chạy production.
- **B/op** là số byte Go cấp phát trung bình cho một request: **134.040 byte**, xấp xỉ **131 KiB**. Đây là lượng
  allocation trong lúc xử lý request, không phải kích thước HTML trả về hay RAM giữ lại vĩnh viễn.
- **allocs/op** là số lần cấp phát object/buffer trung bình: khoảng **2.113 lần mỗi request**. Đây không phải số
  object còn sống sau request; garbage collector có thể thu hồi các allocation không còn được tham chiếu.

Mean, p50 và p95 được tính riêng cho từng lượt rồi hiển thị trung bình/khoảng giữa 5 lượt. Vì vậy, đây là thống kê
microbenchmark lặp lại, không phải phép đo phân phối latency của hàng triệu request trong production.

Đây là `GET /login` HTML public, không kết nối DB; nó không đo password hashing, throttle, tạo session hay
`POST /login`.
So với lượt “sau refactor” lịch sử trong bảng trên, trung bình lượt này thấp hơn khoảng 5,7%, nhưng độ nhiễu local
và khác thời điểm chạy khiến không thể quy mức chênh lệch đó cho Plan 05. Query tracer cho luồng sign-in hiện ghi
10 query; số truy vấn không phải latency đo được.

Request Products được đo thêm bằng pgx tracer trên schema test: **6 query**, pool max 10, connection in-use sau response
0, không có pool wait trong fixture một request. Cùng test tracer đã được chạy trên snapshot HEAD trước refactor và
source mới, đều trả cùng số liệu trên; không có SQL nghiệp vụ mới. Đây không phải kết quả load test production.

Chạy lại:

```sh
make check build
go test ./test/web -run TestProductsRequestQueryBudget -v -count=1
go test ./test/web -run '^$' -bench BenchmarkLogin -benchmem -count=2
```

### Những phần giữ nguyên

Migration/seed là lệnh chủ động. Không đổi schema, URL, method, permission, cookie/CSRF, 303/422/429, template paths
hoặc SPA component lifecycle. Không tăng default max-open pool từ 10 lên 25 chỉ để giống API. Không thêm Redis/cache
auth: invalidation role/password/session vẫn dựa trên PostgreSQL và hiệu lực ngay theo logic hiện có.

Feature modules hiện gồm identity, catalog, orders và inventory; `server.NewHandler` đăng ký routes tại composition
root. Redis được Tuan hoãn ngày 28/10/2026, không thêm dependency/config/cache/connection.

Sau plan 03, inventory cũng được gom về modules/inventory. Server ghép trực tiếp orders và inventory; không còn facade
web/inventory hoặc service.Inventory. API cross-feature duy nhất hiện tại là orders.Service sử dụng
inventory.Transaction; architecture test bảo vệ hướng dependency này.

### Optional IP limiter

`RATE_LIMIT_REQUESTS`/`RATE_LIMIT_WINDOW` được `config.Load` validate. `cmd/web` tạo/đóng một shared
`middleware.RateLimiter`, inject qua `server.Dependencies.RateLimiter`; HTTP limiter đứng sau Protect và trước Identify.
Default tắt; bật có Redis dùng shared quota, không URL hoặc Redis lỗi dùng bounded local quota.
Xem [rate limiting](../security/policy.md#redis-ip-rate-limiting) cho cách bật và giới hạn fallback/proxy.
