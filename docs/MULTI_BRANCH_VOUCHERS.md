# Voucher theo chi nhánh và bảo vệ luồng kho cũ

## Phạm vi
Tiếp nối 0021cd9. HQ001 vẫn là rạp duy nhất mở bán; HQ002–HQ004 vẫn DRAFT. Không promote setup rooms/showtimes, không thay đổi tồn kho cũ, không kích hoạt các rạp. Migration lần này cần chạy sau nền tảng booking branch snapshot.

## Voucher
- Bảng voucher_branches có PK(voucher_id,branch_id), FK tới danh mục voucher và chi nhánh. Voucher không có dòng phạm vi là ALL (giữ quyền lợi voucher cũ, kể cả đã lưu). Voucher mới SELECTED cần 1–100 UUID chi nhánh không trùng; danh sách được lưu trong cùng transaction với voucher. Không có API chỉnh phạm vi sau khi phát hành.
- Admin có thể tạo ALL hoặc SELECTED, xem toàn hệ thống. Manager_staff có voucher_manage chỉ quản lý SELECTED khi được phân công tất cả các rạp thuộc voucher; voucher ALL (kể cả voucher cũ) chỉ admin được quản lý trạng thái. Gỡ phân công sẽ mất quyền quản lý voucher tương ứng; không thay đổi quyền lợi của khách đã lưu. HQ001 yêu cầu assignment cho nghiệp vụ voucher mới; migration trước backfill staff HQ001.
- API GET /api/v1/admin/vouchers/branches trả danh sách rạp có thể chọn và allow_all. POST /api/v1/admin/vouchers nhận thêm branch_scope, branch_ids. Không gửi scope thì mặc định ALL, chỉ admin được dùng. API list, wallet, checkout trả branch_scope và branch_names. Checkout còn trả branch_id, branch_name từ snapshot booking.
- Voucher ACTIVE giới hạn vào rạp DRAFT sẽ không xuất hiện trên trang ưu đãi công khai và không thể nhận mới cho tới khi ít nhất một rạp trong phạm vi ACTIVE. Có thể chuẩn bị chương trình trước khai trương; không tự kích hoạt rạp. Khách đã lưu mã vẫn nhìn thấy lịch sử.
- Checkout so sánh snapshot branch của đơn với voucher_branches, đánh dấu lý do khi không hợp lệ. Confirm dùng cùng logic trong transaction có khóa voucher và đơn như trước. Trigger cinema_guard_voucher_scope kiểm tra ghi mới voucher_usages để chặn ghi sai rạp kể cả ngoài service. Không hủy lượt RESERVED/USED cũ do nâng cấp. Không đổi chính sách giảm tiền vé, giới hạn tiền thanh toán dương hoặc cơ chế voucher cho khách mới.
- FE: Quản lý khuyến mãi có lựa chọn toàn chuỗi hoặc checkbox chi nhánh; hiển thị phạm vi trên danh sách, thẻ voucher và modal checkout. Chatbot VoucherAdvisor trả phạm vi áp dụng từ API, không tự suy đoán; tổng thanh toán dự kiến có cộng tiền bỏng nước.

## Concession: lớp bảo vệ tạm thời (Phase 4)

Phần mô tả lịch sử này đã được tiếp nối bởi [Phase 5 — Kho bỏng nước theo chi nhánh](MULTI_BRANCH_CONCESSION_INVENTORY.md).
Legacy Concession Service vẫn sử dụng concession_products.stock. Các luồng cart/read, reconcile, giao hàng, danh sách đơn, report, staff summary/in vé hiện được giới hạn bằng cinema_booking_branches về HQ001. Do đó không được trừ hoặc hoàn vào kho HQ001 nếu sau này xuất hiện đơn rạp khác trước khi cutover. Không có reserve/release đa rạp thực tế ở giai đoạn này. Kho cinema_setup_inventory của rạp DRAFT vẫn chỉ là cấu hình chuẩn bị. Cần chuyển sang số dư live theo (branch_id,product_id), ledger, API catalog theo booking, fulfillment/QR và kiểm thử giao dịch đồng thời trước mở bán. Không bỏ phase gate để dùng các chức năng chưa hoàn chỉnh.

## Triển khai dev
Chỉ chạy khi không có giao dịch đang thực hiện. Nhánh phải chứa 0021cd9 và các commit sau. Nếu chưa build/migrate giai đoạn trước, cần áp dụng tất cả cùng lần này.
```powershell
git status
git pull --ff-only origin feature/multi-branch-cinema
docker compose --parallel 1 --progress plain build migrate cinema-service booking-service voucher-service concession-service chatbot frontend
docker compose exec -T postgres pg_dump -U postgres -d cinema_app -Fc -f /tmp/hq_before_voucher_scope.dump
docker compose cp postgres:/tmp/hq_before_voucher_scope.dump ../hq_before_voucher_scope.dump
Get-Item ../hq_before_voucher_scope.dump
docker compose up --no-deps --no-build --force-recreate --exit-code-from migrate migrate
docker compose exec postgres psql -U postgres -d cinema_app -c "SELECT to_regclass('public.voucher_branches');"
docker compose exec postgres psql -U postgres -d cinema_app -c "SELECT count(*) AS missing FROM bookings b LEFT JOIN cinema_booking_branches cb ON cb.booking_id=b.id WHERE cb.booking_id IS NULL;"
docker compose up -d --no-deps --no-build --force-recreate cinema-service booking-service voucher-service concession-service chatbot frontend
docker compose restart nginx
```
Nếu đã xác nhận triển khai 0021cd9, không cần build/recreate cinema-service và booking-service. Chỉ recreate sau khi build thành công, backup đã xác nhận, migration exit 0, bảng voucher_branches tồn tại và missing=0. Không reset/down -v. 

## Kiểm thử
- go test ./... trong voucher-service. TestNormalizeBranchScope: ALL, SELECTED một/nhiều rạp, UUID sai, trùng và danh sách rỗng.
- Trên database test riêng có booking HQ001: docs/tests/cinema_voucher_scope_smoke.sql kiểm tra voucher HQ002 bị từ chối ở HQ001, scope có HQ001 hợp lệ, ALL hợp lệ; BEGIN/ROLLBACK. PowerShell pipe nội dung script vào psql với -v ON_ERROR_STOP=1; không chạy ở DB có giao dịch thật.
- UI Admin: tạo ALL và HQ001, HQ002-only; kích hoạt với ngày giờ hiện hành. Khách chỉ thấy hai mã có thể nhận (nếu còn hiệu lực); voucher HQ002-only vẫn ẩn do rạp DRAFT. Xác nhận checkout HQ001 vẫn chấp nhận voucher hợp lệ. Manager có voucher_manage + assignment HQ002 không được tạo ALL hay thay đổi voucher của HQ003. Kiểm tra khách cũ vẫn thấy mã đã lưu và đơn HQ001 vẫn đặt đồ ăn, hết hạn trả tồn kho đúng.
- Chưa chạy build Go/React/TypeScript, PostgreSQL integration hay E2E trong môi trường ChatGPT. Không tuyên bố đã mở bán đa rạp.
