# Catalog Desk — tài liệu tổng quan

Catalog Desk là ứng dụng quản trị catalog, khách hàng, đơn hàng và tồn kho.
Backend dùng Go + PostgreSQL trên host; frontend dùng Go HTML templates, TypeScript và Tailwind.
Redis là cache tùy chọn. Setup và lệnh chạy nằm trong [README của project](../README.md).

Tuấn chỉ cần chọn một trong 6 nhóm dưới đây:

| Nhóm                                            | Nội dung                                                                          |
|-------------------------------------------------|-----------------------------------------------------------------------------------|
| [1. Backend](architecture/README.md)            | Cấu trúc code, luồng request và transaction; [database](architecture/database.md) |
| [2. Frontend](frontend/README.md)               | Source, SPA, forms, locale và build                                               |
| [3. Phân quyền](rbac/design.md)                 | Roles, permissions, sessions; [security policy](security/policy.md)               |
| [4. Vận hành](operations/README.md)             | Config, Prometheus, Redis; [deployment](deployment/ci_cd.md)                      |
| [5. Kiểm thử và hiệu năng](testing/strategy.md) | Lệnh kiểm tra; [benchmark và kết quả](performance/overview.md)                    |
| [6. Tiến độ](plans/README.md)                   | Các plan, việc đã làm và phần còn lại                                             |

## Quy tắc chung

- Mỗi nhóm giữ một tài liệu chính; ưu tiên thêm section, hạn chế tạo file con.
- Hướng dẫn hiện tại ở các nhóm trên; báo cáo lịch sử nằm trong plans/evidence và giữ ngày ghi nhận.
- Sửa TypeScript/CSS/templates tại source, build và restart Go để nhận assets được embed.
- Migration/seed chạy riêng. Không sửa migration đã apply; test dùng `TEST_DATABASE_URL` riêng.
- Quyền áp dụng cho toàn resource/action; Data access và owner/shared/assigned đã bỏ từ migration 0007.

Log chạy thử, luồng test JSONL và EXPLAIN JSON chi tiết đã dọn ngày 09/11/2026.
Giữ báo cáo tóm tắt, benchmark JSON và lệnh tái lập trong [evidence Plan 09](performance/plan-09/README.md).
Artifact chạy thử mới ghi vào `/tmp/`.
