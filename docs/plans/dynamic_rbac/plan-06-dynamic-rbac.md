# Plan 06 — Permission-code RBAC

Cập nhật theo quyết định Tuan ngày 30/10/2026: **bỏ Data access/record scopes**, giữ Gate-style permission checks như
Laravel.
Role chỉ nhóm quyền; user không cần role tên admin để có business permission. Direct-user grants chưa triển khai.

## Contract hiện tại

[RBAC design](../../rbac/design.md) mô tả `HasPermission`, registered actions/bindings/wildcard, multi-role và cache.
Migration 0007 loại owner/shared/assigned metadata và scope column; business rows, role assignments và audit được giữ.
Quyền read/update/delete áp dụng cho mọi bản ghi của resource; business state/FK/stock constraints vẫn riêng biệt.

## Tiến độ

| Phase                                       | Trạng thái                                                                 |
|---------------------------------------------|----------------------------------------------------------------------------|
| 06A/06B — multi-role và permission contract | Đã triển khai; phần record-scope contract cũ đã retired                    |
| 06C — owner/shared/assigned                 | Đã loại bỏ, không tiếp tục mapping/backfill owner                          |
| 06D — bindings/wildcard/granular cutover    | Giữ implementation; cutover so sánh action grants, không có scope conflict |
| 06E — UI gate                               | Menus/buttons dùng permission gate; không batch-query ACL theo row         |
| 06F — Redis                                 | Version/epoch/fallback/revoke giữ nguyên; schema 2/registry permission-2   |
| 06G — benchmark và readiness                | Baseline cũ là lịch sử; staging/browser/load/restore còn cần evidence      |

Chi tiết [implementation history](implementation.md); không tái triển khai 06C từ bản cũ.

## Acceptance

- [x] User → nhiều roles → permission union; không business role-name bypass.
- [x] Public `HasPermission(code)` và action binding/wildcard; unknown action/binding deny khi gọi action resolver.
- [x] Backend route/transaction authorization và UI dùng cùng gate; revoke không dựa TTL.
- [x] Bỏ Data access endpoints/menu/forms, scopes và per-row ownership/assignment writes/queries.
- [x] Migration 0007 giữ grants/users/business rows/audit, đổi cache version/epoch.
- [x] `make check build` pass; migration 0007 apply local thành công ngày 30/10/2026 lúc 13:17 (+07).
- [ ] Browser/mobile/SPA và staging load/outage/revoke/restore rehearsal theo deployment gates.
- [ ] CI/release/staging/production theo Plan 07.

Không tự cấp grants mới hoặc chạy lại granular cutover khi upgrade; trạng thái/grants hiện tại phải được giữ.
Không rollback binary cũ cần record tables/data_scope sau migration 0007.

[Tests](../../testing/strategy.md) · [Deployment gates](../../deployment/ci_cd.md#readiness) ·
[Plan tracker](../README.md)
