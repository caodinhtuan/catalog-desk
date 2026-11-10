# Plan 10 — GitHub CodeQL thay SonarQube trong Actions

**Trạng thái:** Workflow CodeQL đã cấu hình; chờ chạy trên GitHub và bật required check
**Phạm vi:** thay workflow SonarQube bằng GitHub CodeQL; giữ SonarQube cho phân tích local tùy chọn.

## Mục tiêu

Chạy phân tích code Go và JavaScript/TypeScript trên GitHub Actions mà không cần kết nối tới SonarQube server.

## Hiện trạng đã xác nhận

- Scan gần nhất ngày 10/11/2026: Quality Gate `OK`, coverage tổng 88%, coverage code mới 87,7%, không có issue mở hoặc
  Security Hotspot.
- Compute Engine cảnh báo thiếu blame information ở 58 file.
- Repo có `make sonar-report`, `make sonar-scan`, cấu hình `sonar-project.properties` và hướng dẫn chạy local.
- Workflow `.github/workflows/codeql.yml` đã phân tích Go và JavaScript/TypeScript khi push/PR vào `main`, và hàng tuần.
- GitHub code scanning cần bật/được hỗ trợ trong repository; required check chưa được cấu hình.

## Việc 1 — CodeQL workflow

1. Workflow checkout full history, dùng CodeQL action v4 và matrix riêng cho Go với JavaScript/TypeScript.
2. Go build dùng autobuild; TypeScript/JavaScript dùng build mode none.
3. Kết quả CodeQL được upload trực tiếp vào GitHub code scanning; không yêu cầu SonarQube URL hay token.

**Hoàn tất khi:** cả hai ngôn ngữ có run thành công và findings hiển thị trong Security → Code scanning. **Pending:** workflow chưa chạy trên GitHub sau thay đổi.

## Việc 2 — Chặn merge

1. Chờ GitHub tạo CodeQL check sau lần workflow chạy thành công.
2. Bật required check cho CodeQL trong branch protection/ruleset.
3. SonarQube local, `make sonar` và cấu hình report vẫn giữ cho nhu cầu phân tích tại máy.
4. **Pending:** xác nhận repository có quyền dùng CodeQL code scanning, rồi bật check trong hosting settings.

## Thứ tự và điểm cần quyết định

CodeQL dùng GitHub-hosted runner và không cần SonarQube server. Cần quyền bật code scanning và branch protection trên GitHub để hoàn tất gate merge.

## Rủi ro và cách kiểm soát

- **Code scanning không khả dụng theo plan của repo:** GitHub có thể yêu cầu bật tính năng/plan phù hợp; khi đó workflow upload sẽ lỗi.
- **Required check bị kẹt vì tên job đổi:** xác nhận tên check sau lần chạy thực tế rồi mới bật branch protection.

## Bằng chứng cần lưu

- Run CodeQL thành công cho Go và JavaScript/TypeScript.
- Findings/code scanning alerts hiển thị trong Security tab.
- Tên check được yêu cầu trong branch protection.
- Cập nhật hướng dẫn hiện hành ở `docs/testing/strategy.md` và trạng thái tại `docs/plans/README.md` sau khi triển khai.
