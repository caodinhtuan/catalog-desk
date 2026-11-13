# Plan 11 — Invoice cho order: preview và in/lưu PDF

Ngày: 12/11/2026. Trạng thái: **Đã triển khai 11A–11C và kiểm tra tự động 11D; chờ xác nhận thủ công print dialog Chrome/Firefox**.

## 1. Mục tiêu và phạm vi

Từ danh sách hoặc chi tiết order, người dùng mở **View invoice / Preview invoice**, xem chứng từ khổ A4 rồi chọn **In /
Lưu PDF**. Bản đầu dùng hộp thoại in của trình duyệt: chọn máy in để in giấy,
hoặc chọn **Save as PDF** để lưu file. Đây là một thao tác có hộp thoại, chưa có nút
tải PDF trực tiếp từ server.

Trang order list được bổ sung style từng dòng theo trạng thái và action **View invoice**
cho đúng order, bên cạnh **View order** hiện có.

Invoice trong plan là bản trình bày đơn hàng nội bộ. Không tích hợp hóa đơn điện tử,
không thêm VAT, chiết khấu, phí vận chuyển, công nợ hoặc trạng thái thanh toán khi order
chưa có các dữ liệu này. Không gán nhãn “đã thanh toán” dựa vào trạng thái confirmed.

## 2. Hiện trạng đã đối chiếu source

| Thành phần                                        | Hiện trạng                                                                               | Hướng tận dụng                                                           |
|---------------------------------------------------|------------------------------------------------------------------------------------------|--------------------------------------------------------------------------|
| `internal/modules/orders/routes.go`               | Đã có chi tiết order; quyền `sales.orders:read`                                          | Thêm route invoice trong module orders                                   |
| `internal/model/order.go`                         | Order lưu snapshot người nhận, điện thoại, địa chỉ; trạng thái draft/confirmed/cancelled | Lấy địa chỉ từ order                                                     |
| `internal/model/order_item.go`                    | SKU, tên, đơn giá là snapshot; quantity thuộc order                                      | Không đọc lại giá/tên hiện tại của product                               |
| `internal/modules/orders/repository.go`           | `Get` và `Items`; customer/warehouse là tên hiện tại qua JOIN                            | Read projection riêng cho invoice, tránh tải options/form của trang edit |
| `internal/model/workspace_settings.go`            | Có tên workspace và contact email                                                        | Dùng làm thông tin bên bán tối thiểu                                     |
| `internal/web/view/templates/pages/order.gohtml`  | Chi tiết order chưa có invoice                                                           | Thêm entry point preview                                                 |
| `internal/web/view/templates/pages/orders.gohtml` | Đã có badge trạng thái; các dòng cùng style hover, Action chỉ có View order              | Style dòng theo status và thêm View invoice                              |
| `docs/frontend/README.md`                         | Go templates + TypeScript + Tailwind; navigation SPA                                     | Invoice có document riêng, mở bằng full navigation                       |

Tên khách hàng, tên workspace và email hiện chưa được đóng băng theo order. Vì vậy bản
in lại có thể thay đổi sau khi sửa thông tin này. Bản đầu là bản xem/in dữ liệu order
tại thời điểm mở preview, chưa phải chứng từ phát hành bất biến.

## 3. Luồng sử dụng và quy tắc trạng thái

1. Tại `/orders`, chọn **View invoice** ở cột Action của một dòng; hoặc mở
   `/orders/{id}` → chọn **Preview invoice**.
2. Trong admin, chọn action sẽ tải invoice và mở modal trên trang hiện tại; đóng modal giữ nguyên
   filters, sort, page và page size. Mở trực tiếp `/orders/{id}/invoice` vẫn hiển thị document độc lập.
3. Xem bản A4 trong modal với **Đóng bản xem trước** và **In / Lưu PDF**.
4. Bấm in → hộp thoại trình duyệt; chọn A4 và máy in hoặc Save as PDF.
5. Đóng modal hoặc hộp thoại in không thay đổi trạng thái hay dữ liệu order.

| Order       | Preview / in                       | Nhãn trên chứng từ                                     |
|-------------|------------------------------------|--------------------------------------------------------|
| `draft`     | Cho phép, kể cả order chưa có item | `DRAFT / BẢN NHÁP`, nhắc số liệu còn có thể thay đổi   |
| `confirmed` | Cho phép                           | `INVOICE`, hiển thị trạng thái đã xác nhận             |
| `cancelled` | Cho phép tra cứu/in lại            | `CANCELLED / ĐÃ HỦY` nổi bật, xuất hiện cả trên bản in |

Các nhãn trạng thái là nội dung văn bản, không chỉ là màu hoặc background watermark.
Không tự chuyển draft sang confirmed khi preview hoặc in. Không lấy sự kiện đóng hộp thoại
in làm bằng chứng đã in thành công.

### Order list: style theo status và cột Action

| Trạng thái  | Style dòng đề xuất                                |
|-------------|---------------------------------------------------|
| `draft`     | Nền amber nhẹ, điểm nhấn amber ở mép đầu dòng     |
| `confirmed` | Nền emerald nhẹ, điểm nhấn emerald ở mép đầu dòng |
| `cancelled` | Nền red nhẹ, điểm nhấn red ở mép đầu dòng         |

- Áp dụng cho toàn dòng bằng trạng thái server trả về, không chỉ đổi badge. Giữ badge
  và tên trạng thái để không phụ thuộc màu; không giảm opacity toàn dòng hoặc gạch ngang
  dữ liệu đơn đã hủy vì vẫn cần đọc và xem invoice.
- Có biến thể light/dark, hover theo màu trạng thái và focus link rõ; không để hover
  mặc định che mất màu trạng thái. Trạng thái không nhận diện dùng style trung tính.
- Cột Action có **View order** và **View invoice**, liên kết đến đúng ID của dòng.
  Giữ bố cục gọn, cho phép xếp hai link theo chiều dọc trên màn hình hẹp; không ẩn action.
- View invoice dùng cùng quyền `sales.orders:read`, có cho cả ba trạng thái theo bảng trên.
  Link chỉ được đưa vào giao diện khi endpoint preview đã hoạt động, tránh liên kết lỗi.
- Giữ nguyên chức năng filter, sort, pagination, empty state và khả năng cuộn bảng trên mobile.

Khi người dùng yêu cầu thêm icon cho toàn bộ button, tất cả nút action và nút dạng button
đang render (kể cả controls tạo bởi JS) dùng icon tương ứng và vẫn giữ nhãn chữ. Trạng thái
đang gửi form chỉ thay nhãn, giữ icon; khôi phục nhãn sau khi request lỗi hoặc điều hướng lại.

## 4. Nội dung và giao diện invoice

- Header: tên workspace, contact email nếu có; tiêu đề và trạng thái chứng từ.
- Mã tham chiếu `ORD-{order_id}` dùng ổn định cho order; chưa cấp số hóa đơn độc lập.
- Ngày tạo order, thời điểm lấy dữ liệu preview; không gọi ngày tạo order là ngày phát hành.
- Bên nhận: tên khách hàng hiện tại, người nhận/điện thoại/địa chỉ snapshot của order.
- Bảng: STT, SKU, tên sản phẩm, số lượng, đơn giá, thành tiền.
- Tổng cộng theo VND; định dạng số/ngày theo helper và locale sẵn có của ứng dụng.
- Order rỗng có thông báo rõ, tổng 0; không dựng dòng hàng giả.
- Không đưa nút edit, tồn kho, product status hoặc sidebar quản trị vào chứng từ.

Preview có trang giấy nền trắng, chữ tối kể cả khi ứng dụng đang dùng dark mode.
Desktop hiển thị gần khổ A4; mobile cho xem toàn bộ chứng từ với vùng cuộn khi cần,
toolbar vẫn thao tác được bằng cảm ứng và bàn phím. Bản in dùng A4 dọc, lề dự kiến 12–15 mm.

In nhiều trang phải có header bảng lặp lại, tên/địa chỉ dài xuống dòng, không cắt số tiền;
giữ một dòng hàng trên cùng trang khi vừa được và giữ khối tổng cộng liền nhau. Nội dung
dài hơn một trang vẫn được phép ngắt để không mất dữ liệu. Không cam kết preview màn hình
có phân trang giống tuyệt đối mọi trình duyệt.

## 5. Thiết kế kỹ thuật đề xuất

### Backend và dữ liệu

- Thêm `GET /orders/{id}/invoice`, bảo vệ bằng `sales.orders:read` như chi tiết order.
  Không thêm quyền invoice riêng ở bản đầu; quyền áp dụng toàn resource theo RBAC hiện tại.
- Handler/projection đặt trong `internal/modules/orders/`; DTO có tên rõ, không dùng
  map dữ liệu CRUD chung. Tái sử dụng logic tiền/ngày và cách xử lý lỗi hiện có.
- Đọc order và lines trong cùng một snapshot nhất quán, ví dụ read-only transaction
  ở isolation repeatable read. Không đọc header và lines bằng hai query độc lập có thể
  thấy hai phiên bản khác nhau khi draft đang được sửa hoặc order bị hủy.
- Dùng snapshot SKU/tên/giá từ `order_items`; không lọc bỏ dòng vì product đã inactive.
  Không cần JOIN trạng thái product cho invoice.
- Thành tiền = quantity × unit price bằng số nguyên VND; kiểm tra overflow. Tổng các dòng
  phải khớp `orders.total_vnd`; nếu lệch thì báo lỗi có thể hiểu được và ghi log, không in
  chứng từ sai hoặc tự sửa dữ liệu bằng GET.
- ID sai/không tồn tại, phiên hết hạn, thiếu quyền và lỗi DB xử lý theo chuẩn ứng dụng;
  lỗi DB không được render thành invoice rỗng. Direct URL cũng phải kiểm tra quyền.
- Response invoice dùng `Cache-Control: private, no-store`. Không thêm business cache
  cho invoice. Dữ liệu trên preview là dữ liệu tại lúc mở trang; reload để lấy thay đổi mới.
- Không cần migration hoặc bảng invoice ở phạm vi này; không ghi trạng thái “đã in”.

### Template và frontend

- Template document riêng dưới `internal/web/view/templates/`, render bằng đường đi
  phù hợp với renderer hiện tại để tránh sidebar, theme quản trị và SPA shell.
- Link preview dùng cơ chế bỏ qua SPA sẵn có hoặc bổ sung có giới hạn sau khi kiểm tra
  navigation source. Direct URL/full reload hoạt động độc lập.
- Template order list gắn class/data status từ từng row; CSS giới hạn trong bảng orders,
  không đổi màu bảng ở module khác. Dùng màu phù hợp badge hiện tại và theme của ứng dụng.
- CSS source dưới `frontend/styles/`: tách style preview và `@media print`; dùng `@page`
  cho A4/lề, bỏ toolbar và các giới hạn chiều cao/overflow khi in.
- Component TypeScript nhỏ cho nút `window.print()`, không inline event handler; tránh
  đăng ký listener lặp. Khi JS không chạy, document vẫn đọc được và in bằng menu trình duyệt.
- Dùng HTML escaping của Go templates, tài nguyên/font nội bộ có tiếng Việt; không nhận
  HTML tùy ý từ tên sản phẩm hoặc địa chỉ. Nhãn UI thêm vào locale theo convention hiện tại.
- Đặt document title gợi ý `invoice-ORD-{id}`; tên file cuối do trình duyệt/người dùng quyết định.
- Sửa source rồi build assets; restart Go vì templates/assets được embed.

Theo [MDN Printing](https://developer.mozilla.org/en-US/docs/Web/CSS/Guides/Media_queries/Printing),
print stylesheet và `@page` phục vụ bố cục in giấy/PDF. [
`window.print()`](https://developer.mozilla.org/en-US/docs/Web/API/Window/print)
mở hộp thoại in; ứng dụng không điều khiển đích lưu, đường dẫn file hoặc tùy chọn header/footer của trình duyệt.
Hướng dẫn người dùng tắt browser headers/footers nếu cần bản sạch.

## 6. Các phase triển khai sau khi duyệt

### 11A — Dữ liệu và endpoint

- [x] DTO/projection invoice, read snapshot nhất quán, kiểm tra tổng tiền.
- [x] Route/handler có authorization, error handling, no-store và không ghi dữ liệu.
- [x] Integration tests với PostgreSQL test cô lập: đúng order/lines/tổng, thiếu quyền,
  ID lỗi/không tồn tại, product inactive, dữ liệu tổng không khớp.

### 11B — Order list và preview

- [x] Style toàn dòng theo draft/confirmed/cancelled, gồm light/dark/hover/focus; sticky header đục, đứng trên dòng khi cuộn.
- [x] Cột Action của order list có View order và View invoice, button có icon đúng nghĩa, mở đúng ID và cùng quyền read.
- [x] Entry point ở order list/detail mở modal; direct invoice URL vẫn giữ document standalone làm fallback.
- [x] Header, người nhận, bảng hàng, tổng cộng, locale và ba trạng thái.
- [x] Desktop/mobile, bàn phím, dark mode, tên tiếng Việt/ký tự HTML đều hiển thị đúng.

### 11C — In và lưu PDF

- [x] Nút In / Lưu PDF trong modal và standalone document; stylesheet A4, chỉ in invoice, không in giao diện quản trị.
- [x] Kiểm tra PDF 1 trang và nhiều trang, bảng lặp header, tổng không bị cắt.
- [x] Kiểm tra bản in giữ nhãn draft/cancelled khi tắt background graphics.
- [x] Hướng dẫn về Save as PDF và browser headers/footers nằm trên preview và trong tài liệu frontend.

### 11D — Nghiệm thu

- [x] Chạy checks/build theo Makefile và test suite liên quan; ghi lệnh/kết quả thật.
- [x] Browser checks: entry point, direct URL, Back, reload, session hết hạn, quyền read-only.
- [x] List có đủ ba status: màu dòng/badge đúng, Action dùng được trên desktop/mobile và
  light/dark; mở invoice rồi Back giữ filters/sort/page/page size, empty state vẫn đúng 7 cột.
- [x] Fixture: order rỗng, 1 dòng, 60 dòng, tên hàng/địa chỉ dài, số tiền int64 lớn, tiếng Việt.
- [x] Chromium acceptance lưu PDF/screenshots/logs dưới `/tmp/catalog-invoice-browser-final/`;
  lệnh tái lập: `INVOICE_BROWSER=1 INVOICE_ARTIFACT_DIR=/tmp/catalog-invoice-browser go test ./test/web -run '^TestOrderInvoiceBrowser$' -count=1 -v`.
- [x] Kiểm tra PDF sinh từ print pipeline Chromium; mở file và đối chiếu nội dung, số trang,
  font, tổng tiền. Artifact thử nghiệm lưu `/tmp/`, không commit dữ liệu khách hàng.
- [ ] Thử hộp thoại In / Save as PDF trực tiếp trên Chrome và Firefox desktop; mobile kiểm
  tra preview, ghi rõ giới hạn in tùy thiết bị. Automation không chứng minh hộp thoại in OS hoạt động.
- [x] Cập nhật trạng thái plan/checklist sau khi chạy evidence cuối.

## 7. Tiêu chí hoàn thành và phần mở rộng

Hoàn thành khi order list có style theo trạng thái và đủ hai action; người có quyền đọc
order mở modal preview đúng đơn từ list hoặc detail (và direct URL fallback), in giấy hoặc lưu PDF
qua trình duyệt với đầy đủ dòng hàng/tổng tiền/nhãn trạng thái; không có thay đổi order,
không lộ chứng từ qua direct URL thiếu quyền và không lỗi bố cục ở các fixture trên.

Nếu cần **Download PDF một lần bấm**, mở phase riêng cho renderer phía server, timeout,
giới hạn concurrency, font và vận hành trên host. Nếu cần chứng từ bất biến/số hóa đơn
riêng, phải thiết kế bảng invoice + line snapshots + thời điểm phát hành và quy tắc hủy/thay thế.
Hai phần này chưa nằm trong phạm vi Plan 11.

[Danh sách plan](../README.md) · [Tài liệu tổng quan](../../README.md)
