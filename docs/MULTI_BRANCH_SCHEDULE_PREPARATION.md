# Phase 6A — Chuẩn bị phòng chiếu, ghế, suất chiếu và bộ chọn rạp

## Phạm vi an toàn
HQ001 vẫn là rạp duy nhất ACTIVE. Không thay đổi room_number unique của bảng rooms, không ghi phòng/ghế/suất chiếu nháp vào các bảng live, không bỏ cinema_phase_one_gate hoặc cinema_room_phase_one_gate. Các service legacy còn đọc hoặc ghi bảng live chưa có bộ lọc chi nhánh toàn diện. Đưa dữ liệu rạp mới trực tiếp vào đó hiện có nguy cơ ảnh hưởng báo cáo, lịch chiếu, POS và tác vụ nền. Phase 6A chỉ chuyển cấu hình từ DRAFT sang trạng thái chuẩn bị đã xác nhận ở lớp dữ liệu riêng (không đổi cinema_branches.status).

## Mô hình
- cinema_branch_preparations: mỗi branch có tối đa một bản xác nhận, thời gian và actor ID. Admin xác nhận hoặc mở lại. ID và dữ liệu gốc vẫn ở cinema_setup_rooms/seats/showtimes; không tạo bản sao.
- cinema_branch_rooms/seats/showtimes: view thống nhất HQ001 LIVE và các rạp đã xác nhận PREPARED. Phòng PREPARED có status INACTIVE, suất chiếu có status PREPARED. Số phòng theo từng branch; khi chuyển vào bảng live cần đổi unique constraint và đồng thời sửa các service tiêu thụ. Không dùng PREPARED để bán vé.
- Trigger khóa chỉnh sửa cấu hình phòng, ghế, lịch, kế hoạch phòng sau khi xác nhận; mở lại bằng POST preparation/reopen (xóa bản xác nhận trong DB), không xóa cấu hình. API khóa cùng branch row trong transaction. Có thể tiếp tục cấu hình kho và phân công nhân viên.
- Readiness kiểm tra phòng/ghế, còn ghế AVAILABLE, số kế hoạch chưa khởi tạo, có lịch tương lai, thời lượng và trạng thái phim, định dạng IMAX, khoảng cách 15 phút, ID không xung đột bảng live. Phân công và sản phẩm có hàng là cảnh báo, không phải điều kiện bắt buộc để khóa cấu hình. Kiểm tra lại mỗi lần xem vì thời gian hoặc thông tin phim có thể thay đổi sau khi xác nhận. Đây không phải điều kiện đủ để kích hoạt mở bán.
- Admin được sửa phân công HQ001 thật sự (không còn giả định tất cả staff đều được phân công). API assignment của HQ001 dùng quyền admin. Các nghiệp vụ legacy chưa đồng bộ RBAC + branch assignment toàn bộ.
- Public GET /api/v1/cinemas/showtimes?branch_id=<uuid>&date=YYYY-MM-DD&page=1&movie_id=<uuid>&format=2D&search=...: branch mặc định HQ001, ngày giờ Việt Nam, size=12, total; trả LIVE, branch/room ACTIVE, SCHEDULED chưa bắt đầu. DRAFT trả 404 kể cả đã xác nhận. Frontend trang /showtimes chọn rạp ACTIVE từ /api/v1/cinemas; có thể mở từ trang /cinemas, giữ bộ lọc phim, chọn suất theo ID live.
- GET/POST /api/v1/admin/cinemas/workspaces/{branch}/preparation; POST /api/v1/admin/cinemas/workspaces/{branch}/preparation/reopen. Đọc: quyền seat_manage hoặc showtime_manage và phạm vi workspace. Ghi: admin, chỉ branch DRAFT. Nút Xác nhận chuẩn bị/Mở lại cấu hình ở Không gian chi nhánh. Không có endpoint activation.

## Triển khai
Chỉ sau khi Phase 5 đã áp dụng; không có giao dịch đặt vé/thanh toán đang xử lý. Build bốn image sau (cinema-service Dockerfile chạy unit tests); sao lưu database, xác nhận pg_dump và pg_restore -l exit 0. Không reset, down -v hoặc chạy migration down.
```powershell
git status
git pull --ff-only origin feature/multi-branch-cinema
git log -1 --oneline
docker compose --parallel 1 --progress plain build migrate cinema-service api-gateway frontend
docker compose exec -T postgres pg_dump -U postgres -d cinema_app -Fc -f /tmp/hq_before_schedule_preparation.dump
docker compose cp postgres:/tmp/hq_before_schedule_preparation.dump ../hq_before_schedule_preparation.dump
Get-Item ../hq_before_schedule_preparation.dump
docker compose exec -T postgres pg_restore -l /tmp/hq_before_schedule_preparation.dump
docker compose up --no-deps --no-build --force-recreate --exit-code-from migrate migrate
Get-Content -Raw .\docs\tests\cinema_schedule_preparation_smoke.sql | docker compose exec -T postgres psql -U postgres -d cinema_app -v ON_ERROR_STOP=1
docker compose up -d --no-deps --no-build --force-recreate cinema-service api-gateway frontend
docker compose restart nginx
docker compose ps -a
```
Mỗi bước phải thành công trước bước tiếp theo. Smoke SQL chỉ chạy ở dev; fixture rollback. Nếu lỗi, dừng trước khi recreate, gửi log.

## Kiểm thử
1. API /api/v1/cinemas/showtimes mặc định HTTP 200; branch HQ002 HTTP 404; branch_id=bad HTTP 400. Trang /showtimes tải rạp HQ001, lọc ngày giờ Việt Nam, chọn một suất tương lai để đặt vé như trước.
2. Admin mở Không gian chi nhánh HQ002: kiểm tra phòng/ghế và lịch tương lai. Nếu lịch đã hết hạn, xóa/lập lại lịch trước khi xác nhận. HQ003 có phòng nhưng chưa có lịch: không cho xác nhận. HQ004 chưa có phòng: không cho xác nhận.
3. Xác nhận HQ002, kiểm tra branch vẫn DRAFT, view ghi PREPARED cùng ID; thử sửa/xóa lịch qua API phải 409, mở lại rồi sửa được. SQL smoke kiểm tra trực tiếp trigger và không có dữ liệu leak vào live.
4. Test đơn vị chạy lúc build. TestWorkspaceAPIWithDB cần CINEMA_TEST_DSN là database test riêng đã migrate và seed; kiểm tra role, scope, readiness, seal/reopen. Chưa chạy compiler, SQL integration hay UI E2E trên máy người dùng trong phiên ChatGPT.

## Phase 6B / tiếp theo
Cần rà soát movie-service, booking/POS, payment, worker, ticket/QR, analytics và chatbot theo branch, đổi room_number uniqueness trong live schema, chuyển nguyên ID phòng/ghế/lịch vào bảng vận hành trong transaction, đồng bộ các thao tác staff và kiểm thử phân quyền. Chỉ bỏ activation gate sau kiểm thử tích hợp đầy đủ. Phase 6A không tuyên bố đã thực hiện promotion vào bảng live hoặc cho khách mua vé tại HQ002–HQ004.

## Phase 6B implementation
[Controlled physical promotion](MULTI_BRANCH_LIVE_PROMOTION.md) supersedes the previous proposed next step. Branch activation is still locked.
