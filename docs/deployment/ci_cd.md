# Deployment — CI/CD và readiness gates

Hợp nhất ngày 30/10/2026. Mục lục dưới đây là các phần trong cùng tài liệu.

- [Rollout và recovery](#rollout)
- [Readiness và staging rehearsal](#readiness)
- [Runbook vận hành](#operations)
- [Tùy chọn nâng cấp dữ liệu cũ](#legacy-upgrade)

<a id="rollout"></a>

## CI/CD, migration và monitoring

Đây là trang điều hướng rollout; việc tổ chức docs không triển khai pipeline hoặc publish staging/production.
Plan 07 theo dõi tiến độ CI → staging → production; quy trình vận hành nằm trong tài liệu này.

- [Plan 07 — CI → staging → production](../plans/data_migration_cicd/plan-07-data-migration-cicd.md)
- [Migration runner và version history](../architecture/database.md#migrations)
- [Server config, logging, healthz và shutdown](../architecture/README.md#server)
- [Granular cutover 06D: local evidence và rollback boundary](../plans/dynamic_rbac/implementation.md#06d)
- [Test/build/benchmark strategy](../testing/strategy.md)

Kiểm tra build/tests trước release; apply expand migration trước cutover. Sau granular cutover, chỉ rollback về binary
hiểu permission-only schema + authorization mode/bindings; binary legacy có thể mở lại quyền đã thu hồi.
Mọi instance phải dùng resolver tương thích trước khi switch mode. Monitoring/backup/recovery và production rehearsal
cần evidence riêng theo Plan 07; local cutover không phải deployment evidence production.

[Documentation home](../README.md)

06F: apply migration 0006 trước khi bật REDIS_URL, Redis private/ACL theo namespace, kiểm tra protected cache counters.
CI cần redis-server trên host cho cache integration suite. Khi restore/clone DB phải rotate cache_epoch hoặc tách
namespace trước traffic; rollback binary có thể dùng DB-only. [Runbook](../plans/dynamic_rbac/implementation.md#06f).

06G đã có local benchmark và automated gate evidence; [staging rehearsal matrix](ci_cd.md#readiness)
liệt kê artifact/data mapping/backup/migrate/cache/revoke/outage/rollback/restore/approval. Chưa thực thi staging hoặc
production.

<a id="readiness"></a>

## Plan 06G — Gate evidence và staging rehearsal

Cập nhật: 2026-10-30. Local correctness/load evidence không thay cho staging approval.

### Findings P1/P2: local evidence

| Finding                                                             | Trạng thái local                                                                 | Evidence                                                                                                                                                                             |
|---------------------------------------------------------------------|----------------------------------------------------------------------------------|--------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| Resource action gates (không row isolation)                         | Đã bỏ row isolation có chủ đích; action gates vẫn enforce                        | [scope tests](../../test/web/permission_access_test.go), [graph/transaction tests](../../test/repository/permission_query_test.go)                                                   |
| P1: legacy fallback mở lại action bị revoke                         | Granular mode không fallback legacy                                              | [granular cutover/revoke tests](../../test/web/granular_rbac_test.go)                                                                                                                |
| P2: chỉ đọc users.role                                              | Multi-role union và permission provenance đã có                                  | [session/admin tests](../../test/service/multi_role_test.go), [role assignment tests](../../test/web/multi_role_test.go)                                                             |
| P2: UI/backend resolver khác nhau                                   | Automated tests đã có; browser/SPA rehearsal còn mở                              | [effective UI tests](../../test/web/effective_ui_test.go), [permission groups/422](../../test/web/roles_test.go), [SPA group cleanup](../../test/frontend/permission-groups.test.ts) |
| P2: Redis chỉ là thiết kế                                           | Runtime 06F đã có, timeout/fallback/invalidation/race tests pass                 | [cache integration](../../test/authorization/cache_test.go), [migration version triggers](../../test/migrations/migrations_test.go)                                                  |
| Last-admin / protected roles                                        | Concurrent primary/secondary admin tests đã có                                   | [account tests](../../test/service/account_test.go), [multi-role guards](../../test/service/multi_role_test.go), [role CRUD](../../test/web/roles_test.go)                           |
| Mutation từ request snapshot cũ                                     | Transaction reload/lock kiểm tra lại permission/binding                          | [scope/rebind recheck](../../test/repository/permission_query_test.go), [cached grant recheck](../../test/authorization/cache_test.go)                                               |
| Missing principal/resource/binding, inactive user, cache/DB failure | Covered ở permission predicates, HTTP và cache tests                             | [scope tests](../../test/repository/permission_query_test.go), [missing binding](../../test/web/granular_rbac_test.go), [cache failure](../../test/authorization/cache_test.go)      |
| Query tăng theo số row/button/role                                  | Budget tests pass; products scoped 10/100 rows vẫn constant                      | [query budgets](../../test/web/query_budget_test.go)                                                                                                                                 |
| Performance evidence                                                | 3 local runs, resolver + HTTP, cold/miss/warm, allocations/CPU/RSS/Redis metrics | [benchmark report](../performance/overview.md#authorization), [raw results](../performance/authorization-benchmark.json)                                                             |

`make check build` ngày 2026-10-30 pass (frontend, vet, Go race/integration và build). Benchmark chạy riêng không bật
race.
Chưa có ngoại lệ P1/P2 production được duyệt. Những gate còn mở bên dưới vẫn chặn production sign-off.

### Staging rehearsal

Thực hiện trên host/database/Redis namespace staging riêng, dataset ẩn danh có user/role/grants phù hợp.
Checkout hiện chưa có cấu hình staging để thực thi các bước này; bảng dưới là runbook, không phải deployment evidence.
Các release commands/approval/backup boundary
theo [Plan 07](../plans/data_migration_cicd/plan-07-data-migration-cicd.md).

| Bước                   | Thực hiện                                                                                                                             | Evidence phải lưu                                                                                        | Gate                    |
|------------------------|---------------------------------------------------------------------------------------------------------------------------------------|----------------------------------------------------------------------------------------------------------|-------------------------|
| 1. Release             | Build một artifact từ commit đã pass CI; xác minh checksum, toolchain và migrations manifest                                          | Commit/checksum/CI run; artifact hiện tại và rollback binary tương thích granular                        | Pending staging         |
| 2. Permission contract | Review user/role/effective actions và xác nhận resource-wide access                                                                   | Grant/access diff approval                                                                               | Pending staging         |
| 3. Backup              | Backup staging với retention và restore target cô lập; xác nhận recovery trước rollout                                                | Backup reference/checksum và kết quả restore validation                                                  | Pending staging         |
| 4. Expand/migrate      | Apply migrations bằng credential DDL; kiểm tra schema_migrations và versions/epochs                                                   | Migration log, counts trước/sau, role/grant/access diff                                                  | Pending staging         |
| 5. Cache rollout       | DB-only → Redis trên các process cùng release, không đổi grant/mode ngoài kế hoạch                                                    | Active config, namespace/ACL, warmup hit/miss và fallback metrics                                        | Pending staging         |
| 6. Authorization       | A/B, multi-role/wildcard/custom bindings; direct URL/POST; 422 form; thiếu dashboard/profile                                          | Automated results + desktop/mobile SPA screenshots/trace                                                 | Pending browser/staging |
| 7. Sustained load      | So cùng dataset/config trên DB-only/warm/miss và cold startup; traffic mix thực tế, open-loop và load tăng dần                        | p50/p95/p99/errors, throughput, app/PG/Redis CPU/RSS, GC, pool waits, query plans, Redis bytes/evictions | Pending staging         |
| 8. Revoke              | Revoke/assign role, grant, binding, disable/session revoke trong lúc nhiều process nhận traffic                                       | Request IDs + commit/request timestamps; không có new-request stale allow; mutation recheck vẫn deny     | Pending multi-process   |
| 9. Failure             | Redis timeout/disconnect/restart/corrupt/evict trong tải; DB authorization unavailable; saturation                                    | Fallback bounded, 503 khi hết capacity, DB failure không biến thành allow; không có retry storm          | Pending staging         |
| 10. Binary rollback    | Rollback về release vẫn hiểu granular/permission-only schema/versions; thử Redis-off khi cần                                          | Effective access diff trước/sau, health và admin guards                                                  | Pending staging         |
| 11. Restore            | Dừng nhận traffic, restore vào target cô lập, rotate cache_epoch (hoặc namespace mới), kiểm tra dữ liệu và quyền rồi mới nhận traffic | Restore log, epoch/namespace rotation, fresh cache + revoke tests; không dùng keys từ DB history cũ      | Pending staging         |
| 12. Promote            | Chốt SLO/error/resource budgets từ baseline staging; environment approval trước production                                            | Người duyệt, thời gian, evidence links, rollback trigger và release manifest                             | Pending approval        |

### Sign-off boundary

- Local benchmark đo HTTP loopback, chưa có reverse proxy/TLS/browser và traffic nghiệp vụ hỗn hợp.
- App CPU/RSS của test gồm harness/client; PostgreSQL CPU/I/O và lock contention chưa đo.
- Hai resolver objects test cache sharing không phải hai app processes trên hai hosts.
- p95 còn dao động, nhất là profile 1 role; không tự đặt ngưỡng production bằng số đo localhost.
- Không chạy cutover/backfill/restore trên DB ứng dụng trong phase benchmark này.
- Chỉ đánh dấu toàn bộ Plan 06 hoàn tất sau khi có evidence cho mọi gate staging còn mở hoặc ngoại lệ được duyệt.

<a id="operations"></a>

## Runbook vận hành dự kiến

Chưa có deploy scripts, host hoặc pipeline được cấu hình trong checkout. Các bước dưới là contract cần triển khai
và rehearsal; không phải lệnh deploy đã chạy. Dùng host PostgreSQL/Redis; chưa đưa Docker vào runtime hoặc CI proposal.

### Artifact, credential và khóa deploy

Build một binary embed assets từ CI; manifest lưu commit SHA, checksum, target architecture, toolchain và migration
versions.
Staging/production dùng cùng artifact. Giữ artifact/rollback binary và reports đủ retention; không build lại trên
production.
Tách migration credential DDL khỏi app credential; giữ secrets ngoài release/Git/artifact/logs. Runtime user không dùng
root.
CI không cấp production secrets cho PR; pin actions theo SHA, quyền tối thiểu và kiểm tra SSH host key.
Deployment lock bảo vệ toàn bộ switch/restart/rollback; DB advisory lock chỉ bảo vệ migrations, không thay deploy lock.

### Proxy, cookie và client IP: gate còn mở

Source hiện đặt cookie `Secure` theo `r.TLS` và lấy IP throttle từ `RemoteAddr`; chưa có trusted-proxy
middleware/config.
Với Nginx terminate TLS → HTTP upstream, phải thiết kế/test cách giữ Secure cookie và real client IP; không coi việc bật
HTTPS ở proxy là đủ. Không trust forwarded headers từ public client. Đây là gate cần xử lý ở 07B trước production,
chưa phải tính năng đã triển khai. Xem [security notes](../security/policy.md#authentication-và-deployment-notes).

### Deploy và verification

1. Xác nhận target environment/current release, manifest/checksum, disk/RAM/DB connections và rollback target tương
   thích.
2. Nếu có dữ liệu cần giữ, tạo backup đã được xác minh và có restore evidence trên target riêng; không seed/reset data
   thật.
3. Upload release vào directory theo SHA. Chạy `web -migrate` bằng chính binary mới và credential migration riêng.
   Migration lỗi thì dừng trước khi switch current; không tự tiếp tục deploy.
4. Switch release, restart/drain service; kiểm tra `/healthz` và HTTP qua proxy/TLS. systemd/Nginx là phương án đề xuất,
   chưa phải cấu hình hiện có. Một instance có thể gián đoạn ngắn khi restart; chỉ thêm hai instances nếu nhu cầu yêu
   cầu.
5. Smoke admin/narrow user, direct denied requests, permissions/SPA/session revoke, orders/inventory và protected cache
   counters.
   So data counts/FK/stock invariants theo release; lưu log/commit/checksum/evidence.
6. Theo dõi error rate, 403/5xx bất thường, login, CPU/RSS/GC, DB pool/locks và Redis fallback. Ngưỡng và thời gian
   observation
   phải chốt từ staging workload, không suy từ localhost benchmark.

Migrations hiện gộp pending files trong một transaction; không sửa file đã apply. CLI hiện dùng startup timeout;
job/migration dài cần timeout riêng theo rehearsal. Đo lock/statement duration trước khi chọn maintenance window.
Không đưa `CREATE INDEX CONCURRENTLY` vào transaction runner hiện tại; chỉ mở rộng runner khi thực tế cần.

### Migration 0007 compatibility

Bỏ record tables/data_scope là contract change theo yêu cầu sản phẩm. Dừng instances cũ trước apply/switch;
không rolling mixed binaries vì binary cũ query bảng/cột đã drop. Giữ backup nếu cần khôi phục metadata cũ;
app/grants/business rows không bị xóa. Rollback phải dùng binary tương thích hoặc restore đã duyệt, không chỉ switch
binary cũ.

### Rollback và recovery

| Tình huống                                  | Hành động                                                                                                            |
|---------------------------------------------|----------------------------------------------------------------------------------------------------------------------|
| Migration lỗi                               | Dừng deploy; kiểm tra transaction rollback/locks và giữ release tương thích đang phục vụ                             |
| Binary lỗi, schema additive còn tương thích | Rollback binary đã rehearsal, giữ schema; không tự chạy down migration                                               |
| Grants/bindings sai                         | Ổn định RBAC writes, chặn đường bị ảnh hưởng; apply bản sửa hoặc restore policy snapshot có verify trong transaction |
| Redis lỗi                                   | Bounded DB fallback hoặc Redis-off; giữ authorization và theo dõi DB capacity                                        |
| Mất/corrupt dữ liệu                         | Chọn forward fix hoặc restore/PITR theo RPO/RTO và approval; đối soát writes sau backup                              |

Rollback target phải hiểu multi-role/permission-only schema/granular mode/cache versioning đang dùng. Binary legacy
fallback có
thể
mở lại quyền đã revoke. Không chạy `-migrate` bằng binary cũ không biết các migration versions mới trong database.
Không restore toàn DB chỉ để xử lý lỗi UI hoặc policy: có thể mất orders/writes phát sinh sau backup.

Backup giữ ngoài DB host, có retention/access control/encryption/checksum. Với quy mô nhỏ có thể dùng pg_dump;
PITR/physical backup chọn khi RPO/RTO và dung lượng yêu cầu, chưa là deliverable bắt buộc giai đoạn đầu.
Restore thử vào target cô lập; kiểm tra schema/counts/FK/stock/access, rotate `authorization_policy.cache_epoch`
hoặc dùng Redis namespace mới trước khi nhận traffic. Không dùng lại keys từ DB history cũ.

<a id="legacy-upgrade"></a>

## Tùy chọn: nâng cấp dữ liệu cũ

Chỉ áp dụng sau khi inventory xác nhận schema/binary/grants/ownership legacy ở môi trường đích.
Fresh database chạy migration hiện có và tạo dữ liệu/ownership có chủ đích; không dựng thêm quy trình legacy chỉ để
deploy lần đầu.

1. Chụp policy/data snapshot, inventory custom permissions/roles và rollback compatibility; review mapping
   owner/shared/assigned.
   Không suy owner từ session/tên role hoặc gán toàn bộ về admin; unassigned cần policy quarantine/recovery đã duyệt.
2. Expand schema tương thích trước. Resolver/granular bindings/cache versions hiện có
   theo [06B–06F](../plans/dynamic_rbac/implementation.md);
   kiểm tra trạng thái đích, không tạo lại migrations hay tự chạy cutover lần nữa.
3. Backfill giữ custom codes và permission provenance, không tự cấp wildcard. Verify direct/effective access
   và
   users/orders/stock counts; dừng nếu diff ngoài chủ đích. Global → own là thay đổi quyền cần duyệt, không ép giữ
   global access.
4. Với ít data có thể dùng transaction ngắn; batch/checkpoint/resume/rate limit chỉ thêm khi đo thấy cần. Chốt freeze
   hoặc
   catch-up RBAC writes để snapshot không lệch trong lúc verify.
5. Guarded cutover phải recompute/diff dưới policy lock; mọi instances phải hiểu mode/bindings/versions trước khi
   switch.
   Rollback release chỉ hiểu `users.role` không an toàn khi đã mở multi-role; không giữ legacy fallback để cấp lại
   granular revoke.
6. Chỉ contract bỏ legacy columns/grants sau observation/compatibility review và approval riêng. Không xóa custom
   permission chưa biết.

Evidence bắt buộc: upgrade fixtures, Hai user khác role tên nhưng cùng permission, read-only/update/delete tách biệt,
wildcard qua role thứ hai, revoke
trên
session đang tồn tại, last-admin protection và rollback/restore rehearsal. Không sửa password hashes trong migration
RBAC.
