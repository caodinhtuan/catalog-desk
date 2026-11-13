# Trạng thái các plan

Rà soát ngày 30/10/2026 từ plan, source và working tree hiện tại. Đây là audit tiến độ; không phải một lần chạy lại
tests, deploy hoặc kiểm tra database. Kết quả `make check build` và benchmark ngày 30/10 được ghi tại report 06G.

| Plan                                                                         | Trạng thái                                                                          | Phần còn lại                                                                                        |
|------------------------------------------------------------------------------|-------------------------------------------------------------------------------------|-----------------------------------------------------------------------------------------------------|
| [01 — Infrastructure](server_infrastructure/completed-refactors.md#plan-01)  | Bước 1–4 hoàn tất; Bước 5 Redis hoàn tất code/tests/local qua 06F/06G               | Không có refactor bắt buộc còn thiếu trong phạm vi 01; vận hành Redis theo gate 06G                 |
| [02 — Orders](server_infrastructure/completed-refactors.md#plan-02)          | Hoàn tất module refactor                                                            | Không có backlog bắt buộc ghi trong plan                                                            |
| [03 — Inventory](server_infrastructure/completed-refactors.md#plan-03)       | Hoàn tất module refactor                                                            | Không có backlog bắt buộc ghi trong plan                                                            |
| [04 — Catalog](server_infrastructure/completed-refactors.md#plan-04)         | Hoàn tất module refactor                                                            | Không có backlog bắt buộc ghi trong plan                                                            |
| [05 — Identity](server_infrastructure/completed-refactors.md#plan-05)        | Hoàn tất module refactor                                                            | Không có backlog bắt buộc ghi trong plan                                                            |
| [06A / 06B](dynamic_rbac/plan-06-dynamic-rbac.md)                            | Contract và multi-role runtime/tests đã có                                          | Mapping nghiệp vụ và rollout thực tế theo 06C/07                                                    |
| 06C — Record scopes                                                          | Đã loại bỏ theo yêu cầu Tuan, thay bằng permission-only/migration 0007              | Không còn backlog mapping owner/assigned                                                            |
| [06D — Granular cutover](dynamic_rbac/implementation.md#06d)                 | Code/tests và local cutover đã có                                                   | Rehearsal staging/rollback; không tự chạy lại cutover/backfill local                                |
| [06E — Effective UI](dynamic_rbac/implementation.md#06e)                     | Code và automated tests đã có                                                       | Browser desktop/mobile, SPA navigation, 422/forms và kiểm tra A/B thực tế                           |
| [06F — Redis cache](dynamic_rbac/implementation.md#06f)                      | Runtime/migration/tests và bật Redis local đã có                                    | Multi-process revoke, outage dưới tải, restore/epoch rotation trên staging                          |
| [06G — Benchmark/readiness](../performance/overview.md#authorization)        | Benchmark local 3 runs và runbook đã có                                             | Sustained/open-loop staging load, PostgreSQL CPU/I/O/plans, resource budgets và production sign-off |
| [07 — Migration / CI/CD](data_migration_cicd/plan-07-data-migration-cicd.md) | Phạm vi đã chốt: 07A CI → 07B staging → 07C production; implementation chưa bắt đầu | Bắt đầu 07A; legacy migration chỉ mở khi có dữ liệu cũ cần chuyển đổi                               |

## Plan mới — 05/11/2026

[08 — Database read cache](database_cache/plan-08-database-cache.md): đã thống nhất hướng giải pháp,
08A–08C đã triển khai; 08D local checks/benchmark pass, còn staging/production rollout. Phạm vi workspace
settings và catalog options; cache-aside, xóa sau commit, outbox retry. Evidence theo checklist trong plan.

## Plan mới — 06/11/2026

[09 — Performance optimization](performance/plan-09-performance-optimization.md): đã triển khai local **09A cache
lifecycle/tests → 09B inventory pagination → 09C bounded lookups → 09D empty-search queries
→ 09E labels theo trang → 09F observer/outbox**. Gates local đã đạt; giữ báo cáo tóm tắt và benchmark JSON trong repo,
log/EXPLAIN chi tiết đã dọn ngày 09/11/2026.
[Evidence và lệnh tái lập](../performance/plan-09/README.md). Không thay schema/index/pool;
staging/production deployment nằm ngoài scope. Gate cuối cập nhật trong checklist Plan 09.

## Plan mới — 10/11/2026

[10 — GitHub CodeQL](sonarqube/plan-10-sonarqube-follow-up.md): workflow thay SonarQube bằng CodeQL cho Go và
JavaScript/TypeScript đã được cấu hình. Còn pending chạy workflow trên GitHub và bật required check trong branch
protection.

## Plan mới — 12/11/2026

[11 — Order invoice](order_invoice/plan-11-order-invoice.md): đã triển khai preview A4, action View invoice,
style order list theo trạng thái và in/lưu PDF; automated checks/build/browser PDF đã pass.
Plan ghi rõ một bước nghiệm thu thủ công hộp thoại Chrome/Firefox còn chờ; tải PDF trực tiếp và chứng từ
phát hành bất biến nằm ngoài bản đầu.

## Plan đề xuất — 13/11/2026

[12 — Production business foundation](production_readiness/plan-12-production-business-foundation.md): đề xuất roadmap
để chốt business scope, architecture contracts, hoàn thiện CI/staging/operations gates hiện có, rồi mở rộng feature
theo vertical slice. **Chưa triển khai; chờ Tuan review scope, ưu tiên và các quyết định business.**

## Thứ tự tiếp tục

Plan **09A–09F** đã hoàn tất local; xem checklist/evidence để review và chuẩn bị release theo deployment gates.
Backlog CI/deployment bên dưới được giữ để tiếp tục sau đó; Plan 09 không thay thế production readiness.

1. **07A — CI và release artifact:** có thể chuẩn bị trong repo: checks với PostgreSQL/Redis cô lập, assets + Go build,
   checksum/manifest và upload artifact. Chưa tự bật deployment. Workflow chưa tồn tại trong `.github/workflows` tại lần
   rà soát này. Runtime/deploy tiếp tục dùng host services; không đổi project sang Docker.
2. **06E — Browser rehearsal:** dùng môi trường/test accounts cô lập; lưu evidence desktop/mobile/SPA và direct
   requests. Không dùng credentials thật trong automation fixtures.
3. **07B + gates 06G:** cần host/domain, CI provider/environment settings, deploy access, backup storage, release
   approvers và RPO/RTO. Sau đó mới deploy staging, đo tải, multi-process revoke, outage, rollback và restore rehearsal.
4. Promote production sau khi đủ [gate evidence](../deployment/ci_cd.md#readiness); chưa đóng toàn bộ Plan 06/07.

## Thiết kế và đề xuất đã hợp nhất

Các optimization drafts cũ đã được thay bằng [quyết định trong RBAC design](../rbac/design.md#decisions).
Core model/index đã triển khai; Prometheus/OpenAPI/demo/additional linter vẫn là ý tưởng tùy chọn, chưa phải gate của
06A–06F.

[Documentation navigation](../README.md)
