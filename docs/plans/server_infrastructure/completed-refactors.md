# Plan 01–05 — lịch sử refactor

Báo cáo lịch sử theo từng plan. Đọc [Backend overview](../../architecture/README.md) để nắm cấu trúc hiện tại.

<details>
<summary>01 — Server infrastructure</summary>

## 01 — Server infrastructure

> Lịch sử refactor, giữ trạng thái và kết quả theo ngày; không phải xác nhận lại runtime hoặc deployment hiện tại.

<a id="plan-01"></a>

## Plan 01 — Tổ chức server, config và hạ tầng cho Catalog Desk

Trạng thái: **Bước 1–4 hoàn tất ngày 28/10/2026; Bước 5 hoàn tất implementation và validation local qua 06F/06G ngày
30/10/2026.**
Redis từng được hoãn trong phạm vi ban đầu, sau đó triển khai cho authorization cache. Staging/production gates còn mở
theo Plan 07. Pilot orders thuộc plan 02.

Kết quả, API thực tế và số đo: [Server infrastructure](../../architecture/README.md#server). Phần so sánh bên dưới giữ
snapshot
trước refactor để đối chiếu.

Project áp dụng: `/var/www/html/go-project-simple`, Go module `catalog-desk`.
Project tham khảo: `/var/www/html/dym-task/task-manager-go`, Go module `task-manager`.

### 1. Hướng đề xuất

Có thể tổ chức Catalog Desk theo cách phân chia hạ tầng của task-manager-go: entrypoint mỏng, server và route
composition riêng, config có kiểu rõ ràng, adapter PostgreSQL/Redis riêng, logger dùng chung. Áp dụng theo trách nhiệm
của file/package, giữ các lựa chọn phù hợp với web HTML hiện tại.

Phạm vi chính của plan là **config → database → server → routes → shutdown/logging**. Giữ Model/Repository/Service và
các controller theo object đã xây dựng. Chưa chuyển toàn bộ ứng dụng sang `internal/modules`, chưa thay framework hoặc
cơ chế xác thực.

Không cần thêm Redis chỉ để có cây thư mục giống project API. Redis được phân tích thành một bước tùy chọn, triển khai
khi có use case cache và cách đo hiệu quả rõ ràng.

### 2. So sánh source thực tế

| Thành phần  | Catalog Desk hiện tại                                                                                                | task-manager-go hiện tại                                                                                   | Quyết định cho Catalog Desk                                                                                          |
|-------------|----------------------------------------------------------------------------------------------------------------------|------------------------------------------------------------------------------------------------------------|----------------------------------------------------------------------------------------------------------------------|
| Entrypoint  | `cmd/web/main.go` chứa config, locale, mở DB, migrate, HTTP server, signal/shutdown; `cmd/seed/main.go` là CLI riêng | `cmd/server/main.go` ghép config, DB, logger, Redis, Echo, routes                                          | Làm mỏng entrypoint; tách HTTP lifecycle vào `internal/server`; giữ tên `cmd/web` và lệnh đang dùng                  |
| HTTP server | `http.Server` trong main, có timeout và Shutdown                                                                     | `internal/server/server.go` dựng Echo và middleware                                                        | Học cách tách server; giữ `net/http` và ServeMux                                                                     |
| Routes      | `internal/web/router.go` dựng controller, assets, health và route/permission của mọi nhóm                            | `internal/server/router.go` gọi `NewHandler(...).Register(group)` của module                               | Server giữ composition root; mỗi nhóm web có `RegisterRoutes`                                                        |
| Config      | `config.Config` phẳng với DatabaseURL, HTTPAddr, LocalesDir; `.env` đã do Go load                                    | Config có server, Redis, auth, logger, mail nhưng vẫn là một struct lớn                                    | Dùng config lồng theo nhóm; giữ tên env hiện tại và ưu tiên process environment                                      |
| PostgreSQL  | `database/sql` + pgx stdlib, pool 10 open / 5 idle / lifetime 30 phút                                                | pgxpool, MaxConns 25 / MinConns 5 / lifetime 30 phút / idle 5 phút                                         | Giữ database/sql vì repository/transaction đang dùng; đưa pool vào config, không tăng số connection chỉ để giống API |
| Redis       | Chưa có dependency hoặc consumer Redis; session/RBAC đọc PostgreSQL                                                  | `internal/database/redis.go`, optional khi startup lỗi; auth có session/user cache và guard khi client nil | Mặc định không cần Redis; nếu thêm phải có timeout, fallback và ownership rõ                                         |
| Logging     | `log` trong main và shared HTTP helpers                                                                              | `internal/logger/logger.go`, global settings, stdout/file và goroutine ghi file                            | Dùng `log/slog` với logger được truyền qua constructor; tránh tạo goroutine cho từng log                             |
| Nghiệp vụ   | `internal/model`, `repository`, `service`, `web/<group>`; SQL nằm ở repository                                       | `internal/modules/<feature>/{handler,service,dto}.go`; module tags có SQL trực tiếp trong service          | Giữ ranh giới repository/service và mapping theo table hiện tại                                                      |
| Xác thực/UI | Cookie session, CSRF, Go templates, SPA fetch HTML, RBAC                                                             | JSON API, Echo, JWT, Redis cache, Swagger và frontend tách riêng                                           | Giữ hợp đồng HTML/redirect/422/cookie; không đưa JWT/CORS/Swagger vào chỉ vì project tham khảo có                    |
| Test        | `test/<group>`, schema PostgreSQL cô lập, host DB                                                                    | Có dependency testcontainers PostgreSQL/Redis trong go.mod                                                 | Giữ test ở `test/` và host PostgreSQL; không thêm Docker                                                             |

Các nhận xét trên dựa vào source đã đọc, không phải kết quả chạy hay benchmark project API.

### 3. Những điểm cần sửa trong quá trình refactor

#### Catalog Desk

1. `internal/database/database.go`: nhánh Ping lỗi khai báo lại `err := db.Close()`. Nếu Close thành công, hàm có thể
   trả `(nil, nil)` và mất lỗi Ping gốc. Phải đóng pool nhưng trả đúng lỗi kết nối.
2. `cmd/web/main.go`: Shutdown chạy trong goroutine. Khi ListenAndServe trả về, main chưa chờ rõ ràng Shutdown hoàn tất
   trước khi defer đóng DB. Cần chờ drain request rồi mới đóng tài nguyên.
3. `log.Fatal` trong luồng sau khi mở tài nguyên có thể bỏ qua defer do process exit. Dùng `run() error`; main chỉ
   log/exit sau khi run đã cleanup.
4. Pool, startup timeout và HTTP timeouts đang hard-code. Cần defaults tập trung, parse và validate ngay lúc khởi động.
5. Root router đang kiêm dựng dependencies, đăng ký từng route, assets và health. Tách theo nhóm để kiểm tra quyền và
   đường đi request dễ hơn.

#### Các phần của project tham khảo không sao chép nguyên trạng

- `NewPool` và `NewRedis` cần close tài nguyên đã tạo nếu Ping lỗi; ví dụ hiện tại return error nhưng chưa close trong
  nhánh này.
- Entrypoint API đã đọc chưa có flow signal/graceful shutdown và chưa thấy đóng Redis sau khi sử dụng.
- Logger hiện tạo goroutine cho từng lần ghi log và mở file theo lần ghi. Không dùng mô hình này làm mặc định cho
  Catalog Desk.
- Config API đang bỏ qua một số lỗi parse số và lỗi load dotenv. Catalog Desk cần báo lỗi cấu hình rõ ràng, không lộ giá
  trị bí mật.
- Module tags của API có các lệnh query/scan bỏ qua error. Giữ kiến trúc SQL trong repository của Catalog Desk cùng cách
  xử lý lỗi đầy đủ.

Đây là các điểm quan sát tại file nêu trên, không phải audit toàn bộ task-manager-go.

### 4. Cây thư mục mục tiêu cho phạm vi chính

```text
cmd/
  web/
    main.go                    # flags, gọi run(), log/exit ở ranh giới process
    run.go                     # load config, locale, mở DB, nhánh -migrate, gọi server
  seed/
    main.go                    # flags và gọi run()
    run.go                     # cấu hình, DB, seed/reset, cleanup
internal/
  config/
    config.go                  # Config tổng hợp, Load và Validate
    environment.go             # dotenv: giữ nguyên ưu tiên process env và module-root search
    http.go                    # HTTPConfig, defaults/parse
    database.go                # DatabaseConfig, defaults/parse
    logging.go                 # LogConfig
  database/
    postgres.go                # đổi tên database.go; NewPostgres(ctx, cfg), pool/Ping/cleanup
  logger/
    logger.go                  # tạo *slog.Logger, level và text/JSON output
  server/
    server.go                  # cấu hình http.Server và lifecycle Run(ctx)
    router.go                  # NewHandler(deps), ghép các RegisterRoutes và middleware
    health.go                  # readiness DB; liveness riêng nếu cần
    assets.go                  # static/favicon route handlers
  model/                       # giữ entity và typed input theo table
  repository/                  # giữ SQL, Scan và Transaction
  service/                     # giữ nghiệp vụ, permission, transaction
  security/                    # giữ password hashing và policy codes
  web/
    account/ ...               # giữ controller/validation; bổ sung routes.go
    access/ ...
    catalog/ ...
    order/ ...
    inventory/ ...
    workspace/ ...
    middleware/                # auth/CSRF; thêm recover/request log theo bước triển khai
    shared/                    # Page, render và form helpers; không chứa server lifecycle
    view/                      # giữ templates và embedded assets
migrations/                    # giữ baseline và migration runner
frontend/                      # giữ TypeScript/Tailwind source
test/                          # không chuyển test về thư mục source
  config/
  database/
  server/
  web/ ...
```

File Redis chỉ xuất hiện khi triển khai bước tùy chọn:

```text
internal/config/redis.go
internal/database/redis.go
internal/cache/                 # chỉ thêm khi có consumer cụ thể
```

Không tạo sẵn file/package rỗng hoặc interface cache tổng quát để trang trí cấu trúc.

### 5. Ranh giới và dependency

- `config` đọc/validate cấu hình; không mở connection hay tạo server.
- `database` nhận cấu hình đã parse; không tự gọi os.Getenv và không tự load `.env`.
- `logger` tạo logger; không giữ một bộ mutable global settings.
- `server` nhận dependencies, dựng handler/server và quản lý HTTP lifecycle; không chứa SQL/nghiệp vụ.
- `web/<group>` đăng ký route và xử lý HTTP; mutation qua service, query đơn giản qua repository như hiện tại.
- `service` sở hữu transaction nghiệp vụ. Không đổi database/sql sang pgxpool trong cùng đợt refactor.
- `model` không phụ thuộc server/web/config; repository không phụ thuộc web/server.
- Mỗi process chỉ mở một pool PostgreSQL dùng chung. Không mở connection mới trong constructor controller.
- Truyền đúng dependency cần dùng; không truyền toàn bộ Config/Redis vào mọi handler như một khuôn mẫu.

Thiết kế test seam: `server.NewHandler(httpCfg, deps) http.Handler` dùng với httptest, không mở listener hoặc cài signal
handler.
`server.New(httpCfg, handler, logger)` quản lý HTTP server. Entrypoint mở và đóng DB; `Run(ctx)` phải trả về sau khi các
request đã
drain hoặc đã xử lý timeout shutdown.

### 6. Startup và shutdown đề xuất

```mermaid
flowchart TD
    A[cmd/web: parse flags] --> B[config.Load: dotenv + process env + validate]
    B --> C[logger.New]
    C --> D[load locales nếu được cấu hình]
    D --> E[NewPostgres với startup timeout]
    E --> F{migrate flag?}
    F -->|Có| G[Apply migrations rồi cleanup và exit]
    F -->|Không| H[server.NewHandler: route groups + middleware]
    H --> I[server.Run: listen và chờ signal/context]
    I --> J[Shutdown: ngừng nhận request mới và drain request đang chạy]
    J --> K[Timeout thì Close cưỡng bức và báo lỗi]
    K --> L[Đóng tài nguyên rồi trả error về main]
```

Không tự chạy migration hoặc seed khi server startup. Signal/context dừng process và request context có vai trò khác
nhau: không hủy tất cả request đang chạy ngay khi bắt đầu graceful shutdown. DB tiếp tục mở trong thời gian drain.

Nếu sau này bật Redis: khởi tạo với timeout riêng, có cleanup khi các bước sau thất bại, và đóng sau khi HTTP đã dừng.
Seed/migrate không cần mở Redis.

### 7. Config mục tiêu và tính tương thích

Ví dụ cấu trúc, chưa phải API đã triển khai:

```go
type Config struct {
HTTP     HTTPConfig
Database DatabaseConfig
Logging  LogConfig
LocalesDir string
}
```

| Nhóm            | Env/config                                                | Quy tắc                                                                                       |
|-----------------|-----------------------------------------------------------|-----------------------------------------------------------------------------------------------|
| HTTP            | `HTTP_ADDR`                                               | Giữ tên và default hiện tại `127.0.0.1:8080`                                                  |
| HTTP            | Startup, read-header, read, write, idle, shutdown timeout | Duration có đơn vị; phải hợp lệ và dương; giữ defaults hiện tại ban đầu                       |
| DB              | `DATABASE_URL`                                            | Giữ tên; required cho CLI/runtime; không log DSN                                              |
| DB              | Max open, max idle, max lifetime, max idle time           | Default bắt đầu theo hiện tại; validate idle ≤ open và giới hạn số connection                 |
| Logging         | Level, format                                             | Default info/text cho local; cho phép JSON; không log password/token/cookie/CSRF/request body |
| Locales         | `LOCALES_DIR`                                             | Giữ cơ chế hiện tại                                                                           |
| Test            | `TEST_DATABASE_URL`                                       | Giữ helper test; không fallback sang DATABASE_URL                                             |
| Seeder          | `DEMO_PASSWORD`                                           | Giữ giá trị literal khi đặt nháy đơn; chỉ seeder sử dụng                                      |
| Redis, tùy chọn | `REDIS_ENABLED`, `REDIS_URL`, connect/read/write timeout  | Disabled mặc định; chỉ required/validate URL khi enabled                                      |

Tên env cho các timeout/pool/log mới cần được chốt nhất quán và ghi trong `.env.example` tại bước 1. Không đổi hàng loạt
các biến hiện tại sang prefix `APP_` của API.

Các biến môi trường có sẵn, kể cả rỗng, vẫn ưu tiên hơn `.env`. Make không parse hoặc export biến chưa đặt thành rỗng.
Giữ khả năng override như `make run HTTP_ADDR=127.0.0.1:8081`.

### 8. Kế hoạch triển khai

#### Bước 1 — Config và PostgreSQL (ưu tiên cao)

- [x] Tách config theo nhóm, parse duration/int/log level với lỗi rõ ràng và sanitize thông báo.
- [x] Giữ LoadEnv và toàn bộ test literal `$`/`#`, process override, missing/malformed file.
- [x] Đổi database.go thành postgres.go; constructor nhận DatabaseConfig.
- [x] Sửa lỗi mất Ping error, close-on-failure; thêm timeout startup và pool settings.
- [x] Cập nhật .env.example, cmd/web, cmd/seed và test helper liên quan.
- [x] Kiểm tra direct Go và Make cùng cấu hình, không ghi đè hoặc reset DB local.

**Hoàn tất khi:** cấu hình sai fail trước khi listen, kết nối DB lỗi trả error thật, pool settings hợp lệ, seeder và
migration dùng cùng adapter.

#### Bước 2 — Server lifecycle và entrypoint

- [x] Tách run () error trong CLI để mọi defer được chạy trước khi main exit.
- [x] Thêm internal/server/server.go, inject handler, test listener/lifecycle mà không cần process signal thật.
- [x] Drain request khi context bị hủy; chờ shutdown xong trước khi đóng DB; xử lý lỗi listen/timeout rõ ràng.
- [x] Giữ `make run`, `make migrate`, `make seed`, `make seed-reset`, `make build` và `-migrate`.

**Hoàn tất khi:** request đang chạy có thể kết thúc khi shutdown; process thoát có giới hạn; lỗi bind/startup không để
rò tài nguyên.

#### Bước 3 — Route composition theo nhóm

- [x] Chuyển composition root từ internal/web/router.go sang internal/server/router.go.
- [x] Thêm routes.go ở account/access/catalog/order/inventory/workspace.
- [x] Tách assets/favicon/health handler khỏi danh sách business routes.
- [x] Chốt một hợp đồng registrar để permission/middleware được áp dụng thống nhất; module chỉ khai báo
  method/path/permission/handler.
- [x] Giữ middleware order và tất cả URL, status, redirect, CSRF, 422/429 hiện tại.
- [x] Cập nhật tests dùng server.NewHandler; tránh giữ facade chỉ chuyển tiếp web.New → server.NewHandler.

**Hoàn tất khi:** nhìn routes.go biết route thuộc nhóm nào và cần quyền gì; không route nào vô tình bỏ qua
Require/Protect/Identify; SPA và embedded assets vẫn chạy.

#### Bước 4 — Logger, health và kiểm tra vận hành

- [x] Dùng slog, inject logger vào server và shared HTTP error handling; không tạo goroutine theo từng log.
- [x] Thêm recovery + request ID + request log với method/path/status/duration; không ghi query/body/credentials mặc
  định.
- [x] Giữ `/healthz` kiểm tra DB với timeout ngắn; chỉ thêm `/livez` nếu cần liveness không phụ thuộc DB.
- [x] Request log phải ghi status thực tế; wrapper ResponseWriter cần giữ các interface mà ứng dụng sử dụng, không làm
  hỏng streaming trong tương lai.
- [x] Ghi baseline latency p50/p95, allocations và DB query/pool stats trên cùng fixture trước/sau.

**Hoàn tất khi:** log hỗ trợ đối chiếu request và lỗi, failure response không lộ secret, health không kéo dài đến
timeout toàn request.

#### Bước 5 — Redis

**Trạng thái: hoàn tất code, automated tests và validation local ngày 30/10/2026 qua 06F/06G.**
Phần vận hành staging/production chưa hoàn tất; không coi local evidence là production sign-off.

- [x] Consumer: authorization snapshot giữ role/grant/scope/bindings; có benchmark DB-only/cold/miss/warm.
- [x] Config URL/prefix/timeouts/pool/TTL; client được tạo/đóng ở entrypoint. Ping có timeout; optional Ping failure
  giữ client cho các request thử lại và bounded DB fallback, không rò tài nguyên qua nhánh return.
- [x] Disabled (`REDIS_URL` rỗng) không tạo client hoặc dial; giữ DB-only session path.
- [x] Miss/error fallback DB có deadline/capacity; TTL/jitter và version/epoch đổi cùng DB transaction bảo vệ revoke.
- [x] Disabled/optional có hành vi rõ; startup Ping lỗi log warning, request vẫn enforce authorization.
  Required mode nằm ngoài phạm vi hiện tại, không phải task chưa hoàn thành.
- [x] Test dùng Redis subprocess và PostgreSQL schema cô lập; không Docker, không flush shared Redis.

Evidence: [06F implementation/runbook](../dynamic_rbac/implementation.md#06f),
[cache integration tests](../../../test/authorization/cache_test.go),
[benchmark 06G](../../performance/overview.md#authorization).
Warm HTTP 8-role p95 giảm khoảng 19% trong baseline local; cold/miss chậm hơn, CPU không luôn giảm.
Chưa kết luận tối ưu tổng tài nguyên hoặc production capacity.

Còn mở ở [readiness gates](../../deployment/ci_cd.md#readiness): multi-process revoke/outage dưới tải,
restore/epoch rotation, resource budgets và staging/production evidence. Đây là việc vận hành tiếp theo,
không phải thiếu implementation Redis trong Plan 01.

### 9. Module pilot tiếp theo

Đã thực hiện pilot orders theo [Plan 02](#plan-02). Nội dung dưới là quyết định ban đầu
của đợt hạ tầng, trước khi Tuan yêu cầu tiếp tục.

**Chưa cần trong đợt này.** Catalog Desk đã nhóm HTTP theo account/access/catalog/order/inventory/workspace và
repository/model theo table. Việc đổi thư mục hàng loạt không tự giảm query hoặc CPU và dễ trộn một đợt refactor hạ tầng
với một đợt refactor nghiệp vụ.

Nếu sau bước 1–4 Tuan muốn gom toàn bộ file của một feature về cùng chỗ, lập bước riêng: thử module order trước, chuyển
handler/service/repository/input liên quan, giữ public contracts và transaction boundaries, kiểm tra import cycles và
luồng order → inventory → product. Sau khi pilot rõ ràng mới chuyển nhóm tiếp theo. Shared entities theo table cần có
owner rõ; không copy model sang nhiều module.

### 10. Hiệu năng, rủi ro và rollback

- Tách package giúp đọc/debug/test; không tuyên bố tăng tốc nếu chưa đo trước/sau cùng dữ liệu và cấu hình.
- Không tăng pool từ 10 lên 25 chỉ vì API đang dùng 25. Tính tổng connection theo số instance và ngân sách PostgreSQL,
  theo dõi WaitCount/WaitDuration/DB latency.
- Không thêm health Ping, Redis Ping hoặc file I/O log vào mọi request.
- Không bỏ transaction, row lock, idempotency hoặc kiểm tra RBAC để lấy số benchmark đẹp hơn.
- Mỗi bước là một commit độc lập, test trước khi sang bước tiếp theo. Rollback bằng code; đợt này không đổi
  schema/domain data nên không cần downgrade SQL.
- Redis là commit/use case riêng. Chưa có consumer thì chưa thêm dependency runtime.

### 11. Validation và docs cần cập nhật khi thực hiện

- [x] Test config: defaults/invalid settings/override/literal password; pool constructor giữ đúng error gốc.
- [x] Test server: start error, cancellation, in-flight request drain, shutdown timeout, cleanup.
- [x] HTTP regression: guest/auth/RBAC, register/login/throttle, CSRF, locale/theme, error pages, static/favicon.
- [x] Nghiệp vụ: inline quantity và modal status/quantity, frozen prices/totals, confirm/cancel, stock concurrency,
  admin/session invalidation.
- [x] DB tests trên schema cô lập trong TEST_DATABASE_URL; xác nhận thực sự chạy, không chỉ báo pass do skip.
- [x] `make check build` và browser smoke cho SPA desktop/mobile; không chạy seed-reset trên DB người dùng để kiểm tra
  refactor.
- [x] Cập nhật README, .env.example, test/README.md, docs/architecture/request-lifecycle.md,
  docs/architecture/request-lifecycle.md,
  docs/architecture/README.md, docs/architecture/database.md và docs/frontend/README.md nếu entrypoint/assets thay đổi.

Plan được hoàn tất khi bước 1–4 và validation đã qua. Bước Redis và module pilot là các phạm vi tùy chọn riêng, không
được coi là đã triển khai bởi plan này.

### 12. File nguồn đã đối chiếu

Catalog Desk:

- [cmd/web/main.go](../../../cmd/web/main.go), [cmd/seed/main.go](../../../cmd/seed/main.go).
- [config/config.go](../../../internal/config/config.go), [config/environment.go](../../../internal/config/environment.go).
- [database/postgres.go](../../../internal/database/postgres.go), [server/router.go](../../../internal/server/router.go) —
  đường dẫn
  hiện tại sau khi chuyển.
- [web/middleware/identity.go](../../../internal/web/middleware/identity.go), [web/shared/http.go](../../../internal/web/shared/http.go).
- [repository/session.go](../../../internal/repository/session.go), [identity/session.go](../../../internal/modules/identity/session.go).

Project tham khảo, mở theo đường dẫn local:

- `/var/www/html/dym-task/task-manager-go/cmd/server/main.go`.
- `/var/www/html/dym-task/task-manager-go/internal/server/{server,router}.go`.
- `/var/www/html/dym-task/task-manager-go/internal/config/config.go`.
- `/var/www/html/dym-task/task-manager-go/internal/database/{postgres,redis}.go`.
- `/var/www/html/dym-task/task-manager-go/internal/logger/logger.go`.
- `/var/www/html/dym-task/task-manager-go/internal/modules/tags/{handler,service}.go`.
- `/var/www/html/dym-task/task-manager-go/internal/modules/auth/{service,cache_keys}.go` và
  `internal/middleware/auth.go`.

### Kết quả triển khai

- Hoàn tất config, PostgreSQL, CLI startup/cleanup, server lifecycle, routes theo nhóm, slog/recovery/request ID và
  health.
- HTTP constructor nhận handler/logger để test lifecycle độc lập; không cần facade web.New.
- Không thêm bool setting chưa dùng; Redis disabled theo phạm vi tùy chọn nên chưa thêm client, env hay package
  placeholder.
- Benchmark login và query/pool Products được ghi tại [Server infrastructure](../../architecture/README.md#server);
  browser smoke chạy trên fixture
  PostgreSQL cô lập.
- Các thay đổi hiện ở working tree để review; chưa chia commit/push trong đợt triển khai này.



</details>

<details>
<summary>02 — Orders</summary>

## 02 — Orders

> Lịch sử refactor, giữ trạng thái và kết quả theo ngày; không phải xác nhận lại runtime hoặc deployment hiện tại.

<a id="plan-02"></a>

## Plan 02 — Pilot module orders

Trạng thái: **Đã triển khai**, tiếp nối plan hạ tầng. Redis hoãn theo yêu cầu Tuan ngày 28/10/2026; không thêm
dependency, config hoặc cache Redis trong đợt này.

### Mục tiêu và kết quả

Gom những file xử lý order vào cùng feature như task-manager-go, giữ SQL trong repository và transaction nghiệp vụ trong
service. Không đổi route, quyền, schema, snapshot giá, thứ tự khóa tồn kho hoặc response HTML/SPA.

```text
internal/modules/orders/
  dependencies.go             # Controller nhận shared.Base
  controller.go               # HTTP list/create/detail/quantity/product status
  routes.go                   # URL, method, permissions của order
  service.go                  # CreateDraft/SetItem/UpdateItemQuantity/Transition/UpdateOrderProduct
  repository.go               # List/detail/lines read projections
  item_repository.go          # SQL order_items
  transaction_repository.go   # SQL orders và orderTx
```

- [x] Chuyển HTTP từ web/order vào module, server gọi RegisterRoutes trực tiếp.
- [x] Chuyển nghiệp vụ từ service.Catalog sang orders.Service, bỏ facade cũ.
- [x] Chuyển SQL orders/order_items khỏi repository root vào module.
- [x] Giữ canonical model.Order, OrderItem, Draft, OrderDetail, OrderLine trong internal/model. Shared Page/renderer
  không phụ thuộc ngược HTTP module; không copy DTO/entity.
- [x] orderTx nhúng repository.Transaction, dùng cùng *sql.Tx với product/customer/warehouse/inventory operations.
- [x] Inventory dùng service.Inventory, không còn Catalog chứa nhiều nhóm nghiệp vụ.
- [x] Chuyển RuleError dùng chung sang model.RuleError; module không import service của feature khác.
- [x] Tái sử dụng Collect/Scanner/ScanRows/Affected/TimestampSQL thay vì copy các SQL mapping helpers.
- [x] Thêm architecture test cho module: SQL chỉ ở repository files, HTTP chỉ ở controller/routes/dependencies, không
  import ngược server hoặc service/feature khác.
- [x] Cập nhật tests và docs theo đường dẫn mới.

### Kiểm tra

Dùng lại HTTP/service tests hiện có để kiểm tra create/draft/address ownership, quantity 0 và giới hạn số lượng, frozen
snapshot, atomic status + quantity, confirm/cancel, rollback và concurrent oversell/adjustment. Không đổi fixture kỳ
vọng để phù hợp hành vi mới; chỉ đổi API import/caller theo ownership.

```sh
make check build
```

Không chạy seed-reset trên database local. Không chuyển thêm các feature khác trong cùng pilot; sau pilot có thể chuyển
inventory hoặc account trong scope riêng, giữ cùng quy tắc kiến trúc. Shared canonical model và SQL helpers tiếp tục có
một owner.

### Đường đi request mới

`server.NewHandler` → `orders.Controller.RegisterRoutes` → middleware.Require → `orders.Controller.Action` →
`orders.Service` → `orders.orderTx` (orders + order_items) và repository.Transaction
(product/inventory/customer/warehouse) → commit → redirect/render → SPA.

Model/Repository/Service các feature còn lại vẫn giữ cấu trúc cũ. Mục tiêu của pilot là giảm phân tán file khi theo dõi
order; không tuyên bố tăng tốc chỉ vì chuyển package. Query budget Products vẫn được kiểm tra độc lập.

Cập nhật sau pilot: [Plan 03](#plan-03) chuyển service.Inventory/SQL inventory
sang modules/inventory. Orders gọi inventory.Transaction bằng cùng *sql.Tx; các nội dung phía trên mô tả checkpoint ngay
sau plan 02.



</details>

<details>
<summary>03 — Inventory</summary>

## 03 — Inventory

> Lịch sử refactor, giữ trạng thái và kết quả theo ngày; không phải xác nhận lại runtime hoặc deployment hiện tại.

<a id="plan-03"></a>

## Plan 03 — Module inventory và transaction liên module

Trạng thái: **Đã hoàn tất**. Tiếp nối pilot orders; Redis tiếp tục hoãn theo yêu cầu Tuan.

### Cấu trúc

```text
internal/modules/inventory/
  dependencies.go          # Controller nhận Base dùng chung
  controller.go            # GET inventory, POST adjustment, form errors/redirect
  routes.go                # read/manage permissions
  service.go               # Adjust: validation, locks, idempotency, commit
  repository.go            # Read projection danh sách tối đa 200 balance
  balance_repository.go    # Transaction và SQL balance
  movement_repository.go   # SQL movement, adjustment lookup và advisory lock
```

### Thay đổi đã thực hiện

- [x] Chuyển controller/routes từ web/inventory; server gọi module trực tiếp.
- [x] Chuyển service.Inventory thành inventory.Service, bỏ facade cũ.
- [x] Chuyển SQL inventory khỏi repository root; model.InventoryBalance/Movement vẫn canonical trong internal/model.
- [x] Inventory.Service dùng repository.Transaction cho warehouse/product và inventory.Transaction cho tồn kho, cùng *
  sql.Tx.
- [x] Order confirm/cancel tạo inventory.Transaction từ transaction order đã mở; không mở transaction lồng.
- [x] Giữ nguyên advisory lock, row lock, thứ tự lock product trong order, validation và idempotency.
- [x] Architecture test quét mọi feature; orders/service.go chỉ được dùng inventory.Transaction, inventory không phụ
  thuộc orders.
- [x] Thêm HTTP regression cho adjustment/retry/permissions/negative stock, dùng DB test cô lập.
- [x] Cập nhật docs/source mapping và bỏ đường dẫn cũ.
- [x] Full `make check build` (frontend, vet, Go race tests, PostgreSQL test và build).

### Ranh giới transaction

```text
Order transition:
  tx := DB.BeginTx
  orders.orderTx{tx}                    # order lock + status
  repository.Transaction{tx}            # customer/product/warehouse checks
  inventory.Transaction{tx}             # balance locks + changes + movements
  tx.Commit hoặc rollback toàn bộ

Adjustment:
  tx := DB.BeginTx
  repository.Transaction{tx}            # warehouse/product checks
  inventory.Transaction{tx}             # key lock + retry check + balance + movement
  tx.Commit hoặc rollback toàn bộ
```

inventory.Transaction không tự Begin/Commit/Rollback, không giữ DB pool riêng. Cùng một owner service chịu trách nhiệm
transaction của operation. Không tạo order → inventory.Service.Adjust vì Adjust có transaction riêng và domain
rule/idempotency của thao tác điều chỉnh thủ công.

### Validation

Test mục tiêu đã qua: order lifecycle, frozen snapshot/quantity/status, rollback, address ownership, concurrent
oversell, concurrent adjustment retry và architecture boundaries. Full suite kiểm tra thêm HTTP/UI contracts,
account/RBAC, config, migrations/seed, request logging và server lifecycle.

Không thay schema, URL, input field, thông báo, default paging, template hoặc frontend source. Không dùng database ứng
dụng để seed/reset thử refactor. Không thêm Redis package/config/cache. Plan kế tiếp chuyển catalog được ghi tại
[Plan 04](#plan-04). Account/session/RBAC được đề xuất riêng tại
[Plan 05](#plan-05); workspace vẫn được giữ nguyên vì scope hiện tại nhỏ.



</details>

<details>
<summary>04 — Catalog</summary>

## 04 — Catalog

> Lịch sử refactor, giữ trạng thái và kết quả theo ngày; không phải xác nhận lại runtime hoặc deployment hiện tại.

<a id="plan-04"></a>

## Plan 04 — Catalog feature module

Trạng thái: **Hoàn tất**. Tiếp nối plan 03. Không thêm Redis.

### Phạm vi

Gom routes, controllers và typed presentation adapters của categories, brands, tags, products, customers, customer
addresses và warehouses từ `internal/web/catalog` vào `internal/modules/catalog`.

```text
internal/modules/catalog/
  dependencies.go          # Controller dùng shared.Base
  routes.go                # CRUD route + permission registration
  controller.go            # list/form/create/update/delete
  controller_detail.go     # detail page
  controller_resource.go   # resource record lookup
  catalog_mapping.go       # typed entities ↔ HTML rows/forms
  *_resource.go            # adapter theo từng object
```

### Kết quả

- [x] Chuyển package sang `internal/modules/catalog` và đăng ký trực tiếp từ `internal/server/router.go`.
- [x] Giữ các model canonical ở `internal/model`, SQL theo object tại `internal/repository`.
- [x] Giữ URL, permission, form fields, paging, response HTML/SPA và behavior CRUD.
- [x] Cập nhật object map, web flow, request lifecycle và MVC structure docs.
- [x] Cập nhật architecture boundary để nhận diện các controller files và cho phép catalog presentation mapping dùng
  `web/shared`.
- [x] Chạy `make check build`; frontend tests, `go vet`, Go race tests và build đều qua.

### Ranh giới

Module này hiện là feature boundary cho HTTP và mapping tới các typed repositories; chưa chuyển SQL repositories khỏi
root vì chúng còn được gọi từ flows khác. Không thêm bản sao entity hoặc generic SQL theo tên table từ input.
`catalog_mapping.go` chỉ làm adapter giữa model/repository và HTML view model.

### Kiểm tra còn lại

`make check build` đã hoàn tất thành công. Bộ test dùng cấu hình `TEST_DATABASE_URL` hiện có; không chạy seeder/reset
lên database phát triển.

Plan trước: [Plan 03](#plan-03). Plan đề xuất tiếp theo cho
account/session/RBAC: [Plan 05](#plan-05).



</details>

<details>
<summary>05 — Identity</summary>

## 05 — Identity

> Lịch sử refactor, giữ trạng thái và kết quả theo ngày; không phải xác nhận lại runtime hoặc deployment hiện tại.

<a id="plan-05"></a>

## Plan 05 — Gom identity, session và RBAC thành feature module

Trạng thái: **Hoàn tất ngày 28/10/2026.** Plan này tiếp nối [plan 04 — Catalog module](#plan-04).

### Kết quả

Đã chuyển account/session và RBAC từ các package service/web rời thành `internal/modules/identity`. Module tự sở hữu
HTTP routes/controllers và use cases cho login, session, registration, users, profile, preferences, roles và
permissions. `internal/server/router.go` là composition root duy nhất đăng ký module.

```text
internal/modules/identity/
  routes.go, account_routes.go, access_routes.go
  *_controller.go
  login.go, session.go, registration.go, account.go, role.go, permission.go, access.go
  dependencies.go, identity.go, errors.go
internal/web/middleware/       # mechanics; dùng SessionResolver interface
internal/web/shared/           # page, response, render; không import identity module
internal/repository/           # typed SQL theo table
internal/model/                # entity và error contracts canonical
```

`middleware.Identity` nhận `SessionResolver` được inject ở server composition root thay vì tự khởi tạo concrete identity
service. HTTP error mapping dùng sentinel errors trong `internal/model`; `internal/modules/identity` export aliases để
các caller module vẫn dùng contract tiện lợi. Repository và model canonical không bị copy sang identity.

Các request identity có thể lần theo route → controller → use case → typed repository → render/redirect. Mutation role,
permission và account tiếp tục dùng transaction guard, khóa actor, kiểm tra quyền hiện hành và giữ session
revocation/last-admin protection. URL, permission code, cookie, CSRF, redirect và validation response không đổi.

### Kiểm tra

- [x] `go test ./...` — toàn bộ Go packages qua sau khi di chuyển.
- [x] Query budget regression cho sign-in (**10**), `/users` (**5**) và `/roles/new` (**3**) trong
  `test/web/query_budget_test.go` (được đo bằng pgx tracer trên schema test cô lập).
- [x] Architecture tests chặn dependency ngược giữa module, middleware, shared, repository và server.
- [x] Cập nhật database object map, MVC structure, web flow, request lifecycle, permissions, server infrastructure,
  frontend/localization và test guide.
- [x] `make check build` — frontend tests, `go vet`, `go test -race ./...` và production build đều qua.
- [x] Kiểm tra markdown links và diff whitespace.

Query budgets bắt được số query cụ thể của luồng hiện tại; refactor package không tự chứng minh latency/tốc độ đã tăng.
Không thêm Redis/cache; quyền và session vẫn kiểm tra qua PostgreSQL để thay đổi có hiệu lực ngay.

### Phạm vi giữ nguyên

Không đổi schema, migrations, URL, policy catalog, frontend framework, shared renderer loading, hay quyền sở hữu
repository theo bảng. `web/shared.Base.Render` vẫn đọc một số role/permission page options từ repositories; tách data
loading khỏi renderer là việc riêng nếu có scope tiếp theo.



</details>
