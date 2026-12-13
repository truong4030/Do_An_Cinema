# Giai đoạn 3 — Nền tảng bán hàng và kho chuẩn bị theo chi nhánh

## Phạm vi và giới hạn
HQ001 là chi nhánh duy nhất đang mở bán. HQ002–HQ004 vẫn DRAFT; không bỏ hai ràng buộc phase gate, không promote phòng/ghế/lịch nháp vào các bảng bán vé trong lần này. Không thay đổi giá hoặc số dư kho HQ001, không xóa booking/vé/thanh toán/voucher. Chưa hoàn tất voucher theo rạp, fulfillment, thanh toán, POS và báo cáo đa chi nhánh; không coi đây là bản đã mở bán bốn rạp.

## Booking
- cinema_booking_branches: snapshot branch_id theo booking_id. Backfill theo bookings → showtimes → cinema_room_branches; khóa ghi bookings trong transaction migration, không tự gán một branch khi thiếu mapping. Chạy lại không tạo trùng. Trigger AFTER INSERT tự lưu snapshot từ suất chiếu của chi nhánh ACTIVE, cùng transaction với booking. Trigger chặn đổi branch_id/booking_id của snapshot, chặn đổi showtime của booking, và đổi phòng của suất chiếu đã có booking.
- Booking Service xác nhận suất chiếu SCHEDULED, thời gian chưa bắt đầu, phòng ACTIVE và branch ACTIVE trên primary DB, kiểm tra từng seat thuộc phòng và AVAILABLE. Kiểm tra trước Redis lock, rồi trong transaction với row locks. So sánh chính xác ID ghế do Movie Service trả về, kiểm tra mỗi insert booking_seats tạo đúng một dòng. Trigger booking_seats kiểm tra liên kết booking/seat/showtime/branch cho các ghi mới. Không tự chỉnh các vé seed cũ, không coi kiểm tra này là kiểm thử chống bán trùng đồng thời; cơ chế Redis và unique ticket cũ vẫn giữ.
- Không thêm cột vào bookings để giữ tương thích với Bun ở các service khác. Chi nhánh cho payment/report sẽ được lấy từ snapshot này khi tích hợp. Không nhận branch_id tùy ý từ khách.
- Bắt buộc migrate trước khi chạy Booking Service phiên bản mới.

## Kho
- cinema_setup_inventory PK(branch_id,product_id): giá (1–10.000.000 VND), stock (0–1.000.000), enabled, revision. Chỉ dùng cho chi nhánh đang DRAFT, không tạo dòng HQ001. Danh mục sản phẩm chung từ concession_products, số dư mặc định rạp mới = 0, enabled = false. Giá danh mục là giá gợi ý đến khi thiết lập giá riêng. Không copy số dư HQ001.
- cinema_setup_inventory_log: người thao tác, giá/tồn trước và sau, trạng thái, lý do. Transaction khóa dòng chi nhánh, kiểm tra revision, lưu tồn và log cùng lúc; cập nhật cũ trả 409. Không hỗ trợ điều chuyển kho, reserve/release hoặc fulfillment cho rạp DRAFT; enabled chỉ là dự kiến kinh doanh.
- Admin hoặc nhân viên có concession_manage, tài khoản ACTIVE và được phân công đúng rạp (HQ001 vẫn dùng quyền legacy). Đọc kho HQ001 từ bảng đang bán, không ghi qua workspace. API không tin quyền do trình duyệt cung cấp.
- API GET /api/v1/admin/cinemas/workspaces/{branch}/inventory, PUT /api/v1/admin/cinemas/workspaces/{branch}/inventory/{product} với price, stock, enabled, revision, reason. 401 khi thiếu token; 403 không quyền/phân công; 409 cập nhật revision cũ hoặc ghi HQ001.
- Giao diện Không gian chi nhánh → Thiết lập kho bỏng nước; nhập giá và số lượng, bật dự kiến bán, nhập lý do. Xem lịch sử 100 mục gần nhất. Đối chiếu HQ001 ở workspace chỉ đọc hoặc dùng trang quản lý kho cũ.

## Triển khai dev
Chỉ chạy lúc không có giao dịch đang diễn ra. Kiểm tra nhánh, git status, build trước; sao lưu DB ra ngoài repository, không commit backup. Migration mới có lock_timeout 10s; nếu gặp lock contention, không reset, kiểm tra transaction đang chạy rồi thử lại khi hệ thống rảnh. 
```powershell
git pull --ff-only origin feature/multi-branch-cinema
docker compose --parallel 1 --progress plain build migrate cinema-service booking-service frontend
docker compose exec -T postgres pg_dump -U postgres -d cinema_app -Fc -f /tmp/hq_before_sales_foundation.dump
docker compose cp postgres:/tmp/hq_before_sales_foundation.dump ../hq_before_sales_foundation.dump
Get-Item ../hq_before_sales_foundation.dump
docker compose up --no-deps --no-build --force-recreate --exit-code-from migrate migrate
docker compose exec postgres psql -U postgres -d cinema_app -c "SELECT table_name FROM information_schema.tables WHERE table_schema='public' AND table_name IN ('cinema_booking_branches','cinema_setup_inventory','cinema_setup_inventory_log') ORDER BY table_name;"
docker compose exec postgres psql -U postgres -d cinema_app -c "SELECT count(*) AS missing FROM bookings b LEFT JOIN cinema_booking_branches m ON m.booking_id=b.id WHERE m.booking_id IS NULL;"
docker compose up -d --no-deps --no-build --force-recreate cinema-service booking-service frontend
docker compose restart nginx
docker compose ps cinema-service booking-service frontend nginx
```
Chỉ chạy bước recreate khi migration exit 0 và missing=0. Không chạy down/reset/down -v. 
Test DB (không phải DB đang mở bán): `Get-Content -Raw .\docs\tests\cinema_sales_foundation_smoke.sql | docker compose exec -T postgres psql -U postgres -d cinema_app -v ON_ERROR_STOP=1` — script BEGIN/ROLLBACK; có thể skip một số case nếu thiếu fixture. 
```sql
SELECT b.code,p.name,i.price,i.stock,i.enabled,i.revision FROM cinema_setup_inventory i
JOIN cinema_branches b ON b.id=i.branch_id JOIN concession_products p ON p.id=i.product_id ORDER BY b.code,p.name;
```

## Kiểm thử
Go: go test ./... trong cinema-service và booking-service (có thể cần các dependencies). TestWorkspaceAPIWithDB mở rộng với inventory, phải dùng CINEMA_TEST_DSN của database test riêng đã migrate/seed. Bao gồm giá/số dư khác nhau tại A/B, HQ001 không thay đổi, 409 revision cũ, 403 khi thiếu quyền. TestValidateInventory kiểm tra dữ liệu không hợp lệ. Chưa chạy các test trên PostgreSQL thật và chưa xác nhận Docker build.
UI: thử cùng sản phẩm Pepsi tại HQ002 (45, 27.000) và HQ003 (22, 30.000), tải lại, kiểm tra nhật ký và HQ001 không đổi. Test staff chỉ được gán A + concession_manage; A truy cập được, B bị từ chối. Đặt vé HQ001 đúng ghế qua luồng khách hiện tại, thử ghế sai phòng trên môi trường test, kiểm tra snapshot và không có đơn mới nếu bị từ chối.
Các bước còn lại: migrate room/showtime chính và phân vùng toàn bộ query public/staff; kho live reservation/release/fulfillment; voucher scope quote/apply/confirm; payment/POS/QR và đối soát; analytics; chatbot; kiểm thử end-to-end, concurrency, restore; gate activation. Không mở bán sớm.
