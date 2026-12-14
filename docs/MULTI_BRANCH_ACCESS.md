# Phase 11 – Phân quyền và phân công chi nhánh

## Cập nhật từ Phase 10

Chạy trong PowerShell tại thư mục chứa `docker-compose.yml` khi PostgreSQL và Redis đang hoạt động. Chọn lúc quầy không có giao dịch đang xử lý. Tập lệnh build trước, tạm ngừng gateway trong lúc nâng cấp, sau đó khởi động lại các dịch vụ đã thay đổi và chạy kiểm thử trong giao dịch có `ROLLBACK`.

```powershell
git pull --ff-only origin feature/multi-branch-cinema
.\scripts\phase11.ps1
```

Nếu bước build lỗi, gateway cũ vẫn chạy. Nếu quá trình thay container gặp lỗi sau khi migration thành công, xử lý lỗi được báo rồi chạy lại cùng tập lệnh. Migration `branch-access` có thể chạy lại. Tập lệnh giữ nguyên volume, đơn hàng, vé và các tệp sao lưu. Sau khi hoàn tất, tải lại trang bằng Ctrl + F5.

Chạy riêng kiểm tra PostgreSQL và trạng thái dịch vụ sau khi nâng cấp bằng `.\scripts\phase11.ps1 -TestOnly`. Kết quả mong đợi có bốn dòng `PASS` và `ROLLBACK`. Cột `staff_conflicts` đếm tài khoản bán vé có nhiều phân công cũ.

## Cách phân công

| Vai trò | Phạm vi | Khi chưa có chi nhánh |
| --- | --- | --- |
| Quản trị viên | Toàn hệ thống, theo quyền được cấp | Không cần phân công |
| Quản lý rạp | Một hoặc nhiều rạp được chọn | Chưa được thao tác |
| Nhân viên bán vé | Một rạp tại một thời điểm | Chưa được thao tác |

Trong **Quản lý chi nhánh → Phân công và điều chuyển nhân viên**, tìm theo tên, email hoặc mã rạp. Quản lý dùng ô chọn nhiều rạp. Với nhân viên bán vé, chọn một rạp rồi kiểm tra nơi cũ và nơi mới trước khi lưu. Tài khoản mới chờ phân công. Rạp nháp có thể nhận nhân viên để chuẩn bị, chỉ rạp đang mở mới bán vé.

Nếu `staff_conflicts` lớn hơn 0, bật **Chỉ xem xung đột** và chọn **Giải quyết**. Hệ thống giữ các phân công cũ nhưng tạm dừng quyền thao tác của tài khoản đó. Sau khi xác nhận, hệ thống ghi nhận các mã rạp trước và sau vào lịch sử. Việc điều chuyển không thay đổi chi nhánh của giao dịch đã bán.

## Cách chỉnh quyền

Bảng **Phân quyền** có 35 quyền trong sáu nhóm. Mỗi thay đổi áp dụng cho tất cả người dùng cùng vai trò. Phân công cụ thể được quản lý riêng. Quyền khách hàng được giữ nguyên và không xuất hiện trong bảng.

- Bốn quyền cố định của Admin là quản lý phân quyền, quản lý chi nhánh, kích hoạt chi nhánh và phân công nhân viên. Các quyền nghiệp vụ có thể gỡ.
- **Đặt lại** hủy bản nháp. **Khôi phục mặc định** nạp bộ quyền đề xuất cho ba vai trò. Xem các mục thêm, gỡ và bấm **Xác nhận lưu** để áp dụng. Nếu người khác đã lưu trước, tải lại rồi kiểm tra lại thay đổi.
- Bán vé tại quầy cần tra cứu vé và xử lý thanh toán. Bán bỏng nước kèm vé cần bán tại quầy. In lần đầu, in lại và soát vé là các quyền riêng. Muốn chỉ tra cứu, bỏ cả ba quyền thao tác. Muốn ẩn mục tra cứu, bỏ quyền tra cứu và xem lại những quyền phụ thuộc.
- Lịch sử đặt vé cho phép tìm theo suất chiếu. Soát vé bằng QR và thủ công dùng cùng một quyền. Máy chủ phân biệt in lần đầu với in lại theo từng mã vé và phiếu nhận hàng. Một lần yêu cầu in thành công trên máy chủ vẫn được tính nếu người dùng hủy hộp thoại máy in.
- Phim, tin tức, tài liệu và danh mục Chatbot là nội dung dùng chung. Giao các quyền này cho quản lý sẽ cho phép sửa nội dung toàn hệ thống. Kho, phòng, ghế, lịch, voucher và báo cáo được kiểm tra theo chi nhánh. Danh mục sản phẩm chung do Admin quản lý. Kho từng rạp, gồm HQ001, chỉnh trong **Không gian chi nhánh**.
- Báo cáo cần quyền tổng quan. Nếu thiếu quyền so sánh, chọn từng rạp. Xuất Excel có quyền riêng, tôn trọng bộ lọc và cột được xem. Các bảng chi tiết xuất trang đang hiển thị. Chuỗi thời gian xuất tối đa 1.000 kỳ.
- **Lịch sử thay đổi** hiển thị tối đa 200 lần thay đổi quyền hoặc phân công gần nhất, người thực hiện và thời gian.

## Kiểm tra sau cập nhật

1. Đăng nhập Admin. Gỡ quyền in lần đầu, giữ tra cứu và lưu. Kiểm tra một vé chưa in. Nếu giữ quyền in lại, vé đã in vẫn có thể in lại. Khôi phục cấu hình ban đầu sau kiểm tra.
2. Trong cửa sổ khác, đăng nhập quản lý được giao HQ001 và HQ002. Kiểm tra danh sách rạp. Bỏ HQ001 rồi chuyển lại cửa sổ để xác nhận chỉ còn HQ002.
3. Thử chuyển nhân viên bán vé từ HQ001 sang HQ002. Kiểm tra quầy vé, tra cứu vé và giao bỏng nước đều hiển thị một rạp. Nếu xuất hiện xung đột, chọn một rạp để xử lý.
4. Gỡ quyền xuất Excel và xác nhận nút xuất biến mất. Kiểm tra khách hàng vẫn dùng được lịch sử vé cá nhân.

## Ghi chú tích hợp

`GET /api/v1/admin/cinemas/access/me` trả về quyền và rạp hiện hành. Giao diện cập nhật khi mở trang, khi quay lại tab, sau lưu và mỗi 15 giây. Máy chủ kiểm tra lại quyền trên yêu cầu mới. Các dịch vụ Node dùng địa chỉ nội bộ `http://cinema-service:8092` theo Compose, có thể đặt `CINEMA_SERVICE_URL` nếu chạy riêng.

Các đường dẫn dưới `/api/v1/admin/cinemas/access` gồm `GET/PUT /policy`, `GET /history`, `GET /assignments` và `PUT /assignments/{user}`. Lưu quyền phải gửi phiên bản hiện hành. Lưu phân công phải gửi tập chi nhánh trước đó. Nếu dữ liệu đã thay đổi, API trả 409. API thay đổi quyền từng ô và gán từng rạp cũ đã ngừng sử dụng.

Migration chỉ suy ra các quyền tách từ quyền cũ một lần. Quyền đã cấp trước khi cập nhật có thể khác cấu hình mặc định. Khi cài mới, dùng PostgreSQL có pgvector theo Docker Compose của dự án.
