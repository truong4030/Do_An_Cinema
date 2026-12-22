# Giai đoạn 2 — Không gian thiết lập chi nhánh và Branch Scope

## Phạm vi
Tiếp nối migration và giao diện giai đoạn 1 (263396a). HQ001 vẫn là chi nhánh duy nhất mở bán. HQ002–HQ004 vẫn DRAFT; ràng buộc cinema_phase_one_gate và cinema_room_phase_one_gate không thay đổi. Chưa cho phép kích hoạt bán vé. Không thay đổi rooms, seats, showtimes, bookings, payments, voucher hoặc concession của HQ001. 

Cinema Service sở hữu 3 bảng chuẩn bị mới:
- cinema_setup_rooms: UUID thật, UNIQUE(branch_id,room_number); một phòng có số 1 ở mỗi rạp.
- cinema_setup_seats: UUID riêng, FK tổng hợp (branch_id,room_id), UNIQUE(room_id,row_number,seat_number); cấu hình từng ghế và trạng thái.
- cinema_setup_showtimes: UUID, FK tổng hợp đến phòng cùng rạp, phim từ danh mục chung, start/end/format/price.
Đây là cấu hình đã lưu, KHÔNG phải bảng bán vé. Sau khi tất cả service được phân vùng, materialize vào bảng nghiệp vụ bằng migration/transaction có kiểm tra. Không đổi ID cấu hình khi promotion nếu không xảy ra xung đột.

## Quyền
Cinema Service xác minh JWT HS256, user ACTIVE, role và role_permissions trực tiếp từ DB mỗi yêu cầu. Admin toàn hệ thống. Manager/ticket staff chỉ được mở workspace khi có seat_manage hoặc showtime_manage. Với rạp mới, staff cần staff_branch_assignments; gỡ phân công sẽ từ chối yêu cầu tiếp theo. Quyền tạo phòng/đổi trạng thái ghế cần seat_manage; tạo/xóa lịch nháp cần showtime_manage. Tất cả tài nguyên được lọc branch_id và room_id thực tế. Phân công mới chỉ có hiệu lực trong workspace. HQ001 tiếp tục chính sách RBAC legacy để không khóa nhân viên mới chưa backfill; workspace HQ001 chỉ đọc, các trang nghiệp vụ cũ vẫn chỉ phục vụ HQ001. Chưa có Branch Scope cho booking, payment, kho, voucher, ticket, analytics, chatbot.

## Nghiệp vụ
- Khởi tạo từ kế hoạch cũ hoặc nhập phòng trực tiếp; khóa row chi nhánh, tạo phòng và toàn bộ ghế trong transaction. Nếu kế hoạch trùng số nhưng khác cấu hình, từ chối. Nếu retry cùng loại và sức chứa, trả ID phòng cũ; cấu hình khác trả 409. Sau khi tạo thành công, xóa kế hoạch đã materialize. API kế hoạch cũ từ chối tạo lại kế hoạch cho phòng đã khởi tạo.
- Sức chứa 1–500, mẫu STANDARD 150, VIP 80, IMAX 200. Preview khớp backend; COUPLE vẫn tính một vị trí. Xem từng ghế và sửa AVAILABLE/MAINTENANCE/BLOCKED. Chưa hỗ trợ xóa hoặc thay đổi cấu trúc phòng đã khởi tạo; cần quy trình an toàn nếu bổ sung.
- Lịch nháp: chọn phòng đúng rạp, phim SHOWING/UPCOMING có thời lượng 1–600 phút; giờ bắt đầu tương lai, chuẩn phút; giờ kết thúc tính từ thời lượng, 15 phút chuyển suất; IMAX chỉ dùng phòng IMAX và phòng IMAX chỉ dùng format IMAX. Giá nguyên VND 1–10.000.000. Kiểm tra đủ số ghế và ít nhất một ghế khả dụng. Khóa cùng branch row để chống tạo lịch đồng thời, so sánh khoảng thời gian gồm 15 phút đệm; xóa lịch nháp theo đúng branch. Không tự mở bán. Phải kiểm tra lại thời lượng, trạng thái phim/ghế trước promotion. FK phim hạn chế xóa phim đang có lịch nháp.
- Header Admin có bộ chọn mở workspace; không phải bộ lọc toàn hệ thống. Menu cũ phòng/ghế/lịch có nhãn HQ001 để tránh nhầm. Admin vào Quản lý chi nhánh → Mở không gian chi nhánh, hoặc menu Không gian chi nhánh. Nhân viên có quyền vào workspace được phân công, không truy cập trang quản lý danh mục chi nhánh dành riêng Admin.

## API
GET /api/v1/admin/cinemas/workspaces
GET /api/v1/admin/cinemas/workspaces/{branch}
POST /api/v1/admin/cinemas/workspaces/{branch}/rooms
GET /api/v1/admin/cinemas/workspaces/{branch}/rooms/{room}/seats
PATCH /api/v1/admin/cinemas/workspaces/{branch}/rooms/{room}/seats/{seat}
POST /api/v1/admin/cinemas/workspaces/{branch}/showtimes
DELETE /api/v1/admin/cinemas/workspaces/{branch}/showtimes/{showtime}

API Gateway giữ prefix cũ, không cần rebuild. Trả 401 thiếu/invalid token, 403 thiếu quyền/phạm vi, 404 tài nguyên ngoài phòng/rạp, 409 xung đột hoặc không cho thiết lập HQ001. 

## Triển khai trên môi trường phát triển
Sao lưu DB trước migration. Không reset, không down -v, không chạy migrate down. Nếu build không thành công, chưa migrate/recreate. 
```powershell
git status
git pull --ff-only origin feature/multi-branch-cinema
docker compose --parallel 1 --progress plain build cinema-service migrate frontend
docker compose exec -T postgres pg_dump -U postgres -d cinema_app -Fc -f /tmp/hq_before_workspace.dump
docker compose cp postgres:/tmp/hq_before_workspace.dump ./hq_before_workspace.dump
docker compose up --no-deps --no-build --force-recreate --exit-code-from migrate migrate
docker compose exec postgres psql -U postgres -d cinema_app -c "SELECT table_name FROM information_schema.tables WHERE table_schema='public' AND table_name LIKE 'cinema_setup_%' ORDER BY table_name;"
docker compose up -d --no-deps --no-build --force-recreate cinema-service frontend
docker compose restart nginx
curl.exe -i http://localhost:8000/api/v1/admin/cinemas/workspaces
curl.exe -i http://localhost:8000/api/v1/cinemas
```
Kiểm tra 3 bảng mới, HTTP 401 khi không token, API public chỉ HQ001. Ctrl+F5, Admin mở HQ002, tạo phòng số 1 VIP 80, xem ghế, đổi trạng thái, tạo lịch nháp. Tạo phòng số 1 tại HQ003, không xung đột. Admin phân công manager chỉ HQ002 (không gán HQ003); dùng tài khoản manager thử đọc HQ003 qua URL phải 403, thử gỡ phân công HQ002 rồi refresh phải 403. Thử tạo lịch trùng, chọn ghế/phòng khác rạp qua API phải bị chặn. Không gửi token vào chat/log.

## Kiểm thử Go
Trong cinema-service: go test ./... (layout, validation, anonymous routes).
Có TestWorkspaceAPIWithDB opt-in: chỉ chạy với database test riêng đã migrate + seed role/permissions mặc định; cần CINEMA_TEST_DSN, KHÔNG dùng DB đang vận hành. Tạo fixture riêng và cleanup. Test kiểm tra customer 403, staff phạm vi A không đọc/ghi B, admin, phòng cùng số ở A/B, retry, ghế khác rạp 404, lịch xung đột, 15 phút buffer, xóa lịch đúng branch, revoke membership, không đưa phòng/lịch vào bảng mở bán. Ví dụ với PowerShell và Go đã cài: `$env:CINEMA_TEST_DSN='<DSN của database thử nghiệm>'`; trong cinema-service chạy `go test -v -run TestWorkspaceAPIWithDB`. Bỏ env sau khi chạy.
Đã chạy kiểm thử độc lập bộ sinh ghế Go (1500 cấu hình và số ghế mẫu). Chưa xác nhận full service build, frontend build hoặc integration test trên PostgreSQL từ ChatGPT.

## Điều kiện tiếp theo
Không bỏ gate hoặc đổi status ACTIVE bằng SQL. Phải chuyển schema phòng/người dùng, các service booking/worker/payment, kho, voucher, QR, report, chatbot sang branch-aware và test tất cả luồng giao dịch trước khi promote setup rooms, seats, showtimes. 
