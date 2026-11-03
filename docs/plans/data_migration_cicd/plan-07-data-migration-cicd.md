# Plan 07 — CI → staging → production

Cập nhật 30/10/2026. **Phạm vi đã được Tuan đồng ý điều chỉnh; implementation chưa bắt đầu.**
Repo có `make check build`, binary embed assets và CLI `web -migrate`; chưa có workflow CI/CD hoặc cấu hình deploy.
Chưa xác nhận có production đang chạy hay dữ liệu legacy cần chuyển đổi. Project khởi tạo mới không cần mặc định đi qua
quy trình chuyển đổi legacy A/B/C. PostgreSQL/Redis tiếp tục chạy trên host, không thêm Docker.

- [07A — CI và release artifact](#07a)
- [07B — Staging](#07b)
- [07C — Production](#07c)
- [Tùy chọn: nâng cấp dữ liệu cũ](#legacy)

Chi tiết vận hành nằm tại [Deployment runbook](../../deployment/ci_cd.md#operations).
Các gate RBAC còn mở theo [readiness matrix](../../deployment/ci_cd.md#readiness).

<a id="07a"></a>

## 07A — CI và release artifact

**Trạng thái: chưa triển khai; có thể thực hiện trước khi có staging.** GitHub Actions là phương án đề xuất;
chốt provider/repo settings trước khi kích hoạt workflow.

- [ ] CI pull request: setup Go theo go.mod, pin Node/toolchain, `npm ci` theo lockfile.
- [ ] PostgreSQL test riêng trên runner và Redis subprocess cô lập; thiếu dependency bắt buộc phải fail thay vì âm thầm
  skip.
- [ ] Chạy `make check`: frontend/typecheck, vet, Go race/integration và architecture checks; giữ query-budget gates.
- [ ] Test fresh migration, upgrade fixtures, idempotency và authorization invariants; không dùng DB nghiệp vụ trong CI.
- [ ] Build binary embed assets, smoke test; tạo artifact với SHA/checksum, migration versions và toolchain manifest.
- [ ] Lưu logs/test reports và artifact có retention; quyền workflow tối thiểu, không cấp production secrets cho PR.

Hoàn tất khi một CI run có thể kiểm tra/build và tải artifact xác định được nguồn commit. Benchmark trên shared runner
chỉ lưu evidence, chưa đặt hard gate latency khi chưa có baseline ổn định. CI không phụ thuộc toàn bộ Plan 06 đã
sign-off;
release production mới cần các gate liên quan đạt.

<a id="07b"></a>

## 07B — Staging

**Trạng thái: chưa triển khai; cần host/domain, deploy access và environment settings.**

- [ ] Chốt Linux host/architecture, reverse proxy/TLS, service runtime user, PostgreSQL/Redis namespace riêng và
  secrets.
- [ ] Chốt/test trusted proxy, Secure cookie và client IP throttle; source hiện chỉ dùng `r.TLS`/`RemoteAddr`.
- [ ] Deploy đúng artifact 07A; release directories, deployment lock, checksum verification, health check và rollback
  script.
- [ ] Migration chạy một lần bằng binary release với credential DDL riêng; lỗi thì dừng trước khi switch release.
- [ ] Fresh environment dùng dữ liệu test được chuẩn bị rõ ràng; môi trường có data quan trọng phải backup/restore trước
  upgrade.
- [ ] Kiểm tra desktop/mobile/SPA, A/B scopes, direct denied requests, grant/revoke, order/inventory writes và admin
  recovery.
- [ ] Đo tải đại diện, Redis outage/multi-process revoke; tập dượt binary rollback và restore/epoch rotation trên target
  cô lập.
- [ ] Lưu evidence theo readiness matrix; chốt latency/error/resource budgets từ baseline staging.

Hoàn tất khi staging deploy và recovery được tái lập với cùng artifact, đủ evidence cho các gate đã chọn.
Không còn gate ownership mapping: permission-only áp dụng toàn resource. Kiểm tra grants và migration 0007 compatibility
trước promote.

<a id="07c"></a>

## 07C — Production

**Trạng thái: chưa triển khai; phụ thuộc staging đạt và người duyệt release.**

- [ ] Chốt production topology, secrets/permissions, backup storage/retention, RPO/RTO và người vận hành.
- [ ] Promote cùng artifact/checksum đã pass staging, không build lại trên production.
- [ ] Có environment approval, deployment lock, preflight và backup có restore evidence khi đã có data cần giữ.
- [ ] Deploy/migrate/health/access smoke theo runbook; theo dõi lỗi, login, stock/order invariants, DB/Redis và
  resources.
- [ ] Chốt rollback target tương thích, rollback triggers, observation window và lưu release evidence.

Hoàn tất khi release được duyệt, rollout đạt gates và đường recovery đã được kiểm chứng.
Multi-instance, gần zero downtime và PITR là tùy chọn theo traffic/RPO/RTO, chưa là deliverables bắt buộc của giai đoạn
đầu.

<a id="legacy"></a>

## Tùy chọn: nâng cấp dữ liệu cũ

Chỉ mở scope này khi xác nhận môi trường đích có users/grants cũ cần bảo toàn hoặc chuyển đổi.
Schema/runtime multi-role, scoped SQL, granular bindings và cache versions đã có trong 06B–06F;
không tạo lại migrations hoặc chạy lại cutover chỉ để hoàn thành checklist.

Khi cần upgrade: inventory schema/binary/data → snapshot và mapping được duyệt → expand → backfill/verify → guarded
cutover
→ observation → contract riêng. Dừng nếu effective access thay đổi ngoài chủ đích; không gán toàn bộ owner về admin.
Job batch/checkpoint chỉ thêm khi khối lượng/lock time thực tế yêu cầu.
Xem [legacy upgrade runbook](../../deployment/ci_cd.md#legacy-upgrade)
và [implementation 06A–06F](../dynamic_rbac/implementation.md).

[Plan tracker](../README.md) · [Documentation home](../../README.md)
