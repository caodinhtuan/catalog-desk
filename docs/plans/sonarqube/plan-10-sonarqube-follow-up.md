# Plan 10 — Hoàn thiện SonarQube

**Trạng thái:** Cấu hình repo đã triển khai; chờ secrets/server CI và branch protection  
**Phạm vi:** xử lý cảnh báo Git blame và tự động hóa SonarQube trong CI.

## Mục tiêu

Giữ Quality Gate hiện đang PASS, giúp phân tích có lịch sử Git đầy đủ, và để mỗi thay đổi được kiểm tra tự động trước
khi merge.

## Hiện trạng đã xác nhận

- Scan gần nhất ngày 10/11/2026: Quality Gate `OK`, coverage tổng 88%, coverage code mới 87,7%, không có issue mở hoặc
  Security Hotspot.
- Compute Engine cảnh báo thiếu blame information ở 58 file.
- Repo có `make sonar-report`, `make sonar-scan`, cấu hình `sonar-project.properties` và hướng dẫn chạy local.
- Chưa có workflow trong `.github/workflows`; required check vì vậy chưa được thiết lập.
- Report gần nhất có 319 test pass và 7 test opt-in bị skip (browser/benchmark).

## Việc 1 — Khôi phục Git blame cho phân tích

1. Workflow đã checkout full history (`fetch-depth: 0`); checkout hiện tại cũng không shallow.
2. Danh sách 58 file không có trong report-task; lần scan CI mới sẽ kiểm chứng cảnh báo blame đã hết.
3. Nếu cảnh báo còn, lấy scanner/Compute Engine logs để xác định file; không tạo commit giả chỉ để làm mất cảnh báo.

**Hoàn tất khi:** log Compute Engine không còn cảnh báo blame có thể xử lý và Quality Gate vẫn PASS. **Pending:** scan CI thực tế.

## Việc 2 — CI SonarQube và chặn merge

1. Workflow `.github/workflows/sonarqube.yml` đã thêm: full checkout, Go/Node, frontend tests, PostgreSQL/Redis services và `make sonar-report`.
2. Scan chỉ upload trên push hoặc PR từ repo gốc; pull request từ fork không nhận secrets.
3. Scanner chạy `make sonar-scan` và chờ Quality Gate. Thiếu secrets làm step thất bại để check không xanh giả.
4. **Pending:** secrets `SONAR_HOST_URL`, `SONAR_TOKEN` phải trỏ tới endpoint CI reachable; chạy workflow thực tế và bật required check `SonarQube Quality Gate` trong branch protection.

## Thứ tự và điểm cần quyết định

Thực hiện xử lý blame cùng lúc dựng workflow, vì full Git history là một phần của cấu hình CI. Trước khi bật required
check cần có URL SonarQube mà runner truy cập được và quyền cập nhật branch protection. Nếu chưa có runner/URL hoặc
quyền quản trị, có thể hoàn thành cấu hình workflow trong repo nhưng ghi các điều kiện vận hành là pending.

## Rủi ro và cách kiểm soát

- **CI không tới được server:** dùng runner trong mạng phù hợp hoặc endpoint nội bộ được cấp; không coi scan local là
  bằng chứng CI.
- **Test dùng nhầm database:** cung cấp database test riêng và disposable; không truyền URL DB nghiệp vụ.
- **Secret bị lộ qua fork/log:** không cấp secret cho untrusted fork job, không in environment hoặc command chứa token.
- **Required check bị kẹt vì tên job đổi:** chốt tên check sau lần chạy thử rồi mới bật branch protection.

## Bằng chứng cần lưu

- Scan mới: Quality Gate, coverage, issue/hotspot count và cảnh báo blame.
- Run CI thành công trên PR thử và một lần kiểm tra Quality Gate thất bại có kiểm soát (nếu có thể làm trên project thử
  nghiệm).
- Tên check được yêu cầu trong branch protection.
- Cập nhật hướng dẫn hiện hành ở `docs/testing/strategy.md` và trạng thái tại `docs/plans/README.md` sau khi triển khai.
