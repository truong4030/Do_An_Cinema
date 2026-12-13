# Cập nhật phạm vi voucher

Xem [MULTI_BRANCH_VOUCHERS.md](MULTI_BRANCH_VOUCHERS.md) cho voucher theo chi nhánh và giới hạn kho cũ HQ001. Chưa kích hoạt đa rạp.

# Cập nhật giai đoạn 3

Xem [MULTI_BRANCH_SALES_FOUNDATION.md](MULTI_BRANCH_SALES_FOUNDATION.md) cho nền tảng booking và kho theo chi nhánh. HQ001 vẫn là rạp duy nhất mở bán.

# Cập nhật giai đoạn 2

Xem [MULTI_BRANCH_WORKSPACE.md](MULTI_BRANCH_WORKSPACE.md) cho phạm vi đã triển khai sau giai đoạn 1. Tài liệu bên dưới mô tả baseline giai đoạn 1; gate mở bán vẫn giữ nguyên.

# HQ Cinema đa chi nhánh — Giai đoạn 1 (chưa mở bán đa rạp)

## Phạm vi đã triển khai
Nhánh này kế thừa feature/concession-service tại cbf3425. Không merge vào main hoặc nhánh đang chạy. Cinema Service (port nội bộ 8092) quản lý danh mục rạp, metadata và kế hoạch phòng/nhân sự. Admin-only API dùng JWT HS256 có hạn dùng và kiểm tra vai trò admin đang ACTIVE từ DB, không tin role do client cung cấp. Không cấp quyền vận hành liên chi nhánh ở giai đoạn này.

HQ001 là rạp hiện tại, ACTIVE. HQ002 (Cầu Giấy), HQ003 (Hà Đông), HQ004 (Long Biên) được tạo ở trạng thái DRAFT; tên/khu vực là đề xuất, địa chỉ/hotline để trống. Không tự tạo lịch, phòng thực tế, ghế, kho hoặc giao dịch cho ba rạp mới. DB có CHECK giới hạn ACTIVE vào HQ001 và mapping phòng thực tế vào HQ001. Không có API activate hay delete branch. Không sử dụng thủ công SQL để bỏ các CHECK.

## Dữ liệu và bảo toàn tương thích
- cinema_branches: danh mục rạp, mã duy nhất; không đổi code hoặc ID sau tạo.
- cinema_room_branches: mapping room ID hiện có tới HQ001. Giữ nguyên schema rooms, kể cả unique room_number, để không phá các service cũ dùng SELECT rooms.*. Trigger AFTER INSERT gán phòng tạo mới về HQ001, bao gồm seed lần cài mới. Mapping bị xóa theo room nếu room bị xóa hợp lệ.
- staff_branch_assignments: dữ liệu phân công dự kiến. Migration thêm nhân viên hiện hữu vào HQ001, nhưng không đổi role_permissions; HQ001 vẫn vận hành theo RBAC cũ. Nhân viên mới được backfill khi migration chạy lại. Ở giai đoạn này, phân công mới KHÔNG phải cơ chế authorization cho booking, voucher, kho, doanh thu hoặc xuất vé.
- cinema_room_plans: kế hoạch phòng riêng, unique (branch_id,room_number), sức chứa 1–500. Không ghi vào rooms/seats/showtimes.
- Không sửa ID vé, mã nhận bỏng nước, giao dịch, booking, tồn kho, voucher hiện hữu. Không sao chép tồn kho hoặc doanh thu sang rạp mới.
- Migration tạo bảng trong transaction; seed có ON CONFLICT. Chỉ cần chạy upseed, không reset.
- Rollback ứng dụng: quay về commit cơ sở, build lại frontend/gateway, dừng cinema-service. Các bảng mới và trigger có thể giữ nguyên. Không chạy migrate down/reset vì các lệnh đó ảnh hưởng các bảng nghiệp vụ cũ. Nếu cần rollback schema riêng, tạo bản sao DB và lập kế hoạch riêng.

## API giai đoạn 1
Public: GET /api/v1/cinemas chỉ trả ACTIVE. 
Admin:
- GET/POST /api/v1/admin/cinemas: danh sách/tạo DRAFT.
- GET/PUT /api/v1/admin/cinemas/{id}: chi tiết/sửa metadata (không đổi status/code).
- PUT /api/v1/admin/cinemas/{id}/room-plans: lưu kế hoạch một phòng (room_number,room_type,capacity).
- DELETE /api/v1/admin/cinemas/{id}/room-plans/{number}: xóa kế hoạch.
- PUT/DELETE /api/v1/admin/cinemas/{id}/staff/{user}: thêm/bỏ phân công dự kiến. Chỉ rạp DRAFT, chỉ thêm tài khoản nhân viên hoạt động.
- GET /health nội bộ kiểm tra HQ001 tồn tại và ACTIVE.

Giao diện: /admin/cinemas (admin), /cinemas (khách). Bộ chọn chi nhánh toàn cục chưa kích hoạt, để tránh tạo hiểu nhầm rằng các trang bán hàng đã có phạm vi chi nhánh. Link lịch chiếu từ trang public vẫn là luồng HQ001.

## Triển khai thử nghiệm
Chỉ dùng môi trường phát triển hoặc bản sao DB; không mở bán trong lúc thử. Kiểm tra git status trước khi chuyển nhánh. Cần .env gốc và .env của từng service như môi trường hiện tại (không commit secrets).
```powershell
git fetch origin
git switch -c feature/multi-branch-cinema --track origin/feature/multi-branch-cinema
docker compose config --quiet
docker compose --parallel 1 --progress plain build cinema-service migrate api-gateway frontend
```
Nếu nhánh đã tồn tại local, dùng git switch feature/multi-branch-cinema rồi git pull --ff-only origin feature/multi-branch-cinema. Nếu các thay đổi room/seat tại cbf3425 chưa được build/test, xác minh movie-service riêng trước. Chỉ chạy migration sau khi build thành công và sao lưu. Ví dụ trên DB thử nghiệm:
```powershell
docker compose exec -T postgres pg_dump -U postgres -d cinema_app -Fc -f /tmp/hq_before_branches.dump
docker compose cp postgres:/tmp/hq_before_branches.dump ./hq_before_branches.dump
docker compose up --no-deps --no-build --force-recreate --exit-code-from migrate migrate
Get-Content -Raw .\docs\tests\cinema_branch_smoke.sql | docker compose exec -T postgres psql -U postgres -d cinema_app -v ON_ERROR_STOP=1
docker compose up -d --no-deps --no-build --force-recreate cinema-service api-gateway frontend
docker compose restart nginx
docker compose ps cinema-service api-gateway frontend
curl.exe -i http://localhost:8000/api/v1/cinemas
curl.exe -i http://localhost:8000/api/v1/admin/cinemas
```
Kỳ vọng API public chỉ có HQ001, admin API không token trả 401. Mở /admin/cinemas bằng tài khoản admin, kiểm tra 4 rạp, tạo và sửa kế hoạch phòng tại HQ002, gán một nhân viên dự kiến; tài khoản manager/ticket staff/customer không truy cập được API admin (403 khi token hợp lệ). Thử chạy migration lần 2, so sánh counts và mapping; dữ liệu kế hoạch không mất. Script smoke dùng transaction và ROLLBACK; không dùng trên DB đang mở bán vì có thao tác insert thử và lock. Kiểm tra go test ./... trong cinema-service, npm run build trong FE. Chưa xác nhận kết quả thực thi từ môi trường ChatGPT.

## Các giai đoạn tiếp theo — điều kiện bắt buộc trước khi mở bán đa rạp
1. Thiết kế migration cutover: bổ sung branch_id NOT NULL, FK tới cinema_branches vào rooms và immutable snapshot vào bookings; cập nhật tất cả model Room ở movie/booking/worker/chatbot/migrate trước khi đổi schema, backfill chính xác, thay unique(room_number) bằng unique(branch_id,room_number). Tạm dừng ghi khi chuyển mapping. Không bỏ phase gate trước khi hoàn tất các bước dưới.
2. Branch Scope: admin toàn hệ thống; nhân viên được cấp RBAC + branch membership ACTIVE từ DB. API nhận branch chỉ làm filter, luôn suy ra branch từ resource (room → showtime → booking, seat → room, payment → booking). Chặn IDOR ở API đọc, ghi, list, export, QR và trực tiếp service. Ghi nhận branch + actor trong nhật ký. Quản lý phạm vi theo role và assignment; không cho manager tự cấp quyền toàn hệ thống.
3. Movie/Room/Seat/Showtime: phân trang, lọc branch, kiểm tra branch ACTIVE và phòng đủ ghế trước khi mở lịch; kiểm tra cả việc sửa phòng/suất đã có booking. Kế hoạch phòng được materialize một lần bằng transaction với UUID mới. Không đổi ID các phòng cũ. Giữ ghế theo showtime+seat; kiểm tra seat thuộc đúng room từ DB. 
4. Booking/POS/Payment/Worker: snapshot branch từ showtime trong transaction, không cho đổi branch sau đặt. Giữ ghế, hủy/hết hạn, checkout, QR và outbox phải nhất quán với branch. SePay dùng tài khoản tập trung; validate amount, callback signature và idempotency như hiện tại; đối soát theo snapshot branch, không nhận branch tùy ý từ callback. Kiểm tra luồng crypto riêng.
5. Concession: danh mục dùng chung, branch_concession_products PK(branch_id,product_id), migrate số dư kho cũ một lần về HQ001 (không copy lại khi rerun). Giữ/trả tồn kho theo branch trong transaction với booking lock; ghi ledger branch, price snapshot; QR chỉ giao tại đúng branch. Tạm ngưng ghi stock trong cutover. Không tự động chuyển stock đã giữ giữa rạp.
6. Voucher: mã chung, scope ALL/SELECTED + voucher_branches, giữ quyền lợi voucher đã lưu; xác định branch từ booking. Manager chỉ tạo voucher cho chi nhánh được cấp, admin có thể toàn chuỗi. Kiểm tra cả lúc quote/apply/confirm; xử lý idempotency và hạn.
7. FE: bộ chọn rạp, phim → rạp → lịch → ghế; admin branch context chỉ là tiện ích UI; không coi localStorage là quyền. Hiển thị chi nhánh trên vé, phiếu, lịch sử, email, POS; chặn chọn chéo. 
8. Analytics/Chatbot: doanh thu thực thu và tiền vé sau voucher riêng khỏi bỏng nước; nhóm theo immutable branch snapshot; chatbot dùng dữ liệu live và tools có xác thực, không đoán giá, tồn kho hay quyền lợi voucher. RAG cho chính sách, Function Calling cho dữ liệu động. Không triển khai điều chuyển kho/ca bán hàng cho tới khi sổ kho và đối soát chuẩn.
9. Gate mở bán: kiểm thử đủ A/B branches với trùng room_number, khách đặt hai rạp, không đặt ghế chéo, stock A/B độc lập, voucher A từ chối ở B, manager A không đọc hoặc sửa B, QR A không giao ở B, callback lặp không tăng doanh thu, expiry trả đúng stock, migration chạy lại không nhân đôi. Build + unit + integration + end-to-end phải đạt trước khi merge; kiểm thử restore DB. Chỉ sau đó thay CHECK phase gate bằng quy tắc chuyển trạng thái kiểm soát được.

## Tình trạng
Giai đoạn 1 là phần nền tảng và UI chuẩn bị, không phải hệ thống bán vé bốn rạp hoàn chỉnh. Các luồng 1–9 ở mục tiếp theo chưa triển khai. Không mở bán chi nhánh mới, không merge vào nhánh đang vận hành trước khi kiểm thử.
