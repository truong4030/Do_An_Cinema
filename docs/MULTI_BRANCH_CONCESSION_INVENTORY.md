# Phase 5 — Kho bỏng nước theo chi nhánh

## Thiết kế và giới hạn
- HQ001 giữ concession_products.price/stock/active là nguồn dữ liệu duy nhất; không sao chép, không reset tồn kho hoặc đổi ID. Metadata sản phẩm dùng chung. HQ002–HQ004 sử dụng cinema_setup_inventory theo (branch_id,product_id); cùng dòng dữ liệu sẽ làm số dư vận hành khi chi nhánh được phép mở bán. Không có bước copy nên không mất cập nhật kho đã chuẩn bị.
- View cinema_concession_inventory thống nhất cách đọc. View bao gồm cả DRAFT cho kiểm tra DB, không phải API công khai. API catalog kiểm tra branch ACTIVE; mặc định HQ001 để tương thích cũ. Các rạp DRAFT vẫn bị chặn ở DB và API. Không bỏ phase gate, không promote phòng/lịch.
- GET /api/v1/concessions/bookings/{id}/catalog lấy chi nhánh từ snapshot của booking và kiểm tra chủ sở hữu. ConcessionPicker dùng endpoint này cả checkout và POS. Khách không thể chọn nguồn kho bằng request cart. GET /api/v1/concessions/catalog?branch_id=<uuid> dùng chi nhánh ACTIVE; không truyền thì HQ001.
- Cart locks booking rồi khóa dòng kho vật lý theo product_id đã sắp xếp. Kiểm tra tồn, cập nhật delta và log cùng transaction; nonlegacy tăng revision. Đơn lưu unit_price và tên; giá có thể cập nhật khi khách lưu lại cart trước thanh toán (như cũ), không tự thay đổi khi đã chốt. Hủy đơn không có payment COMPLETED: reconcile trả lại chính kho của booking và chuyển CANCELLED trong một transaction. Trạng thái CANCELLED ngăn hoàn lần hai. Đơn có thanh toán thành công cần luồng hoàn tiền riêng, chưa tự trả kho.
- concession_stock_log thêm branch_id mặc định HQ001 cho nhật ký cũ. Trigger từ chối log có booking_id nhưng sai snapshot chi nhánh. Log setup cũ giữ nguyên. Điều chỉnh kho thủ công có giới hạn 1 triệu gồm cả hàng đang giữ để còn chỗ hoàn tồn; nếu dữ liệu cũ đã vượt ngưỡng thì cần kiểm tra trước khi điều chỉnh tăng.
- Các API admin concession products/stock/orders/fulfill/report, batch/lookup/print dùng branch_id query (mặc định HQ001). Admin được chọn rạp ACTIVE; staff phải có quyền nghiệp vụ và phân công rạp. API quản lý danh mục chung vẫn ở HQ001. Không cho rạp DRAFT thao tác phục vụ. Đọc cart POS cũng kiểm tra phân công. Migration chỉ bootstrap HQ001 khi tạo assignment table lần đầu hoặc seed DB mới; không tự cấp lại phân công HQ001 bị thu hồi ở các lần migrate sau.
- Chưa có bộ chọn chi nhánh vận hành toàn cục trong FE admin; giao diện quản lý kho nháp vẫn giữ nguyên. Cần bổ sung cấu hình giá/enable ở rạp ACTIVE, giao diện staff chọn chi nhánh, payment/POS/worker/QR/analytics/chatbot và kiểm thử đồng thời liên dịch vụ trước mở bán HQ002–HQ004. Chatbot catalog cũ vẫn đọc HQ001, không được hiểu là tư vấn kho tất cả các rạp.
- Phase 5 là nền tảng vận hành stock và scope concession, không phải tuyên bố đã mở bán đa rạp. Chưa chạy build hoặc kiểm thử PostgreSQL thực tế trong môi trường ChatGPT.

## Triển khai trên dev đã áp dụng phase 4
Không có booking/payment đang xử lý. Kiểm tra commit và build trước; build concession tự chạy go test. Sau backup thành công mới migrate. Dùng upseed hiện tại, không reset/down -v.
```powershell
git status
git pull --ff-only origin feature/multi-branch-cinema
docker compose --parallel 1 --progress plain build migrate concession-service frontend
docker compose exec -T postgres pg_dump -U postgres -d cinema_app -Fc -f /tmp/hq_before_live_inventory.dump
docker compose cp postgres:/tmp/hq_before_live_inventory.dump ../hq_before_live_inventory.dump
Get-Item ../hq_before_live_inventory.dump
docker compose exec -T postgres pg_restore -l /tmp/hq_before_live_inventory.dump
docker compose up --no-deps --no-build --force-recreate --exit-code-from migrate migrate
Get-Content -Raw .\docs\tests\cinema_concession_inventory_smoke.sql | docker compose exec -T postgres psql -U postgres -d cinema_app -v ON_ERROR_STOP=1
docker compose up -d --no-deps --no-build --force-recreate concession-service frontend
docker compose restart nginx
```
Chỉ recreate nếu build, dump, migration và smoke test đều exit 0. Smoke test tạo fixture trong BEGIN/ROLLBACK; sequence ID của log có thể tăng, không để lại fixture. Không chạy trên DB production. Nếu migrate lỗi, dừng lại, gửi log, không reset.

## Kiểm thử
1. Public catalog mặc định HTTP 200; HQ002 DRAFT HTTP 404. Booking catalog không token HTTP 401. Login khách sở hữu booking HQ001, checkout đồ ăn giá đúng HQ001. Thay số lượng 1 -> 2 -> 1 kiểm tra delta -1/-1/+1. Bấm lưu lại số lượng không đổi không trừ thêm. Hủy hoặc hết hạn không thanh toán: kiểm tra stock phục hồi, log RELEASE một lần và status CANCELLED; chờ ít nhất một vòng reconcile. Nếu thanh toán sandbox: kiểm tra không hoàn kho, in và nhận đồ đúng quyền.
2. Kiểm tra admin/manager/ticket_staff có RBAC nhưng không assignment không truy cập kho/đơn/in của HQ001; admin phân công HQ001 rồi thử lại. Với rạp DRAFT, không cho public catalog hoặc fulfillment kể cả admin.
3. So sánh view và dữ liệu gốc của HQ001; HQ002, HQ003 còn đúng giá/stock đã thiết lập. SQL smoke kiểm tra view, giới hạn tồn, hoàn kho, trigger audit sai rạp, phase gate. Go test TestRequestedBranch chạy trong Docker build; TestBranchStockIsolation cần CONCESSION_TEST_DSN trỏ DB test riêng đã migrate, transaction rollback.
4. Khi phase gate được tháo trong giai đoạn sau, bắt buộc chạy booking E2E ở mỗi rạp, song song mua số lượng vượt stock, kiểm tra log/QR/phân công/thu hồi quyền và phục hồi khi worker khởi động lại trước activation.

## Giai đoạn tiếp theo
[Phase 6A — Chuẩn bị lịch chiếu và bộ chọn rạp](MULTI_BRANCH_SCHEDULE_PREPARATION.md).
