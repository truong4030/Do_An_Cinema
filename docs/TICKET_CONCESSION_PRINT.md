# Xuất vé và phiếu nhận bỏng nước

## Quy tắc nghiệp vụ
- Trang /admin/ticket-search nhóm theo Booking ID. Mỗi ghế có một Ticket ID; một booking có tối đa một phiếu nhận bỏng nước. Tra cứu bằng Booking ID, Ticket ID, suất chiếu hoặc Pickup Code. Tìm theo Ticket ID trả về các vé cùng đơn.
- In toàn bộ: N vé + đúng một phiếu bỏng nước nếu đã thanh toán, chưa giao. Đơn không có đồ ăn chỉ in vé phim. Đơn đã giao hoặc hủy phiếu không thể in lại phiếu nhận hàng; vẫn có thể in vé phim của đơn xác nhận. Hai loại QR chứa UUID độc lập, tạo cục bộ, không gửi mã cho dịch vụ bên thứ ba.
- Chọn giấy nhiệt 80 mm (giấy liên tiếp, đường cắt) hoặc A4 (mỗi phiếu một trang). Cấu hình khổ giấy trên driver/máy in và tắt header/footer mặc định của trình duyệt. CSS không điều khiển dao cắt vật lý.
- Giờ chiếu đọc từ showtimes.start_time và hiển thị Asia/Ho_Chi_Minh; không cộng 7 giờ vào chuỗi giờ cũ. Giá ghế lấy từ booking_seats nếu có; với vé cũ thiếu snapshot không hiển thị giá ghế suy đoán. Tổng tiền luôn theo booking.
- Giao bỏng nước: tra cứu mã bằng máy quét kiểu bàn phím, nhập tay hoặc camera nếu trình duyệt hỗ trợ BarcodeDetector và quyền camera. Đối chiếu sản phẩm rồi PAID → PREPARING → READY → COLLECTED. Chỉ nhân viên có concession_fulfill hoặc admin được thay đổi trạng thái. API khóa booking và cập nhật có điều kiện; mã đã giao không thể giao lại. Soát vé phim độc lập.
- Quyền ticket_view hoặc ticket_issue của ticket_staff/manager_staff (admin mặc định) cho phép tra cứu và in như luồng Xuất vé hiện tại. API khách hàng vẫn kiểm tra chủ sở hữu. Không cấp tự động quyền concession_fulfill cho Ticket Staff.
- Nhật ký concession_print_logs ghi từng yêu cầu in được chấp nhận (booking, các ticket ID, loại in, nhân viên, thời gian), không phải xác nhận giấy đã in. Không đổi tồn kho hay trạng thái nhận hàng khi in. Các đơn đã thanh toán nhưng bị hủy cần đối soát/hoàn tiền riêng; không tự động hoàn tồn kho khi có thanh toán hoàn tất.

## API mới
- GET /api/v1/admin/concessions/bookings/{id}
- POST /api/v1/admin/concessions/bookings/batch — booking_ids, tối đa 200, truy vấn hàng loạt
- POST /api/v1/admin/concessions/lookup — code
- POST /api/v1/admin/concessions/print-log — booking_id, ticket_ids, print_type (MOVIE, CONCESSION, ALL). Kiểm tra booking CONFIRMED, payment COMPLETED đủ số tiền và quan hệ ticket/booking trước khi ghi.
- GET /api/v1/tickets/search hỗ trợ ticket_id; giới hạn truy cập cho nhân viên có quyền.
- PATCH /api/v1/tickets/{id}/mark-used từ chối vé đã sử dụng bằng HTTP 409.

## Triển khai Docker
Sao lưu DB và kiểm tra git status trước khi pull. Tại thư mục chứa docker-compose.yml:
```powershell
git pull --ff-only origin feature/concession-service
docker compose --parallel 1 --progress plain build migrate booking-service concession-service frontend
docker compose up --no-deps --no-build --force-recreate --exit-code-from migrate migrate
docker compose exec postgres psql -U postgres -d cinema_app -c "SELECT to_regclass('public.concession_print_logs');"
docker compose up -d --no-deps --no-build --force-recreate booking-service concession-service frontend
docker compose restart nginx
docker compose ps -a
```
Không reset hoặc down -v. Migration bổ sung bảng/index idempotent; không thay đổi các dữ liệu đơn hàng hiện có. Sau đó Ctrl+F5, đăng nhập lại tài khoản nhân viên. Cấp quyền concession_fulfill nếu nhân viên cũng thực hiện giao hàng.

## Kiểm thử
- Go: chạy go test ./... trong concession-service và booking-service.
- Frontend: trong FE, npm ci rồi npm test -- --watchAll=false --runInBand; npm run build.
- Khách mua 2 ghế và 1 combo, thanh toán thử hợp lệ; dùng Ticket Staff tìm theo booking hoặc suất chiếu. Kiểm tra 2 vé, 1 đơn bỏng nước và tổng tiền đúng.
- In toàn bộ 80 mm: 3 phiếu, 2 đường cắt, 2 mã vé khác nhau + 1 mã nhận. In A4: 3 trang. In riêng phim hoặc bỏng nước: đúng loại; in lại trước khi giao giữ nguyên mã.
- Đơn không mua đồ: chỉ in phim. Đơn chưa thanh toán/hủy: chặn phát hành. Mã đã giao: tra cứu hiển thị đã giao; thử giao lại trả lỗi. Khách khác gọi API chủ sở hữu hoặc API nhân viên phải bị từ chối.
- Nhân viên chỉ có ticket_view/ticket_issue không gọi được fulfill; nhân viên có concession_fulfill có thể tra cứu và giao. Thử hai yêu cầu COLLECTED đồng thời: đúng một thành công. Vé USED từ chối soát lần hai.
- Kiểm tra SELECT booking_id,print_type,ticket_ids,actor_id,created_at FROM concession_print_logs ORDER BY id DESC LIMIT 10; không có stock log mới do in.
- Kiểm tra thời gian dropdown, danh sách, modal, giấy in khớp nhau (ví dụ 08:00 UTC = 15:00 Việt Nam). Kiểm tra camera, quét QR và máy in thật.

## Giới hạn
Chưa có tìm kiếm qua số điện thoại vì chưa xác minh mô hình dữ liệu/scope truy cập khách hàng. Camera phụ thuộc hỗ trợ BarcodeDetector; nhập tay và máy quét bàn phím là phương án mặc định. Chưa triển khai quy trình hoàn tiền hay lịch sử in thành công vật lý. Kiểm thử Docker/PostgreSQL thật, máy in, giao dịch thanh toán và phân quyền đầu-cuối phải thực hiện trong môi trường triển khai.
