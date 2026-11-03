# Security policy — trạng thái và quy tắc permission

Cập nhật 30/10/2026. **Policy runtime đã triển khai và có automated tests; chưa hoàn tất production sign-off.**
Đã đối chiếu source/test definitions và chạy `go test ./test/security ./test/model` (pass, cached).
Không chạy lại integration/staging suite hoặc truy vấn mode/grants DB đang chạy trong lượt này.

## Quyết định hiện tại: permission-only

Data access/record ownership/shared/assigned đã bỏ theo yêu cầu Tuan. Migration 0007 loại metadata này, giữ grants và
audit.
Có action permission là được truy cập mọi record của resource; thiếu action vẫn deny. `HasPermission` là public Gate,
role chỉ nhóm quyền. Xem [thiết kế hiện tại](../rbac/design.md#model) trước các báo cáo lịch sử 06C.

## Trạng thái implementation

| Hạng mục                                | Trạng thái                                                                                               | Source / evidence                                                                                                                                                           |
|-----------------------------------------|----------------------------------------------------------------------------------------------------------|-----------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| Syntax và giới hạn 64 ký tự             | Đã triển khai; create validate, edit metadata giữ code                                                   | [validator](../../internal/security/policies.go), [permission service](../../internal/modules/identity/permission.go), [syntax tests](../../test/security/policies_test.go) |
| DB catalog, metadata và tên hiển thị    | Đã triển khai; catalog code không tự tạo executable action                                               | [permission CRUD tests](../../test/web/permissions_test.go), [labels](../../internal/web/shared/render.go)                                                                  |
| Registry/bindings, granular và wildcard | Đã triển khai; granular không legacy fallback                                                            | [resolver model](../../internal/model/resource_permission.go), [cutover/wildcard tests](../../test/web/granular_rbac_test.go)                                               |
| Multi-role permission union             | Permission-only; không còn owner/shared/assigned                                                         | [RBAC model](../rbac/design.md#model), [permission-only tests](../../test/web/permission_access_test.go)                                                                    |
| UI và backend decisions                 | Đã triển khai; record controls dùng action permission gate                                               | [effective UI tests](../../test/web/effective_ui_test.go)                                                                                                                   |
| Versioned Redis và transaction recheck  | Đã triển khai; cache không thay DB source of truth                                                       | [cache tests](../../test/authorization/cache_test.go), [06F](../plans/dynamic_rbac/implementation.md#06f)                                                                   |
| Authorization audit                     | Đã có cho role grants, binding và cutover; giữ audit record-access lịch sử; không bao phủ mọi check/CRUD | [audit boundaries](#audit)                                                                                                                                                  |
| Browser/staging/restore                 | Còn mở; không suy production readiness từ tests local                                                    | [readiness gates](../deployment/ci_cd.md#readiness)                                                                                                                         |

## Permission code và metadata

Code mới dùng `capacity.resource:action` hoặc `resource:action`, ví dụ `catalog.products:update`,
`members:manage_roles`. Mỗi phần bắt đầu bằng chữ thường,
chỉ gồm chữ thường, chữ số hoặc gạch dưới; namespace phân tách bằng dấu chấm; cả code tối đa 64 ký tự. Code giữ cố định
sau khi tạo.
Tên hiển thị và nhóm được quản lý trong danh mục permission, có thể chỉnh sửa mà không đổi quyền đã gán.

| Code                      | Tên hiển thị mặc định        |
|---------------------------|------------------------------|
| `workspace:read`          | Xem không gian làm việc      |
| `workspace:update`        | Cập nhật không gian làm việc |
| `members:read`            | Xem thành viên               |
| `members:create`          | Thêm thành viên              |
| `members:manage_admins`   | Quản lý quản trị viên        |
| `members:manage_roles`    | Quản lý vai trò thành viên   |
| `members:delete`          | Xóa thành viên               |
| `projects:create`         | Tạo dự án                    |
| `projects:read`           | Xem dự án                    |
| `projects:update`         | Cập nhật dự án               |
| `projects:archive`        | Lưu trữ dự án                |
| `tasks:create`            | Tạo công việc                |
| `tasks:read`              | Xem công việc                |
| `tasks:update`            | Cập nhật công việc           |
| `tasks:archive`           | Lưu trữ công việc            |
| `comments:read`           | Xem bình luận                |
| `comments:create`         | Thêm bình luận               |
| `activities:read`         | Xem hoạt động                |
| `notifications:read`      | Xem thông báo                |
| `notifications:mark_read` | Đánh dấu thông báo đã đọc    |

Migration baseline tạo 20 catalog codes mẫu này và gán cho role `admin`; đây là seed history, không xác nhận grants DB
hiện tại.
Tên hiển thị trong bảng là ví dụ tiếng Việt; tên lưu mặc định trong migration là tiếng Anh, được dịch khi hiển thị.
Bốn code legacy `read`, `profile`, `manage`, `admin` vẫn được giữ cho metadata/compatibility; chúng chỉ được fallback
trong mode compatibility, không tự cấp business action khi mode granular.
Các code cũ đã lưu vẫn chỉnh sửa được; tạo permission mới phải đúng syntax trên. Wildcard resource:* đã bật ở 06D, chỉ
cho resource đã đăng ký; không có global wildcard.

## Backend và frontend dùng cùng code

`internal/security/policies.go` chỉ validate syntax; catalog/grants nằm trong database, không còn danh sách constants
mẫu.
Route khai báo action thật, ví dụ `catalog.products:update`; tạo code trong DB không tự tạo controller hay binding.
Bindings động và granular mode đã có trong [06D](../plans/dynamic_rbac/implementation.md#06d); compatibility chỉ dùng
trước cutover.

`Page.Can` gọi `User.Allows` với **registered action intent**, không kiểm tra tùy ý mọi catalog code. Ví dụ create
action:

```gohtml
{{if .Can "catalog.products:create"}}
    <a href="/products/new">{{.T "Create products"}}</a>
{{end}}
```

Danh sách role và form gán quyền đã tải catalog vào `Page.PermissionNames`.
`Page.PolicyName(code)` lấy tên từ map này rồi dịch theo locale; nếu code chưa có metadata thì hiển thị code.
Ví dụ trong phần hiển thị quyền của role:

```gohtml
<span title="tasks:create">{{.PolicyName "tasks:create"}}</span>
```

Mã trong `value`, `role_permissions`, session và `User.Can(code)` là code gốc, không phải tên đã dịch.
`HasPermission` là public Gate; `User.Can` giữ exact-grant semantics cho compatibility. Registered action resolve
bindings/wildcard.
Các nút theo record dùng cùng action gate; business state và quyền backend vẫn kiểm tra riêng.
Không có suy diễn giữa các action: `tasks:read` không tự cấp `tasks:update`, `members:manage_roles`
không tự cấp `members:manage_admins`. Backend kiểm tra lại quyền ở route; việc ẩn nút không thay thế authorization.

Repo hiện tại là ứng dụng catalog, chưa có chức năng projects/tasks/comments/notifications.
20 code mẫu được baseline đưa vào catalog để gán quyền. `tasks:create` chưa là registered executable action:
`Page.Can "tasks:create"` hiện deny dù user có exact grant; module tương lai cần đăng ký action/route, binding và
backend
enforcement trước khi dùng.
Permission tùy chỉnh vẫn có thể bind vào action có sẵn; không yêu cầu tên permission code bằng tên action intent.

<a id="audit"></a>

## Phạm vi audit

`authorization_audit` được append trong cùng transaction cho:

- `role.grants.update`: before/after permission grants khi lưu role.
- `record.access.update` / `record.create`: audit lịch sử được giữ; không còn phát sinh từ Data access đã bỏ.
- `policy.binding.update`: thay action binding.
- `policy.cutover`: guarded granular cutover và kết quả so sánh.

Source: [role writes](../../internal/modules/identity/role.go),
[policy writes](../../internal/modules/identity/policy.go), [audit repository](../../internal/repository/authorization_audit.go).
Audit insert lỗi làm transaction này lỗi; không dùng fire-and-forget goroutine.
Chưa có audit row cho mọi allow/deny decision hoặc mọi permission/user CRUD. Request logs/cache counters không thay thế
business audit. Đây là giới hạn hiện tại; audit coverage mở rộng cần scope riêng trước khi cam kết đầy đủ.

## Authentication và deployment notes

- New/change password dùng Argon2id **19 MiB, t=2, p=1**, random salt 16 bytes/key 32 bytes; PBKDF2 cũ chỉ verify
  compatibility.
  Login thành công không tự rehash PBKDF2 trong source hiện tại. Decoder giới hạn parameters trước allocate; profile
  không có env tuning.
- Mỗi hash đang chạy dùng memory đáng kể; chưa có global login/hash semaphore. Per-email/IP throttling không thay thế
  process-wide capacity limits.
- Session token random 32 bytes/64 hex, DB lưu SHA-256 digest, expiry 8 giờ; cookie HttpOnly/SameSite Strict.
  Register tạo active viewer, không nhận role/admin từ form; route/controller chịu validation input.
- Throttling lưu trong PostgreSQL, window 15 phút: login cho phép tối đa 8 attempts/email và 30/IP trước khi throttle;
  register tối đa 5/IP. IP hiện lấy từ `RemoteAddr`, không parse trusted forwarded headers.
- `Protect` đặt CSP/same-origin/no-store và CSRF; POST body giới hạn 64 KiB. Request timeout không tự ngắt được mọi
  CPU-bound password hash.
- **Trước proxy/TLS deployment:** cookie `Secure` hiện phụ thuộc `r.TLS != nil`, chưa có trusted-proxy/TLS-forwarding
  config.
  Nếu proxy terminate TLS rồi HTTP tới Go, không tự coi cookie Secure đã đúng; đồng thời IP throttle có thể gom mọi user
  vào IP proxy.
  Cần thiết kế/test trusted proxy + cookie policy hoặc TLS end-to-end trước production; không trust mọi `X-Forwarded-*`
  từ client.
- Demo credentials/seed là local fixtures. Không log password, DSN, session raw token hoặc cache payload chứa grants.
  Redis cần private network/ACL và namespace theo môi trường; snapshot checksum kiểm tra corruption, không thay Redis
  access control.

Source: [password](../../internal/security/password.go), [login](../../internal/modules/identity/login.go),
[session controller](../../internal/modules/identity/session_controller.go), [Protect](../../internal/web/middleware/security.go).

## Source locations

Policy syntax validation: `internal/security/policies.go`. Current grants: `model.User.Can`, read by
`repository.SessionRepository`. Role/permission services: `internal/modules/identity/role.go`, `permission.go`, shared
transaction/deletion rules in `access.go`. HTTP controllers and routes: `internal/modules/identity`; route requirements:
`internal/server/router.go` and feature `routes.go` files; permission display mapping: `internal/web/shared/render.go`
and `page_data.go`.

06F revoke dựa vào DB versions/epochs, không dựa TTL hoặc Pub/Sub. Snapshot schema/identity/version được kiểm tra;
lỗi cache fallback DB có giới hạn, lỗi DB fail
closed. [Runbook và restore boundary](../plans/dynamic_rbac/implementation.md#06f).

## Redis IP rate limiting

Middleware [rate_limit.go](../../internal/web/middleware/rate_limit.go) được compose trong HTTP stack:
`Observe → Protect → IP rate limit → Identify → route/Require`. Limit áp cho dynamic requests mọi method,
miễn `/healthz`, `/favicon.ico`, `/static/`. Login/register DB throttle hiện có vẫn hoạt động độc lập.

Cấu hình opt-in, cần rebuild/restart sau thay đổi:

```dotenv
RATE_LIMIT_REQUESTS=120
RATE_LIMIT_WINDOW=1m
REDIS_URL=redis://127.0.0.1:6379/0
```

Mặc định `RATE_LIMIT_REQUESTS=0` tắt middleware. Khi bật và không có Redis URL, dùng local memory ngay từ đầu.
Redis client riêng với timeout/pool theo Redis config, không retries; tổng số connections cần cộng cả auth cache pool.
Key namespace `REDIS_KEY_PREFIX:ip-rate:v1:<sha256(normalized-ip)>`, tách auth snapshot keys; không lưu raw IP.
Chọn prefix riêng nếu instances dùng quotas/windows khác nhau; các instances chia quota phải cùng policy/namespace.

- Fixed window bắt đầu từ request đầu mỗi IP: Lua `INCR + PEXPIRE + PTTL` nguyên tử. Over quota trả **429**,
  `Retry-After` (giây làm tròn lên), `Cache-Control: no-store`; header `X-RateLimit-Mode` là redis/local/fallback.
- Redis timeout/disconnect/error → local fallback; circuit cooldown 1 giây, chỉ một recovery probe/process sau cooldown.
  Không trả 500 chỉ vì Redis down; khi Redis trở lại, tự dùng Redis mà không restart.
- Shadow counters đếm cả traffic khỏe, tránh tặng quota local mới ngay khi Redis lỗi. Local map tối đa 10.000 IP,
  cleanup buckets hết hạn theo nhu cầu; không có background goroutine. Đầy map thì unknown IP nhận 429, không evict
  active quota.
- Fallback **theo process**, không bảo đảm global quota khi nhiều instances hoặc khi chuyển backend/window. Quota không
  được
  replay/sync về Redis khi recovery; restart/mất Redis keys có thể reset quota. Fixed-window boundary có thể cho burst
  gần 2 lần quota.
- Chỉ dùng `RemoteAddr`, normalize IPv4-mapped IPv6; bỏ qua `X-Forwarded-For`/`X-Real-IP` không đáng tin.
  Trước reverse proxy phải giải quyết trusted-client-IP gate; hiện proxy có thể gom toàn bộ users vào cùng quota.
  Đây là rate limit request, không phải bảo vệ DDoS ở network edge hoặc concurrency semaphore cho password hashing.

Tests: [rate_limit_test.go](../../test/middleware/rate_limit_test.go) bao phủ local/concurrency/expiry/IP normalization,
capacity/disabled và Redis atomic shared quota, outage shadow fallback/circuit recovery với Redis subprocess cô lập.
