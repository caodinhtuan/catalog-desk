# RBAC — permission-code gates

Cập nhật 30/10/2026 theo quyết định Tuan: **bỏ Data access và row-level scopes**. Quyền áp dụng cho toàn
resource/action.
Các báo cáo 06C/06E cũ trong plans là lịch sử, không phải behavior hiện tại.

- [Model và Gate API](#model)
- [Accounts và sessions](#accounts)
- [Các quyết định thiết kế](#decisions)
- [Lịch sử review](#review)

<a id="model"></a>

## Model và Gate API

```text
User → user_roles → Roles → role_permissions → Permissions
                                              ↓
                                HasPermission(code) → allow/deny
```

Role gom permission để cấp nhanh. Middleware, service và templates không dựa tên role admin/director/intern để cấp
business rights.
Các protected-system-role/last-admin invariants là ràng buộc quản trị riêng, không phải role-name bypass nghiệp vụ.
Schema core giữ 5 bảng, PK permission/role là code; `users.role` chỉ primary display/compatibility.
Runtime chưa hỗ trợ direct-user grants; user nhận union quyền từ các roles.

| API                                 | Contract                                                                                                        |
|-------------------------------------|-----------------------------------------------------------------------------------------------------------------|
| `User.HasPermission(code)`          | Public Gate. Registered action resolve binding/exact/resource wildcard; code khác kiểm tra exact assigned grant |
| `User.Allows(intent)`               | Resolver của registered/bound actions; deny unknown action/missing binding                                      |
| `User.Can(code)` / `Role.Can(code)` | Exact-grant primitives tương thích, không suy wildcard/action                                                   |
| `Page.Can(intent)`                  | UI wrapper gọi public Gate                                                                                      |
| `Require(intent)`                   | HTTP gate; guest redirect login, thiếu quyền trả 403                                                            |
| Transaction refresh                 | Đọc lại current DB grants/bindings dưới shared policy lock trước mutation                                       |

Ví dụ code thuộc resource hiện tại:

```go
if !user.HasPermission("catalog.products:delete") {
    // Return 403; không gọi delete.
}
```

Permission code và action intent mặc định trùng nhau, ví dụ `catalog.products:update`. Admin có thể rebind action tới
custom code. Khi đó action gate xét binding hiện tại, không cho permission cũ tiếp tục mở action.
Tạo permission code không tự tạo route/module; endpoint mới vẫn cần registry/binding và middleware/service checks.
Không dùng display name đã dịch làm ability key.

Resource wildcard `catalog.products:*` bao gồm actions đã đăng ký/binding của Products, không cấp quyền
Categories/Orders;
không hỗ trợ global wildcard hoặc arbitrary prefix match. Multiple-role union không có explicit deny; revoke phải gỡ mọi
nguồn grant, kể cả role thứ hai/wildcard.

### Permission lookup và snapshot

Core model tại [`rbac.go`](../../internal/model/rbac.go). `SetPermissions` clone danh sách và dựng read-only position
index;
hit verify phần tử slice để tránh stale allow nếu caller sửa projection. Hit O (1), miss/fallback O (n).
`RebuildAuthorization` dùng chung DB/Redis, thay derived fields thay vì append grants cũ. `User` và `Role` dùng thống
nhất pointer receivers cho read/mutation methods, tránh copy projection lớn khi check quyền. Concurrent reads được hỗ
trợ;
concurrent model mutation không được hỗ trợ. `Role.Members`/`Permission.Roles` là counts được dùng, không xóa.

Optional Redis cache chỉ roles/grants/bindings/mode; session expiry/active/revocation/versions vẫn kiểm tra PostgreSQL.
Snapshot schema **2**, namespace registry **permission-2** tránh dùng cache cũ. Version/epoch invalidation và mutation
DB recheck vẫn giữ. TTL không phải revoke boundary. Redis outage có bounded fallback; DB authorization error fail
closed.

### Bỏ Data access — migration 0007

- Không còn `/data-access`, sidebar item, owner/shared/assigned form hoặc scope selector trong Role editor.
- Repositories kiểm tra permission cho toàn resource; không query bảng access cho từng record hoặc render button.
- Migration [0007](../../migrations/0007_permission_only_authorization.sql) drop record synchronization
  triggers/function,
  `record_access`, `record_assignments` và `role_permissions.data_scope`; giữ business rows, users, grants/bindings và
  audit lịch sử.
- User có `catalog.products:read` xem mọi product; update/delete vẫn cần permission riêng. Đây là mở rộng từ row scope
  sang
  resource access có chủ đích theo yêu cầu Tuan, không phải bảo toàn quyền own/assigned cũ.
- Apply migration bằng binary mới và restart toàn instances. Binary cũ cần các bảng/cột đã drop, không dùng để rollback
  HTTP;
  cần forward fix hoặc phục hồi DB/binary đã xác nhận tương thích. Không sửa migrations 0001–0006, không chạy seed-reset
  để upgrade.

<a id="accounts"></a>

## Accounts và sessions

Register tạo active viewer, không nhận role/admin từ public form. User editor gán nhiều roles; profile không tự gán
quyền.
Role/permission CRUD giữ metadata names/groups, in-use/system protection và last-effective-admin guards dưới transaction
lock.

Passwords mới dùng Argon2id; PBKDF2 cũ chỉ verify, không auto rehash khi login. Token random, DB giữ digest, expiry 8
giờ;
account/password/active changes và logout thu hồi sessions theo lifecycle hiện tại. Session metadata/profile không lấy
từ Redis snapshot.
DB login/register throttle và middleware Redis IP limiter là hai lớp độc lập; proxy/TLS và hash-capacity limits xem
[security policy](../security/policy.md).

<a id="decisions"></a>

## Quyết định thiết kế

Lấy ý tưởng Laravel Gate/Spatie: kiểm tra khả năng qua permission thay tên role. Laravel Gate/Policy là abstraction
kiểm tra authorization; role/permission management là lớp bổ sung. Tham
chiếu [Laravel authorization](https://laravel.com/framework/docs/13.x/authorization).

Không triển khai per-record ownership/assignments, tenant isolation, global wildcard hoặc tự bypass business actions
bằng role name.
Nếu tương lai cần điều kiện theo record/tenant phải thiết kế policy riêng, không khôi phục bảng ACL cho mọi row ngầm
định.
Prometheus/OpenAPI/demo/additional linter còn là ý tưởng tùy chọn; CI/staging
theo [Plan 07](../plans/data_migration_cicd/plan-07-data-migration-cicd.md).

<a id="review"></a>

## Lịch sử review và verification

Review cũ về IDOR/row scope đã được thay đổi scope sản phẩm: user có action hiện được quyền trên mọi record của
resource.
Các regression quan trọng vẫn là deny khi thiếu action, unknown binding, inactive/guest, direct POST, transaction
revoke,
wildcard/rebind, multi-role union, last-admin và bounded Redis fallback.

- [Permission-only HTTP tests](../../test/web/permission_access_test.go)
- [Mutation recheck/concurrency](../../test/repository/permission_query_test.go)
- [Wildcard/cutover tests](../../test/web/granular_rbac_test.go)
- [Model/index tests](../../test/model/rbac_test.go)
- [Migration preservation tests](../../test/migrations/permission_only_test.go)
- [Redis tests](../../test/authorization/cache_test.go)

Benchmark HTTP 06G JSON là baseline lịch sử trước thay đổi permission-only; không coi đó là kết quả sau refactor.
Browser/staging/load/restore và pipeline vẫn cần evidence riêng; xem [readiness](../deployment/ci_cd.md#readiness).

Validation permission-only ngày 30/10/2026: `make check build` pass (frontend/typecheck, vet, race/integration và
assets/binary).
`make migrate` đã apply local lúc 13:17 (+07); cần server reload/restart để dùng binary/assets mới.
Không xác nhận staging/production hoặc browser UI trong lượt này.

Smoke binary mới trên port tạm 18086: `/healthz` 200, `/login` 200, `/data-access` 404; server tạm đã dừng.
Port 4040 không kết nối được tại lúc kiểm tra; chưa xác nhận browser trên port đó.

<a id="seed-bootstrap"></a>

## Bootstrap và roles ban đầu

`make migrate` → cấu hình `BOOTSTRAP_ADMIN_NAME/EMAIL/PASSWORD` → `make seed`.
Chỉ dùng bootstrap với DB chưa có users và default action bindings. Bootstrap dùng granular mode,
transaction + locks, tạo một admin và audit; không có demo data hoặc mật khẩu mặc định.
Chạy lại không reset password, bật lại user hoặc khôi phục grant đã thu hồi.
DB đã có users phải quản trị qua UI và luồng cutover hiện có, không chạy seed để đồng bộ quyền.

| Role code | Quyền ban đầu |
|---|---|
| `admin` | Toàn bộ registered actions; quản trị users/RBAC/settings |
| `manager` | Catalog/customer/order/stock operations; không delete, không quản trị users/RBAC/settings |
| `catalog_editor` | Read/create/update products/categories/brands/tags |
| `sales_operator` | Customers/addresses read/create/update, order processing; product/warehouse/stock read |
| `inventory_operator` | Stock read/adjust; product và warehouse read |
| `auditor` | Read business data |
| `viewer` | Member mới: chỉ own profile, chờ gán business role |

Roles nghiệp vụ có profile/dashboard; Member chỉ profile. Không có owner/shared/assigned hoặc tenant scope:
permission áp cho toàn resource. Các role trên là template ban đầu, admin có thể tùy chỉnh sau đó.
Không seed wildcard. Admin còn giữ 4 legacy codes cho invariant của protected-role editor;
granular action gates vẫn dùng permissions cụ thể. Các sample permissions projects/tasks/members
được loại khỏi fresh bootstrap, không sửa migrations cũ hoặc xóa grants trên DB đang dùng.

`make seed-demo` cần `DEMO_PASSWORD` và môi trường local/development/test (`APP_ENV` unset được coi là local).
Demo tạo các tài khoản theo role để thử UI; không chạy được trên DB có production bootstrap audit.
`APP_ENV=production` chặn demo seed thông thường; `make seed-reset` vẫn cho phép reset toàn bộ application data. Không tự tạo business user thật ngoài admin đầu tiên;
admin tạo user và gán nhiều roles qua UI theo công việc được giao.

Khi cần refresh toàn bộ dữ liệu, cấu hình `DEMO_PASSWORD` rồi chạy `make seed-reset`.
Reset được ưu tiên, kể cả DB đã bootstrap hoặc `APP_ENV=production`: tạo lại schema/migrations,
7 roles, 7 demo users và toàn bộ fixtures; users/grants/audit/sessions cũ bị thay thế.
Nếu migrate hoặc seed lỗi, toàn bộ reset rollback về dữ liệu trước đó.
