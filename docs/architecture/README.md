# Backend — tổng quan

Catalog Desk là modular monolith: một ứng dụng Go, một PostgreSQL trên host,
chia code theo nghiệp vụ. Go render HTML; trình duyệt dùng SPA navigation để thay nội dung trang.

- [Stack](#tech-stack)
- [Cấu trúc và ownership](#modules)
- [Luồng request](#request-lifecycle)
- [Config và lifecycle](#server)
- [Database và transaction](database.md)

<a id="overview"></a>
<a id="tech-stack"></a>

## Stack

| Phần           | Công nghệ                                             |
|----------------|-------------------------------------------------------|
| HTTP / HTML    | Go, `net/http`, `html/template`                       |
| Database       | PostgreSQL trên host, `database/sql` + pgx            |
| Frontend       | TypeScript, Tailwind CSS, esbuild; Node 24+ để build  |
| Cache tùy chọn | Redis cho authorization, business cache và IP limiter |
| Kiểm thử       | Go test/race/vet và Node test runner                  |

Versions cụ thể theo [go.mod](../../go.mod) và [package.json](../../package.json).

<a id="modules"></a>

## Cấu trúc và ownership

| Nơi sửa                      | Trách nhiệm                                              |
|------------------------------|----------------------------------------------------------|
| `cmd/web`                    | Load config, mở tài nguyên, ghép ứng dụng và chạy server |
| `internal/server`            | Router, middleware, health, static assets, HTTP shutdown |
| `internal/modules/catalog`   | Catalog/customer/warehouse CRUD và form/table adapters   |
| `internal/modules/orders`    | Draft/items, confirm/cancel, price/address snapshots     |
| `internal/modules/inventory` | Adjust stock, balances, movements và idempotency         |
| `internal/modules/identity`  | Accounts, login/session, roles, permissions, bindings    |
| `internal/model`             | Entities, typed inputs và error contracts                |
| `internal/repository`        | SQL theo table và transaction adapters dùng chung        |
| `internal/web/shared`        | Page data, forms, rendering và helpers                   |
| `internal/web/workspace`     | Dashboard và settings                                    |

Controller nhận HTTP và validate input; use case điều phối nghiệp vụ;
repository sở hữu SQL; model giữ contract. Không copy entity sang từng module.
Orders gọi `inventory.Transaction` trên cùng SQL transaction để tránh transaction lồng.

<a id="request-lifecycle"></a>
<a id="go-flow"></a>
<a id="request-trace"></a>

## Luồng request

```text
Browser → Observe → Protect → Identify → Require
        → Controller → Use case / Repository → PostgreSQL
        → Render HTML / Redirect → Browser
```

- **Observe:** request ID, recovery, status/duration logs.
- **Protect:** security headers, CSRF, body limit và request timeout.
- **Identify:** session/settings; optional Redis snapshot vẫn qua DB version gate.
- **Require:** kiểm tra permission của action trước handler.
- **Mutation:** refresh quyền trong transaction, kiểm tra record/FK, lock và commit/rollback.
- **Response:** thành công thường redirect 303; validation 422 giữ lỗi/input; thiếu quyền 403.

Ví dụ danh sách products: controller đọc `page/page_size/q`, repository lấy rows/count,
labels batch theo IDs của trang, sau đó shared render HTML.
SPA fetch HTML, thay DOM, cập nhật history và khởi tạo lại components;
chi tiết frontend tại [Frontend](../frontend/README.md#spa).

Khi debug, bắt đầu từ `internal/server/router.go`, middleware, controller trong module,
repository tương ứng rồi `internal/web/shared/render.go`.
Quyền hiện tại theo [RBAC design](../rbac/design.md), không theo báo cáo row-scope cũ.

<a id="server"></a>

## Config và lifecycle

`cmd/web/run.go` load config/logger/locales → PostgreSQL → optional Redis → HTTP server.
Mỗi process dùng chung một DB pool; controller/repository không tự mở pool mới.

`.env` do Go load; process environment được ưu tiên, kể cả giá trị rỗng.
Không shell-source `.env`. Biến và giới hạn theo [.env.example](../../.env.example).

`/healthz` kiểm tra PostgreSQL; không thay kiểm tra toàn bộ luồng nghiệp vụ.
Khi nhận SIGINT/SIGTERM, HTTP server drain requests trước khi đóng DB/Redis.
Pool limits tính theo process, cần cộng tất cả instances khi sizing.

Migration và seed là lệnh riêng, không chạy ngầm khi web startup.
Assets/templates được embed: sửa source → `make build` → restart binary.
Lệnh setup/start nằm trong [Project README](../../README.md);
metrics/cache nằm trong [Vận hành](../operations/README.md).

[Docs](../README.md)
