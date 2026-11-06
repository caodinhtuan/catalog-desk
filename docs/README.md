# Catalog Desk documentation

Bắt đầu tại đây. Tài liệu hiện tại được gom theo chủ đề; lịch sử triển khai nằm trong `plans/`.

## Tổng quan project — 30/10/2026

**Catalog Desk** là web quản trị catalog, khách hàng, đơn hàng và tồn kho; có accounts/session, đăng ký, RBAC nhiều
role,
permission gates, dashboard/settings, locale và dark/light theme. Đây là modular monolith render HTML ở Go, có điều
hướng
SPA.

Stack: **Go 1.26.0 + net/http + html/template → database/sql/pgx → PostgreSQL host**;
frontend **TypeScript 7 + Tailwind 4 + esbuild**, build bằng **Node 24+**. Redis là authorization/business read cache tùy chọn,
PostgreSQL luôn là nguồn grants/session/business data.
Xem [stack và dependency versions](architecture/README.md#tech-stack).

| Phạm vi                                                                     | Trạng thái trong source                                            |
|-----------------------------------------------------------------------------|--------------------------------------------------------------------|
| Catalog/customer/warehouse CRUD, order và inventory transactions            | Đã triển khai; tests ở `test/`                                     |
| Multi-role, permission-code gates, action bindings/wildcard và UI decisions | Đã triển khai; không coi ẩn nút là backend enforcement             |
| Argon2id, cookie session, CSRF, persistent throttling                       | Đã triển khai; proxy/TLS và resource limits còn cần rollout review |
| Optional versioned Redis, mutation DB recheck                               | Đã triển khai; benchmark local có evidence theo phạm vi riêng      |
| CI/CD, staging/browser/load/restore sign-off                                | Chưa hoàn tất; tiến độ theo [Plan tracker](plans/README.md)        |

Validation overview: `make check build` pass (Go suite có cached results); không chạy lại browser/load/restore hoặc live
DB audit.

Snapshot đối chiếu từ source tại commit `cee36e3` cùng working tree ngày 30/10/2026; không xác nhận cấu hình hay dữ liệu
của server đang chạy. Các số đếm/mode trong báo cáo lịch sử không thay cho kiểm tra DB hiện tại.

## Cập nhật authorization

Theo yêu cầu Tuan, Data access đã bỏ; migration 0007 xóa owner/shared/assigned metadata, giữ business rows/grants/audit.
User có permission được thao tác trên toàn resource, không phân vùng theo người sở hữu.
Xem [Gate API](rbac/design.md#model).
Báo cáo 06C/06E và benchmark cũ là lịch sử; không còn gate mapping owner cho release mới.

## Lưu ý trước khi thay đổi

- Sửa TypeScript/CSS/templates tại source rồi `make build` và restart binary: assets/templates được embed.
- Migration/seed là lệnh riêng; không sửa migrations đã apply. `make seed-reset` xóa dữ liệu trong phạm vi reset ở DB
  được cấu hình.
- `.env` do Go load; process environment (kể cả giá trị rỗng) được ưu tiên. Không dùng shell `source .env` hoặc Make
  parse password.
- Mọi endpoint mới cần registered action/binding và scoped SQL; record/FK checks và transaction refresh phải cùng được
  áp dụng.
- Tests dùng `TEST_DATABASE_URL` riêng; kiểm tra skip trước khi coi tests pass là đủ coverage.

## Tra cứu theo chủ đề

| Tuan cần tìm                                                        | Tài liệu                                                           |
|---------------------------------------------------------------------|--------------------------------------------------------------------|
| Cấu trúc code, MVC, config, server và shutdown                      | [Architecture](architecture/README.md)                             |
| Một request qua middleware → controller → repository → render; SPA  | [Request lifecycle](architecture/request-lifecycle.md)             |
| Object theo table và cách Go chạy migration                         | [Database](architecture/database.md)                               |
| Components, forms, quantity, inventory filters, locale              | [Frontend](frontend/README.md)                                     |
| Role/permission, multi-role, scope, accounts/session và review RBAC | [RBAC](rbac/design.md)                                             |
| Permission syntax, labels, validation và audit                      | [Security policy](security/policy.md)                              |
| Password, HTTP/Redis benchmark và cách đọc số đo                    | [Performance](performance/overview.md)                             |
| Test strategy và lệnh kiểm tra                                      | [Testing](testing/strategy.md), [test commands](../test/README.md) |
| CI/CD, rollout, rollback, restore và staging gates                  | [Deployment](deployment/ci_cd.md)                                  |
| Plan nào xong, còn việc gì, làm tiếp bước nào                       | [Plan tracker](plans/README.md)                                    |

## Plans và evidence

- [01–05 — Lịch sử refactor](plans/server_infrastructure/completed-refactors.md).
- [06 — Dynamic RBAC roadmap và acceptance](plans/dynamic_rbac/plan-06-dynamic-rbac.md).
- [06A–06F — Chi tiết triển khai](plans/dynamic_rbac/implementation.md).
- [06G — Benchmark](performance/overview.md#authorization), [readiness gates](deployment/ci_cd.md#readiness), [raw JSON](performance/authorization-benchmark.json).
- [07 — CI → staging → production](plans/data_migration_cicd/plan-07-data-migration-cicd.md).
- [08 — Redis cache workspace/options và invalidation](plans/database_cache/plan-08-database-cache.md).
- [09 — Ưu tiên tối ưu cache tests, inventory, lookups, search, labels và outbox](plans/performance/plan-09-performance-optimization.md).

## Cách duy trì docs

Cập nhật tài liệu chủ đề đang có trước khi tạo file mới. Design mô tả hành vi hiện tại; plans ghi tiến độ/evidence theo
ngày.
Dùng heading và link tới section cho nội dung nhỏ. Đề xuất chưa triển khai phải ghi rõ trạng thái; số đo local không
thay cho staging/production evidence.
Các bản nháp trùng đã được hợp nhất; không tạo lại file alias hoặc các bản optimization song song.

Hợp nhất ngày 30/10/2026: **40 → 15 file Markdown trong `docs/`**. Giữ benchmark JSON riêng để máy đọc được.

[Project README](../README.md)
