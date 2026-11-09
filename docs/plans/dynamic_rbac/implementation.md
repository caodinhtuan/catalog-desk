# Plan 06A–06F — lịch sử triển khai

Các phase dưới đây là evidence lịch sử. Contract hiện tại là [permission-only RBAC](../../rbac/design.md); row
scopes/Data access đã bỏ từ migration 0007.

<details>
<summary>06A — Contract và baseline multi-role</summary>

## 06A — Contract và baseline multi-role

> Báo cáo lịch sử: Data access/row scopes đã bỏ trong migration 0007. Hành vi hiện tại
> theo [RBAC design](../../rbac/design.md); kết quả local giữ theo ngày, không phải evidence staging/production.

<a id="06a"></a>

## Plan 06A — Resource/action và data-scope contract

Cập nhật 29/10/2026. Contract cho các phase 06C–06E; migration owner/assignment và scoped SQL đã có
ở [06C](#06c).
Phần multi-role runtime 06B đã được triển khai riêng. Quyết định chia sẻ/ownership data cũ cần được chốt bằng mapping
nghiệp vụ trước cutover, không suy đoán từ người đăng nhập hoặc tên role.

### Actor và grant

Actor đến từ session hợp lệ; backend không nhận actor_id/scope từ form. Permission được cấp qua
user_roles → roles → role_permissions; snapshot giữ provenance theo role. users.role chỉ là primary role phục vụ
hiển thị/tương thích. Không có assignment thì không có effective permission, kể cả users.role có giá trị admin.

Action grant là union của các role. Với record scope, điều kiện là tồn tại một role đồng thời cấp action và cho phép
record: read-all ở role A không được dùng để mở rộng update-own của role B. Runtime 06C đã enforce action/scope pairing
và scoped queries; legacy grants all còn giữ tương thích.

### Registry và data contract đích

| Resource                             | Actions                                       | Scope/quan hệ đích                                                           |
|--------------------------------------|-----------------------------------------------|------------------------------------------------------------------------------|
| workspace.dashboard                  | read                                          | Widget dùng scope của resource nguồn; không query global trước khi ẩn widget |
| workspace.settings                   | read, update                                  | Singleton workspace, grant quản trị rõ; không suy từ tên role                |
| catalog.products                     | read/create/update/delete                     | owner_user_id + policy chia sẻ riêng nếu được duyệt                          |
| catalog.categories / brands / tags   | read/create/update/delete                     | own/shared theo visibility và policy; không suy cả bảng là public            |
| catalog.customers                    | read/create/update/delete                     | owner_user_id; all chỉ khi được cấp rõ                                       |
| catalog.customer_addresses           | read/create/update/delete                     | Kế thừa customer cha; FK không vượt scope                                    |
| catalog.warehouses                   | read/create/update/delete                     | Warehouse assignment; policy all quản trị riêng                              |
| inventory.stock                      | read, adjust                                  | Warehouse được phép AND product được phép; movement/balance cùng scope       |
| sales.orders                         | read/create/update/confirm/cancel             | owner_user_id; item/snapshot theo order, validate customer/warehouse/product |
| identity.users                       | read/create/update/manage_roles/manage_admins | Capability quản trị, profile bản thân không cấp users list                   |
| identity.roles                       | read/create/update/delete                     | Capability quản trị; effective-admin invariant áp cho mọi role               |
| identity.permissions / identity.rbac | CRUD / manage                                 | Governance, bindings/grants/audit; không cho tự nâng role qua profile        |
| identity.profile                     | read, update                                  | Current user, không nhận target user từ body                                 |

Code theo capacity.resource:action. Action tạo record không tự cấp quyền đọc resource liên quan; options chỉ trả những
field/record tối thiểu mà form cần và policy cho phép. Update không imply read/create/delete.
Resource wildcard ở Plan 06 mục 3.1 vẫn chịu data scope và invariant; wildcard runtime đã bật trong phase 06D; scope vẫn
enforce.

### Luồng authorization và response

Cookie → Identify active actor/current assignments → snapshot → Require action → scoped use case/repository.
Query list/count/search/lookup/dashboard phải filter scope trước COUNT/LIMIT. Detail/mutation query theo ID + scope.
Thiếu action: 403. ID ngoài scope: 404. Policy/DB failure: lỗi server phù hợp, deny. Chưa login: redirect login.
Mutation nhạy cảm recheck current grants/owner/assignment trong transaction. Frontend dùng cùng resolver để hiển thị;
frontend ẩn nút không thay backend enforcement.

Public routes hiện có: login/register, POST preferences (chỉ own preferences qua session/cookie hiện hành), static
assets,
favicon và healthz; POST vẫn đi qua CSRF/body protections theo router. Logout chỉ cần authenticated. Phase 06C cần route
coverage check đối chiếu toàn bộ public/protected routes, không suy permission từ method/handler name.

### Migration và dữ liệu cũ

Create mới gán owner từ actor; created_by là audit riêng. Owner transfer cần quyền/audit riêng. Dữ liệu cũ chưa xác định
owner/assignment phải có mapping được duyệt hoặc quarantine cho recovery admin, không tự nhân bản/gán cho mọi user.
Schema expand và backfill phải bảo toàn customer/address, order/item, warehouse/product và stock invariant.
Không bật data cutover trước fixtures A/B, query/index plans và rollback target đã enforce scope tương thích.

### Baseline trước multi-role và sau 06B

Query tracer trên schema test: Products 6, POST login 10, Users 5, Role new 3. Sau 06B giữ cùng budgets.
Với user gán 17 role, Products vẫn 6 queries (test TestMultiRoleRequestDoesNotAddQueriesPerRole).
Chưa đo CPU/RSS/p95 cho scoped SQL hoặc Redis; không coi query count là latency/load benchmark.

### Gates còn lại

- Review mapping owner/assignments data thật trước cutover; schema 0004 không tự đoán owner.
- Typed scope predicates, same-role resolution và tests A/B/FK/revoke đã triển khai; xem báo cáo 06C.
- Chuyển mọi sidebar/button/widget sang cùng resolver, kết thúc read/manage/admin fallback theo cutover có version.
- Redis version/invalidation/outage theo phase 06F; cache không thay scoped queries.

### Chi tiết implementation 06C

Ownership/shared nằm trong record_access, assignments trong record_assignments, không phải cột mới trên domain tables.
Address kế thừa customer. Creator được ghi qua record.create audit; owner có thể chuyển bởi admin. Scope shared
không tự bao gồm own. Related catalog shared được dùng làm lookup tối thiểu; warehouse vẫn cần scope phù hợp.
Xem [báo cáo 06C](#06c) cho graph rules, migration snapshot và giới hạn compatibility.



</details>

<details>
<summary>06C — Record scopes đã loại bỏ</summary>

## 06C — Record scopes đã loại bỏ

> Báo cáo lịch sử: Data access/row scopes đã bỏ trong migration 0007. Hành vi hiện tại
> theo [RBAC design](../../rbac/design.md); kết quả local giữ theo ngày, không phải evidence staging/production.

<a id="06c"></a>

## Plan 06C — Phạm vi dữ liệu theo người dùng

Triển khai backend ngày 29/10/2026. Đây là bước trung gian của [Plan 06](plan-06-dynamic-rbac.md), chưa phải toàn bộ
RBAC production hoàn tất.

### Schema và object mapping

Migration [0004_record_data_scopes.sql](../../../migrations/0004_record_data_scopes.sql) bổ sung:

| Table / field               | Model / repository                                | Vai trò                                                                               |
|-----------------------------|---------------------------------------------------|---------------------------------------------------------------------------------------|
| role_permissions.data_scope | Role.Scopes / RolePermissionRepository            | Scope gắn với từng grant của từng role                                                |
| record_access               | RecordAccess / RecordAccessRepository             | Owner và shared của từng record thuộc resource đã đăng ký                             |
| record_assignments          | RecordAssignment / RecordAssignmentRepository     | Gán record cho user, kể cả warehouse                                                  |
| authorization_audit         | AuthorizationAudit / AuthorizationAuditRepository | Actor, request ID, before/after khi tạo record, đổi access hoặc lưu grants/scope role |

Metadata ownership nằm trong bảng phụ, không thêm owner vào mỗi domain table. Registry gồm categories, brands, tags,
products, customers, customer_addresses, warehouses và orders. Trigger tạo/xóa metadata cùng domain record.
Address kế thừa access của customer; metadata riêng của address không được dùng để mở rộng quyền.
Không có FK polymorphic từ metadata tới từng domain table; registry whitelist và triggers duy trì liên kết đó.

### Quyết định quyền

| Scope    | Điều kiện                                                        |
|----------|------------------------------------------------------------------|
| own      | owner_user_id bằng actor hiện tại                                |
| assigned | Actor có trong record_assignments                                |
| shared   | Record có shared=true; vẫn phải có action grant với scope shared |
| all      | Grant của action đó được cấp scope all rõ ràng                   |

Các scope là những lựa chọn riêng, không tự bao gồm nhau. Muốn own + assigned có thể cấp cùng action qua hai role.
Snapshot giữ role/grant/scope provenance. Read-all không mở rộng update-own. Một action/scope phải bao phủ toàn bộ
quan hệ đang thao tác; không ghép scope từ các action khác nhau để vượt kiểm tra graph.

Product validates category/brand/tags; order validates customer/warehouse/product và address đúng customer;
inventory validates warehouse AND product. Related catalog records được đánh dấu shared có thể dùng làm lookup tối
thiểu cho form phụ thuộc, không tự cấp quyền mở trang resource đó. Warehouse không tự được mở qua shared lookup.
Dashboard dùng scope của từng nguồn dữ liệu; filter warehouse/product chỉ là filter bổ sung.

### Request lifecycle

1. Identify đọc session, active user, roles/grants/scopes trong một query.
2. Require kiểm tra action và đặt actor + intent + request ID vào context.
3. Repository áp scope SQL trước COUNT, ORDER, LIMIT cho list/detail/options/dashboard.
4. Mutation mở transaction, lấy shared advisory lock chung với exclusive lock của thao tác quản trị quyền.
5. Re-read authorization hiện tại; kiểm tra lại action và record/FK graph trong transaction rồi mới ghi.
6. Create gán owner từ actor và assignment cho creator, ghi audit cùng transaction; không nhận owner từ body.

Thiếu action hoặc principal: deny/403. ID ngoài scope: 404. Input không hợp lệ: 422. Lỗi DB không chuyển thành allow.
[record_scope.go](../../../internal/repository/permission_query.go) chứa predicates, parameter binding và transaction
recheck.
SystemContext là đường trusted dành cho fixture/maintenance; production HTTP không được gọi, có architecture test bảo
vệ.

### UI và cách thử

Role editor có dropdown scope cho grant nghiệp vụ. Khi sửa role mà client không gửi scope, scope đã lưu được giữ nguyên.
Core bootstrap admin grants không được thu hẹp. Identity/profile/governance không dùng record-scope dropdown.

Admin mở `/data-access`, chọn resource và record để đổi owner, shared và assigned users. Addresses chỉnh qua customer.
Thay đổi access và role scope được audit trong cùng transaction. Route quản trị này còn dùng capability legacy admin,
chờ granular governance cutover 06D; không suy quyền từ tên role.

Để thử isolation: tạo role chỉ có `catalog.products:read`/`update` với scope own, gán cho A và B, tạo dữ liệu qua mỗi
account. A không được list/detail/update record của B. Với assigned, admin gán record cho A rồi gỡ assignment để kiểm
tra request tiếp theo bị từ chối. Không giữ legacy read/manage scope all trên account thử nếu muốn quan sát isolation.

### Dữ liệu local và migration

Đã apply 0004 trên DB local ngày 29/10/2026: 3 users, 100 grants, 180 products, 84 customers, 84 orders;
tổng stock units 2.159.746 giữ nguyên. Backfill tạo 680 access records, chưa gán owner cho record nào.
Đây là snapshot kiểm tra lúc migration, không phải số liệu cố định của ứng dụng.

Không đoán owner từ account đăng nhập, tên role hay session lịch sử. Record cũ null owner/private không hiển thị cho
scope own/assigned/shared cho đến khi admin chủ động map; grant all vẫn truy cập được.
Migration giữ scope all cho các grant legacy read/profile/manage/admin để bảo toàn hành vi cũ. Vì vậy user còn
legacy broad grants vẫn có thể thấy toàn bộ dữ liệu: đây chưa phải cutover riêng tư toàn hệ thống.
Mapping dữ liệu thật và access diff cần review trước staging/production. Không rollback về binary chưa enforce scope.

### Validation và phần còn lại

Tests trên schema PostgreSQL cô lập phủ A/B, list/count/detail/write/options/dashboard, FK injection, spoof owner,
read-all/update-own, shared lookup, address inheritance, assignment revoke, policy change cạnh tranh và audit.
Migration tests phủ fresh/repeat/upgrade từ 0003; architecture test cấm SystemContext trong production.
Kết quả cuối ngày 29/10/2026: `make check build` pass (9 frontend tests, go vet, toàn bộ Go race tests và
production build). Markdown local links và `git diff --check` pass. Chưa kiểm tra UI trực tiếp bằng browser.

06D sau đó đã triển khai wildcard/bindings và local granular cutover: xem [06D report](#06d).
Snapshot compatibility/all ở mục trên là trạng thái lúc 06C; local hiện granular, broad scopes đã được bảo toàn.
Chưa có benchmark p95/CPU/RAM cho scoped queries, unified row-action UI hoặc Redis. Các bước này tiếp tục ở 06E–06G.
Production cần rehearsal backfill/locks/rollback theo
[Plan 07](../data_migration_cicd/plan-07-data-migration-cicd.md); không coi apply local là bằng chứng deploy production.



</details>

<details>
<summary>06D — Granular cutover</summary>

## 06D — Granular cutover

> Báo cáo lịch sử: Data access/row scopes đã bỏ trong migration 0007. Hành vi hiện tại
> theo [RBAC design](../../rbac/design.md); kết quả local giữ theo ngày, không phải evidence staging/production.

<a id="06d"></a>

## Plan 06D — Granular authorization, bindings và wildcard

Implementation ngày 29/10/2026, sau [06C](#06c). Backend hỗ trợ hai mode do server lưu trong DB;
không đọc mode từ cookie, query string hoặc form action thông thường. UI thống nhất theo từng action/record thuộc 06E.

### Database và source

| Object                         | Mapping / trách nhiệm                                                                 |
|--------------------------------|---------------------------------------------------------------------------------------|
| authorization_policy           | model.AuthorizationPolicy; singleton mode compatibility/granular                      |
| resource_permissions           | model.ResourcePermission / ResourcePermissionRepository; action → permission catalog  |
| rbac_role_allows(role, intent) | SQL function phục vụ effective-admin invariants, cùng semantics binding/mode/wildcard |
| model resource registry        | Resource/action ứng dụng thực sự hỗ trợ, không phải danh sách ai được cấp quyền       |
| SessionRepository              | Snapshot roles/grants/scopes + mode + bindings trong một query                        |
| identity/policy.go             | Preview, rebind, transactional backfill/cutover, access diff và audit                 |
| identity/policy_controller.go  | GET /authorization, POST bindings/cutover                                             |

Migration [0005_granular_authorization.sql](../../../migrations/0005_granular_authorization.sql) thêm 54 bindings và 16
permission definitions identity còn thiếu. Fresh catalog có 78 permissions; không tạo wildcard hoặc cấp grants tự động.
Migration bắt đầu ở compatibility, không tự cutover. FK chặn xóa permission còn được action binding sử dụng.
Historical migrations giữ nguyên; seed-reset nhận diện tables/function mới nhưng không chạy reset trên DB thật.

### Resolver và wildcard

Resolver trước hết yêu cầu active user, mode hợp lệ, action trong registry và binding tồn tại. Sau đó tìm exact grant
mà binding trỏ tới hoặc resource wildcard. Chỉ compatibility mới xét legacy_code của binding.
Granular hoàn toàn bỏ qua read/profile/manage/admin khi cấp action, kể cả những rows đó vẫn tồn tại trong role.
User.Can dùng để xem raw grant/catalog; User.Allows là quyết định cho action ứng dụng.

Ví dụ Products update bind tới business.stock:edit_product: grant custom đó cho phép action Products update;
không tự tạo action business.stock:edit_product hoặc controller mới. catalog.products:* vẫn cho phép Products update
sau rebind, nhưng không cho phép Categories, resource có tên gần giống, unknown action hay action thiếu binding.
Wildcard chỉ nhận dạng resource:* với resource trong registry; không có global/prefix/mid-string wildcard.
Không có explicit deny: muốn revoke cần bỏ mọi exact/wildcard grant trên mọi role đang cấp action đó.

Scope lấy từ chính grant đã match (kể cả custom permission/wildcard). Read-all không mở rộng update-own;
wildcard không bypass ownership, assignment, FK graph, validation hay stock invariants của 06C.
Role form nhận biết custom permission được bind tới resource có scope mà không query cho từng checkbox.

### Luồng quản trị

Admin vào /authorization để xem mode và preview. Chọn Edit trên một binding để mở một form autocomplete;
không render một combobox cho mỗi action. Rebind cần checkbox xác nhận tác động, kiểm tra registered action,
permission exact có thật, transaction governance guard và effective-admin count; before/after được audit.
Chặn wildcard làm binding target; wildcard chỉ là grant theo resource.

Các route identity chuyển sang canonical identity.resource:action. Administrative mutations vẫn yêu cầu
identity.rbac:manage bổ sung, cùng action hiện tại được recheck dưới exclusive advisory lock. Đây là governance
boundary hiện tại: chỉ có identity.roles:update chưa đủ sửa role nếu thiếu capability quản trị RBAC.
SaveUser còn kiểm tra users:create/update, manage_roles khi thay assignments, manage_admins khi thao tác admin.
Effective administrator tính theo binding/governance grant trên mọi role, không theo tên role hoặc users.role.
Core legacy metadata của bootstrap role vẫn được bảo vệ trong compatibility window; không phải business bypass.

Profile update rechecks identity.profile:update trong transaction, actor chỉ sửa chính mình. Nó lấy user row lock
FOR UPDATE ngay ở authorization read để tránh nâng hai shared locks thành exclusive locks khi lưu đồng thời.
Business writes giữ shared policy lock và re-read snapshot; thay grant/binding/mode không làm stale request ghi trái
quyền.

### Cutover có kiểm tra

1. Preview đọc grants/scopes hiện tại, báo số grant thiếu và xung đột scope.
2. POST /authorization/cutover yêu cầu xác nhận CUTOVER và identity.rbac:manage.
3. Trong cùng transaction/exclusive policy lock, kiểm tra đầy đủ 54 executable-action bindings.
4. Chuyển grant legacy sang permission mà action hiện đang bind, theo grant thực của role, không theo tên role.
5. Giữ custom grants/labels/memberships; preserve scope. Nếu legacy all và exact own thì exact chuyển all để giữ
   effective access vốn đã all. own + assigned/shared không biểu diễn được trong một grant → reject, cần tách role
   hoặc thống nhất policy; không tự chọn all để giải quyết.
6. So sánh per-role/action/effective scopes trước và sau. Khác nhau → rollback toàn bộ. Chuyển mode granular,
   backfill grants và audit policy.cutover cùng transaction; audit giữ roles/scopes và decisions trước/sau.
7. Request sau đọc mode/bindings mới; không cần đăng nhập lại. POST cutover lặp lại bị từ chối.

Cutover bảo toàn quyền đang có, không tự thu hẹp dữ liệu hoặc gán owner cho record cũ. Sau đó admin có thể gỡ riêng
catalog.products:delete; manage còn tồn tại không cấp lại delete. Bỏ checkbox action không vô hiệu wildcard còn tồn tại.
Không có nút quay về compatibility: sau revoke granular, bật legacy fallback có thể mở lại quyền đã bị gỡ.

### Rollout và rollback

Deploy binary hiểu 0005 và data scopes, chạy make migrate, xem preview/access diff, thử bằng accounts A/B rồi cutover.
Không chạy binary cũ sau cutover: nó bỏ qua mode và có thể cấp quyền từ legacy rows. Rollback chỉ về binary hiểu
multi-role + scopes + mode/bindings/wildcard, hoặc forward fix/khóa endpoint. Không xóa migration history để downgrade.
Mọi instance phải dùng resolver tương thích trước khi switch mode; staging/production rehearsal thuộc Plan 07.
Mode trong DB áp cho toàn application database, không phải lựa chọn riêng từng browser/user.

### Validation

Tests phủ confirmation/permission checks, atomic conflict rollback, registered binding coverage, existing upgrade
không đổi grants/users, custom binding, missing binding fail-closed, wildcard namespace/scope, stale mutation recheck,
last-admin rebind protection, profile concurrency và audit. Full frontend/Go vet/race/build được chạy cuối phase.
Query budgets vẫn có regression tests; snapshot lớn hơn vì thêm 54 bindings. Chưa đo p95/CPU/RSS cho snapshot mới.
Chưa kiểm tra trực tiếp UI qua browser hoặc deploy staging/production; không suy production readiness từ tests local.

Phần tiếp theo: 06E thống nhất sidebar, buttons và row-specific controls với resolver; 06F Redis version/invalidation;
06G benchmark và staging/production rehearsal. Owner mapping 680 record cũ vẫn là công việc nghiệp vụ cần review.

### Kết quả local ngày 29/10/2026

Đã chạy make migrate và guarded cutover trên catalog-desk local; mode hiện là **granular**.
Preview không có scope conflict; 60 grants được bổ sung, tổng 100 → 160. Access diff per-role/action/scopes bằng nhau
trước/sau mới cho commit; policy.cutover audit ghi trong cùng transaction, request ID plan-06d-local-cutover.
Giữ nguyên 3 users, 680 metadata records (0 owner), 180 products, 84 customers, 84 orders và 2.159.746 stock units.
Đây là snapshot lúc kiểm tra, không phải số liệu cố định. Scope all đã được bảo toàn từ quyền cũ, không tự thu hẹp.
Sau build/restart, mở /authorization để xem mode và bindings. Server cổng 8080 không chạy tại lúc kiểm tra;
chưa xác minh trực tiếp bằng browser. Các HTTP regression tests dùng schema test cô lập đã qua.

Validation cuối: make check build pass (9 frontend tests, go vet, toàn bộ Go race suite và production build).
Các query-budget regression tests cũng pass; chưa đo benchmark latency/resource hoặc rehearsal staging/production.

### Bổ sung preflight sau khi tổ chức lại docs

Trang /authorization báo rõ registered actions thiếu binding ở cả compatibility và granular mode. Khi còn thiếu,
UI disable cutover; POST trực tiếp vẫn bị backend chặn trong transaction, không đổi mode/grants và không ghi audit thành
công.
Preview cũng liệt kê role / permission / scope trước → sau khi exact scope phải chuyển thành all để giữ effective access
vốn được legacy grant all cấp. Scope conflicts vẫn chặn cutover thay vì tự giải quyết bằng all.
Coverage helper dùng chung giữa preview và transaction guard để hai bên không lệch rule.

Regression tests bổ sung kiểm tra missing binding không gây partial write/audit và scope preservation có Decisions
trước/sau bằng nhau trong audit. Không chạy lại cutover hoặc sửa grants DB local thật cho phần bổ sung này.

Validation bổ sung: `make check build` pass (9 frontend tests, vet, Go race suite và production build);
399 local Markdown links và `git diff --check` pass. UI browser/staging rehearsal vẫn theo giới hạn đã ghi phía trên.



</details>

<details>
<summary>06E — Effective UI</summary>

## 06E — Effective UI

> Báo cáo lịch sử: Data access/row scopes đã bỏ trong migration 0007. Hành vi hiện tại
> theo [RBAC design](../../rbac/design.md); kết quả local giữ theo ngày, không phải evidence staging/production.

<a id="06e"></a>

## Plan 06E — Effective authorization UI

Ngày cập nhật: 2026-10-29. Code và automated tests đã hoàn tất; browser/SPA và staging rehearsal chưa thực hiện trong
lượt này.

### Hành vi đã triển khai

- Sidebar desktop/mobile, header/footer, dashboard widgets và các nút dùng canonical action qua `User.Allows`.
- Create/Edit/Delete/Confirm/Cancel/Adjust độc lập theo action. Read-all/update-own chỉ hiện Edit cho record own.
- Product links của inventory/stock widget kiểm tra cả read scope trước khi tạo link.
- Confirm/cancel kiểm tra graph order/customer/warehouse và toàn bộ products của order, gồm item bị ẩn bởi read scope.
- Sửa quantity cần orders:update; modal sửa status cần thêm products:update trên product tương ứng.
- Adjust Stock có tập lựa chọn theo adjust scope khi khác read scope của bộ lọc.
- Login đi qua `/access`, chọn trang có quyền đọc đầu tiên. Account chưa có quyền trang nào nhận thông báo liên hệ admin
  và nút logout.
- Role editor hiển thị effective actions, nguồn permission binding/direct/wildcard/legacy trong compatibility và scope.
  Projection tính phía server khi render; checkbox thay đổi cần submit để tính lại. Bỏ grant exact không phủ định
  wildcard hoặc role khác.
- Add product trong order chỉ liệt kê product active; nhãn option bỏ suffix status, giữ thông tin status phục vụ logic
  khác.

### Luồng code

1. Middleware identity tải snapshot actor/bindings/grants hiện hành.
2. Controller/repository tải page data theo read/action scope.
3. `Base.Render` → `preparePageData` → `prepareAuthorization` tạo các record decisions.
4. `repository.RecordDecisions` dùng cùng scope predicate của backend, gom vào tối đa một SQL batch. Order-item
   collection được kiểm tra đầy đủ trong SQL.
5. Template dùng `Page.Can`, `RecordCan`, `OrderCan`, `LineCan`, `AdminCan` để render action/link.
6. Mutation request vẫn qua middleware và transaction authorization recheck; UI snapshot không thay thế backend
   enforcement.

Các file chính:

- [UI decisions](../../../internal/web/shared/authorization.go)
- [Batch record decisions](../../../internal/web/shared/authorization.go)
- [Scope predicates](../../../internal/repository/permission_query.go)
- [Order option labels](../../../internal/web/shared/business_fields.go)

### Validation

`make check build` thành công: TypeScript typecheck, 9 frontend tests, Go vet, `go test -race ./...`, assets và Go
binary build.
Tests dùng PostgreSQL test với schema cô lập; không đổi grants/owners của dữ liệu ứng dụng để triển khai 06E.

- [Effective UI tests](../../../test/web/effective_ui_test.go): read-all/update-own, foreign edit bị backend từ chối,
  hidden order item ngăn Confirm, confirm-only tách Cancel/quantity, account thiếu dashboard/profile/no grants, wildcard
  projection.
- [Order tests](../../../test/web/app_test.go): inactive không xuất hiện; active được chọn lại; nhãn option không nối
  status.
- [Query budgets](../../../test/web/query_budget_test.go): products read-all/update-own = **7 queries** cho page size
  **10** và **100**; all-scope baseline = **6 queries**. Đây là số query, chưa phải benchmark latency.

### Việc còn lại

- Browser desktop/mobile, SPA navigation và form 422 rehearsal với account quyền hẹp.
- Mapping owner thật cho dữ liệu cũ và staging/production cutover rehearsal
  theo [06D](#06d).
- Redis permission snapshot cache/version/invalidation
  theo [06F roadmap](plan-06-dynamic-rbac.md).

Không có migration mới cho phase UI này. Giữ nguyên migration 0005 đã áp dụng.



</details>

<details>
<summary>06F — Redis authorization cache</summary>

## 06F — Redis authorization cache

> Báo cáo lịch sử: Data access/row scopes đã bỏ trong migration 0007. Hành vi hiện tại
> theo [RBAC design](../../rbac/design.md); kết quả local giữ theo ngày, không phải evidence staging/production.

<a id="06f"></a>

## Plan 06F — Redis authorization snapshot cache

Ngày cập nhật: 2026-10-29. Triển khai với database/sql + net/http + go-redis; PostgreSQL và Redis chạy trên host.

### Read path và ranh giới revoke

1. `middleware.Identify` gọi resolver được inject từ composition root.
2. `SessionRepository.SessionState` xác minh cookie digest, expiry, session còn tồn tại, user active và versions bằng
   một query PostgreSQL nhỏ. Tên/email/locale/theme luôn lấy hiện hành từ DB.
3. Redis `GETRANGE` có giới hạn bytes lấy snapshot theo key:
   `prefix:06f-1:<schema_epoch>:user:<id>:<user_epoch>:uv:<user_version>:rv:<rbac_version>`.
4. Cache hit kiểm tra schema, identity, versions, checksum và shape/scopes. Resolver dựng effective permission union từ
   roles, giữ provenance từng role; không query grants/bindings.
5. Miss/corrupt/error dùng singleflight theo key và semaphore toàn process. Một SQL statement đọc snapshot + versions
   trong cùng MVCC snapshot. Chỉ SET dưới versions đọc cùng dữ liệu; không dùng version cũ của bước 2 để đặt tên key.
   Identity/schema epoch đổi giữa hai bước thì từ chối session này.
6. TTL mặc định 10 phút + jitter tối đa 10%. TTL dọn key cũ; revoke dựa vào DB version. Waiter có thể hủy mà không hủy
   fill của các request khác. Fill có deadline riêng và bị hủy khi resolver đóng.

Warm authorization = **1 query nhỏ**; cold/fallback = **1 query nhỏ + 1 query snapshot** cho mỗi fill. DB-only trước đây
dùng **1 query nặng**; phase này tránh lặp JOIN/JSON aggregates, không tuyên bố giảm tổng số query hoặc latency trước
khi benchmark 06G.

Snapshot chỉ chứa roles/grants/scopes/bindings/mode và envelope identity/version. Không chứa password hash, token
session, email hoặc danh sách business rows. Checksum phát hiện hỏng dữ liệu, không thay thế Redis ACL/trust boundary.

### Migration và mọi write path

[0006_authorization_cache_versions.sql](../../../migrations/0006_authorization_cache_versions.sql) thêm:

- `users.authorization_version`, `users.authorization_epoch`.
- `authorization_policy.version`, `authorization_policy.cache_epoch`.
- Triggers invalidation ở DB, cùng transaction của thay đổi; rollback không làm mất key hợp lệ.

| Thay đổi                                                                                 | Invalidation                                                     |
|------------------------------------------------------------------------------------------|------------------------------------------------------------------|
| User role chính, active, password                                                        | Bump user version khi giá trị đổi                                |
| user_roles insert/update/delete                                                          | Bump user version của user liên quan                             |
| user_roles truncate                                                                      | Bump mọi user version                                            |
| roles, role_permissions, permissions, resource_permissions insert/update/delete/truncate | Bump global RBAC version                                         |
| authorization_policy mode                                                                | Bump global version khi mode đổi                                 |
| Logout, revoke/expiry session                                                            | Session gate kiểm tra DB mỗi request                             |
| Profile name/locale/theme                                                                | Metadata đọc mới ở session gate                                  |
| record_access/record_assignments, chuyển owner                                           | Không nằm trong cache; repository vẫn đọc scope/record hiện hành |

Trigger bao phủ admin UI, seeder, backfill/job và SQL trực tiếp; không phụ thuộc controller gọi DEL hoặc Pub/Sub. Không
chạy Redis SET trước commit DB để cấp quyền mới. User/schema epochs ngăn tái sử dụng cache khi seed reset hoặc xóa/tạo
lại cùng ID. Seeder reset đã dọn các function mới trước khi apply lại migrations.

**Mutation vẫn authoritative:** repository/service tiếp tục shared advisory lock và tải authorization hiện hành trong
transaction. Snapshot cache cũ của request đã bắt đầu không cấp lại quyền sau revoke khi mutation thực thi.

### Cấu hình và vận hành

Xem [.env.example](../../../.env.example). Bật bằng `REDIS_URL=redis://127.0.0.1:6379/0` sau migration 0006; `rediss://`
dùng TLS. URL trống giữ DB-only resolver. Không log URL/password.

| Biến                     | Default            |
|--------------------------|--------------------|
| REDIS_KEY_PREFIX         | catalog-desk:authz |
| REDIS_TIMEOUT            | 100ms              |
| REDIS_POOL_SIZE          | 10                 |
| AUTHZ_LOAD_TIMEOUT       | 2s                 |
| AUTHZ_MAX_LOADS          | 4                  |
| AUTHZ_CACHE_TTL          | 10m                |
| AUTHZ_MAX_SNAPSHOT_BYTES | 1048576            |

Client/pool dùng chung process; không retry Redis tự động trong request. Startup PING có timeout; Redis unavailable
không chặn khởi động và dùng bounded fallback. Quá giới hạn snapshot loads trả 503. DB không xác minh được
session/authorization thì fail closed bằng lỗi server; không dùng stale allow. Cache entry quá lớn không được lưu lại.
Healthz phụ thuộc DB; Redis là optional dependency, không biến outage cache thành mất readiness khi fallback còn hoạt
động.

`GET /authorization/cache` yêu cầu `identity.rbac:manage`, trả JSON no-store với counters process-local:
Hits/Misses/Errors/Corrupt/Loads/Shared/Rejected/Bytes/Oversized/RedisNanos. Loads là số snapshot queries; Bytes là tổng
bytes SET thành công, không phải memory Redis hiện tại; RedisNanos là tổng thời gian thao tác, không phải p95. Theo dõi
Redis memory/evictions ở Redis monitoring; latency histogram, CPU/RSS và load benchmark thuộc 06G.

Redis cần private network/ACL cho prefix ứng dụng. Runtime dùng PING, GETRANGE, SET cùng AUTH/HELLO/SELECT nếu cấu hình
yêu cầu; không cần FLUSHDB/KEYS/PubSub. Giới hạn tổng memory/eviction policy do môi trường Redis quản lý, không tự đổi
cấu hình Redis dùng chung.

Khi DB restore/PITR hoặc clone giữ nguyên epoch sang môi trường dùng chung Redis: trước khi nhận traffic, đổi
`authorization_policy.cache_epoch=gen_random_uuid()` và tăng version trong DB, hoặc dùng namespace Redis riêng. Không
reset version về 1 trên DB đang chạy. Binary rollback về DB-only không cần rollback migration additive.

### Kiểm thử và giới hạn

[Test cache integration](../../../test/authorization/cache_test.go) dùng PostgreSQL schema cô lập và Redis subprocess
riêng (không FLUSH Redis host):

- Cold/warm/expired/miss, corrupt JSON/schema/identity/checksum/oversized cache.
- Hai instance chia sẻ Redis; grant revoke, role gán/gỡ, wildcard/custom binding và multi-role own provenance.
- Disable/logout/session expiry; tái tạo cùng numeric user ID không lấy quyền account cũ.
- DB rollback và stale-fill race không đầu độc key version mới.
- Concurrent misses singleflight, canceled waiter, bounded capacity và timeout.
- Redis timeout/outage fallback, DB outage fail closed.
- HTTP middleware dùng cache; request sau revoke trả 403; metrics endpoint được bảo vệ.
- Mutation từ snapshot đã cache vẫn bị DB recheck từ chối sau revoke.

[Migration tests](../../../test/migrations/migrations_test.go) kiểm tra write-path triggers/rollback và upgrade có dữ
liệu; seed-reset tests chạy lại toàn bộ schema mới.

Validation: `make check build` (TypeScript + frontend tests, vet, Go race/integration tests, assets và Go binary). Redis
integration tests skip khi máy không có redis-server; môi trường lượt này có Redis và đã chạy các test thực tế.

06G còn benchmark cold/miss/warm cùng workload, multi-process staging, browser/SPA và deployment/restore rehearsal.
Không coi 06F là hoàn tất toàn bộ Plan 06 hoặc production readiness.

### Xác nhận local — 2026-10-30

- `make check build` đã pass trên checkout hiện tại, gồm race/integration suite và Redis subprocess thực tế.
- Redis host `127.0.0.1:6379` trả PONG; `make migrate` đã áp dụng thành công schema hiện hành, gồm 0006.
- Đã bật `REDIS_URL` trong `.env` local; file này không được commit. Không chạy lại backfill/cutover hoặc reset dữ liệu.
- Bản build khởi động được với DB/Redis trên port kiểm tra 18086: `/healthz` và `/login` trả 200;
  guest vào `/authorization/cache` trả 303 về login. Server kiểm tra đã dừng bằng SIGTERM, log xác nhận shutdown.
- HTTP authenticated cache/revoke được kiểm tra bằng integration tests với schema cô lập; smoke local không đăng nhập
  bằng account thật. Server đang chạy trên port 8080 cần restart/reload để nạp `.env` mới.
- 06G còn benchmark và staging/restore rehearsal; chưa đánh dấu Plan 06 hoàn tất.

### File chính

- [Resolver/singleflight/metrics](../../../internal/authorization/resolver.go)
- [Redis adapter/pool](../../../internal/authorization/redis.go)
- [Session gate và snapshot MVCC](../../../internal/repository/session_version.go)
- [Redis config](../../../internal/config/redis.go)
- [Composition root](../../../cmd/web/run.go)

Tham khảo client: [Redis official Go connection guide](https://redis.io/docs/latest/develop/clients/go/connect/).



</details>
