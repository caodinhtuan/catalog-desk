# Plan 12 — Nền tảng business production và mở rộng feature

**Trạng thái:** Đề xuất để Tuan review  
**Phạm vi:** Chuẩn hóa kiến trúc và năng lực vận hành Catalog Desk thành ứng dụng business production, tiếp tục dùng Go
modular monolith, PostgreSQL host và frontend hiện có.  
**Nguyên tắc:** Xác nhận giá trị nghiệp vụ và rủi ro trước khi refactor; mỗi phase có baseline, acceptance và evidence.
Không thay kiến trúc chỉ để chạy theo pattern.

## 1. Mục tiêu

- Thêm feature mà không làm rò SQL, quyền truy cập và quy tắc nghiệp vụ giữa các module.
- Bảo đảm dữ liệu order, giá, thanh toán và tồn kho có quy tắc nhất quán, audit được và có đường phục hồi.
- Build, kiểm tra và phát hành cùng một artifact qua staging rồi production.
- Đo được sức khỏe hệ thống, lỗi nghiệp vụ và tải; đặt ngưỡng theo yêu cầu kinh doanh thực tế.
- Giữ web hiện tại (Go templates + TypeScript/Tailwind + SPA navigation) đến khi có yêu cầu chứng minh cần đổi.

## 2. Baseline hiện tại

- Backend là modular monolith: `cmd/web` là composition root; `internal/server` ghép router/middleware;
  `internal/modules` chia catalog, orders, inventory, identity; repository quản lý SQL; shared web package phục vụ
  rendering/forms.
- Dùng `net/http`, `html/template`, `database/sql` + pgx, PostgreSQL; Redis tùy chọn. Chưa có lý do để chuyển sang
  microservices.
- Có architecture tests giới hạn SQL/HTTP/cross-module imports và test cho authorization, transaction, cache,
  migrations, web.
- Plan 06–11 đã có phần lớn runtime/refactor local; Plan 07 CI/CD và staging/production gates còn mở. Plan này điều phối
  phần còn thiếu, không làm lại phần đã có.
- Trusted proxy/TLS cookie và client-IP throttle đã được ghi nhận là deployment gate; phải xử lý trước public production
  sau TLS-terminating proxy.

## 3. Kiến trúc mục tiêu

Giữ **modular monolith theo capability nghiệp vụ**, không áp đặt MVC cổ điển hoặc microservices. Luồng mặc định:

```text
HTTP controller → use case/service → repository/transaction → PostgreSQL
                           ↓
                    business rules/events
```

- **Transport:** parse/validate HTTP, map request/response, gọi use case. Không chứa SQL hoặc luật nghiệp vụ lớn.
- **Application/use case:** điều phối một hành động nghiệp vụ, phân quyền tại thời điểm ghi, quản lý transaction và phối
  hợp collaborator qua contract nhỏ.
- **Domain/model:** kiểu dữ liệu và luật bất biến thuần Go; không phụ thuộc HTTP, driver SQL, Redis hay template.
- **Persistence:** repository sở hữu SQL, locking và mapping. Transaction thuộc về use case, chia sẻ rõ ràng qua
  adapter.
- **Presentation:** `internal/web/shared` giữ helper/view model/rendering chung; mapping riêng ở module. Không đưa
  business rules vào `shared.Page`.
- **Composition:** `cmd/web`/`internal/server` nối dependency; không có mutable global state hoặc DB pool trong module.
- **Integration:** gọi module đồng bộ trong process; dùng outbox/event khi cần side effect bền vững. Không thêm
  broker/service chỉ để dự phòng.

Khai báo interface ở nơi tiêu thụ khi nó giúp test hoặc cô lập adapter; không tạo interface cho mọi struct. Tổ chức
file/package theo độ phức tạp feature, không ép mọi module có cùng số lớp. Refactor chỉ khi có vấn đề ownership,
testability hoặc thay đổi feature cụ thể.

## 4. Lộ trình

| Phase                        | Ưu tiên              | Kết quả                                                                | Phụ thuộc                  |
|------------------------------|----------------------|------------------------------------------------------------------------|----------------------------|
| 12A — Business scope và SLO  | P0                   | Capability map, journey, invariants, rủi ro dữ liệu, mục tiêu vận hành | Business owner xác nhận    |
| 12B — Architecture contracts | P0                   | Module ownership, dependency, transaction/error/migration conventions  | 12A                        |
| 12C — CI và staging          | P0                   | Hoàn thành Plan 07A/07B, release và recovery rehearsal                 | 12A; host/CI/deploy access |
| 12D — Production operations  | P1                   | Monitoring, alert, runbook, backup/restore, incident practice          | 12C                        |
| 12E — Business capabilities  | P1, lặp theo feature | Feature end-to-end với migration, quyền, audit, UI và evidence         | 12A–12B; thứ tự được duyệt |
| 12F — Scale/performance      | P2                   | Capacity và topology dựa trên số đo production-like                    | 12D; traffic/SLO baseline  |

### 12A — Business scope và SLO (P0)

Lập capability map và ưu tiên 6–12 tháng. Với mỗi quy trình chốt actor, trạng thái, quyền, dữ liệu sở hữu, ngoại lệ và
source of truth. Đánh giá: catalog, customer/address, order lifecycle, inventory, pricing, fulfillment, payment/refund
nếu thuộc scope, reporting và user/access administration.

- [ ] Chỉ định business owner, release approver và nhóm vận hành.
- [ ] Chốt single-organization hay multi-tenant; không thêm tenant ID diện rộng trước quyết định này.
- [ ] Chốt currency/tax/invoice, timezone, numbering và retention theo thị trường.
- [ ] Chọn 3–5 journey trọng yếu và invariants: stock âm, rounding/tổng tiền, trạng thái order, idempotency cho thao tác
  retry.
- [ ] Đặt SLO availability/latency/error, RPO/RTO, rollback và recovery; nếu chưa có baseline, ghi cách đo thay vì tự
  cam kết số.
- [ ] Xếp feature theo business value, rủi ro và dependency; có owner/acceptance cho từng feature.

**Gate:** owner duyệt scope/invariants. Chưa chốt tax, payment hoặc tenancy thì không thiết kế schema phụ thuộc vào
chúng.

### 12B — Architecture contracts (P0)

- [ ] Lập ownership map đến module/table/route/permission/workflow. Module sở hữu luật ghi dữ liệu; module khác gọi
  application contract hoặc transaction adapter được duyệt.
- [ ] Ghi package dependency rules và enforce bằng architecture tests: domain không phụ thuộc transport/persistence;
  handler không gọi SQL; feature không import implementation nội bộ feature khác.
- [ ] Chuẩn hóa error taxonomy: validation, business conflict, not found, forbidden, retryable infrastructure; map nhất
  quán ra HTML/422/403/404/409/5xx, không lộ nội bộ.
- [ ] Chuẩn hóa write contract: authorize trong transaction, lock order xác định, idempotency khi có retry, audit
  actor/action/target, cache invalidation sau commit.
- [ ] Chuẩn hóa migration expand → backfill/verify → switch → contract; không sửa migration đã apply; test fresh DB và
  upgrade fixture có dữ liệu.
- [ ] Định nghĩa checklist feature: migration, model/use case, repository, permission registry, handler/view, locale,
  tests, metrics/logging và docs/runbook nếu cần.
- [ ] Review controller/service dài và `shared`; chỉ tách theo ownership/lý do test cụ thể, không đổi tên hàng loạt.

**Gate:** module map và decisions được duyệt; boundary checks bắt vi phạm; refactor thuần cấu trúc giữ nguyên behavior.

### 12C — CI và staging (P0)

Tiếp tục Plan 07, không nhân đôi checklist. Hoàn thiện CI và artifact xác định theo commit, sau đó deploy staging bằng
chính artifact đó.

- [ ] Hoàn thiện 07A: CI checks với PostgreSQL/Redis cô lập, assets/build, checksum, commit/migration
  manifest/toolchain.
- [ ] Hoàn thiện 07B: runtime user/secrets, TLS/proxy trust, Secure cookie, real-client-IP, deployment lock, migration
  credential riêng, health/rollback.
- [ ] Rehearse fresh install và upgrade trên staging snapshot phù hợp; xác minh migration failure, backup/restore,
  schema-compatible rollback.
- [ ] Browser-check desktop/mobile/SPA, direct permission checks, login/revoke, order/inventory invariants và journey đã
  chọn.
- [ ] Kiểm tra Redis outage/recovery, nhiều process và DB connection budget; ghi rõ degraded mode.
- [ ] Lưu evidence trong Plan 07 và cập nhật tracker; CI xanh không đồng nghĩa production-ready.

**Gate:** deploy/rollback/restore tái lập được; proxy security gate đóng; release approver ký readiness.

### 12D — Production operations (P1)

- [ ] Dashboard/alert theo tín hiệu hành động được: HTTP 5xx/latency, DB pool/wait/errors, auth failures, cache/outbox
  backlog, release/migration và business transaction failures.
- [ ] Correlate request ID với log; metric labels có giới hạn, không chứa user/order ID hoặc query; redact secret/PII.
- [ ] Runbook deploy, rollback, backup/restore, PostgreSQL/Redis outage, credential rotation, permission recovery và
  escalation.
- [ ] Backup retention/encryption/access và diễn tập restore định kỳ; đo RPO/RTO thực tế.
- [ ] Audit trail cho thao tác quản trị và nghiệp vụ cần truy vết; tách business audit khỏi log kỹ thuật.
- [ ] Chốt cadence cập nhật Go, Node/build chain, PostgreSQL và dependencies; bật code/dependency scanning gate sau khi
  xác minh workflow.

**Gate:** mỗi alert có owner/runbook; restore và rollback có evidence; request có thể truy vết mà không ghi dữ liệu nhạy
cảm.

### 12E — Business capability theo vertical slice (P1, lặp lại)

Mỗi feature đi xuyên schema → nghiệp vụ → UI → release, không refactor toàn repo trước rồi mới giao giá trị:

1. Brief: business problem, actor, flow, acceptance, quyền và dữ liệu.
2. Data/transaction design: table owner, state transition, constraints/locking, idempotency, audit, migration/rollback.
3. Use case/repository: luật ở application/domain; SQL dùng context và trả lỗi đầy đủ; mutation transactional.
4. Web UX: validation/empty/loading/error/permission states, navigation/filter, responsive và accessibility.
5. Verification: unit/service, PostgreSQL integration, negative authorization, migration upgrade, browser critical path;
   concurrency khi invariant cần.
6. Release: feature flag nếu cần, metrics/runbook/support notes, staging acceptance và evidence.

Feature candidates để business xếp hạng, chưa mặc định nằm trong scope: purchase/supplier, fulfillment/returns,
payment/refund, customer communications, reporting/export, warehouse transfer, audit/compliance. Không thiết kế trước
khi owner xác nhận flow và semantics.

### 12F — Scale/performance (P2)

- [ ] Thu workload profile và growth assumptions; tìm bottleneck bằng metrics/EXPLAIN trước khi đổi schema/cache.
- [ ] Đặt capacity budget cho PostgreSQL connections, Redis, memory, concurrent expensive work, request/body và job
  backlog.
- [ ] Quyết định pagination/search/index/background work từ dataset thật; đo query plan và p95/p99 journey.
- [ ] Chỉ xem multi-instance/job workers/partitioning/service extraction khi SLO hoặc ownership yêu cầu; tính failure
  mode và chi phí vận hành.

**Gate:** có baseline và before/after measurements; không hy sinh consistency/authorization để tối ưu.

## 5. Definition of done tổng thể

- Capability ưu tiên có owner, flow, acceptance và module/table/permission ownership rõ.
- Feature mới không đặt SQL vào handler hoặc import tùy tiện implementation module khác.
- Migration upgrade, rollback compatibility và restore được diễn tập trên staging.
- Artifact bất biến đi qua CI → staging → production; deploy/rollback có kiểm soát và người chịu trách nhiệm.
- Security, observability, backup, SLO và incident runbook có evidence.
- Không bỏ ngỏ deployment gate đã biết như trusted proxy/TLS/client IP; rủi ro còn lại có owner/thời hạn.
- Modular monolith vẫn là mặc định; quyết định scale chỉ sau khi có traffic/SLO evidence.

## 6. Chưa nằm trong scope nếu chưa có yêu cầu/evidence

- Microservices, Kubernetes, Docker hóa, event broker hoặc thay Go web stack.
- Multi-tenancy, accounting/tax, payment provider, communications provider hay compliance feature khi chưa có business
  requirements.
- Viết lại mọi module cho đồng nhất file; đổi schema/session/password design nếu không có finding cụ thể.
- Cam kết uptime/throughput/ngày production khi chưa có host, CI/deploy access, SLO, dữ liệu và người vận hành.

## 7. Các quyết định cần Tuan review

1. Business scope và 3 journey ưu tiên trong 6–12 tháng.
2. Single-organization hiện tại hay cần multi-tenant sớm.
3. Thị trường/currency/tax/invoice và audit/retention requirements.
4. Hosting/CI/team và người sở hữu staging/production operations.

Trong lúc chờ các quyết định, có thể tiếp tục việc độc lập như architecture contracts và CI 07A; không thiết kế
schema/feature phụ thuộc quyết định chưa chốt.

## Tài liệu liên quan

- [Backend architecture](../../architecture/README.md)
- [Production readiness/deployment gates](../data_migration_cicd/plan-07-data-migration-cicd.md)
- [RBAC design](../../rbac/design.md)
- [Security policy](../../security/policy.md)
- [Testing strategy](../../testing/strategy.md)
- [Plan tracker](../README.md)
