# Phase 9A · Báo cáo theo chi nhánh

Dịch vụ `analytics-service` đọc PostgreSQL của hệ thống đã hoàn thành Phase 8D. Bản cập nhật dùng bảng hiện có, không cần chạy migration hay tạo lại dữ liệu. Hai trang quản trị hiện tại dùng số liệu trong phạm vi mà người đăng nhập được xem. Bộ chọn chi nhánh và màn hình so sánh các rạp thuộc Phase 9B.

## Cập nhật từ PowerShell

Chạy tại thư mục chứa `docker-compose.yml` trên nhánh `feature/multi-branch-cinema` khi các dịch vụ khác đang hoạt động. Compose dùng chung `JWT_SECRET` trong tệp `.env` ở thư mục gốc với dịch vụ xác thực.

```powershell
& {
    if ((git branch --show-current) -ne 'feature/multi-branch-cinema') { throw 'Sai nhánh Git' }
    git pull --ff-only origin feature/multi-branch-cinema
    if ($LASTEXITCODE) { throw 'Không cập nhật được mã nguồn' }
    docker compose --parallel 1 --progress plain build analytics-service frontend
    if ($LASTEXITCODE) { throw 'Build chưa thành công' }
    docker compose up -d --no-deps --no-build --force-recreate analytics-service frontend
    if ($LASTEXITCODE) { throw 'Không khởi động được dịch vụ' }
    docker compose restart nginx
    if ($LASTEXITCODE) { throw 'Cần kiểm tra nginx' }
    Invoke-RestMethod http://localhost:8087/health
}
```

Kết quả `success = True` xác nhận dịch vụ đang chạy. Đăng nhập trang quản trị và mở `/admin/revenue` để xem số liệu. Khi cần chẩn đoán lỗi khởi động, chạy `docker compose logs --tail 60 analytics-service`.

## Quyền truy cập

Mọi báo cáo dùng `GET /api/v1/analytics` kèm đường dẫn trong bảng và header `Authorization: Bearer <access_token>`. Dịch vụ xác thực token và đọc lại trạng thái tài khoản, vai trò cùng phân công trong cùng giao dịch chỉ đọc với báo cáo.

- `admin` xem tất cả chi nhánh `ACTIVE` hoặc chọn một chi nhánh trong số đó.
- `manager_staff` cần quyền `report_view` và chỉ xem được chi nhánh `ACTIVE` đang được phân công. Khi không truyền `branch_id`, báo cáo gộp các chi nhánh thuộc phạm vi này.
- Tài khoản bị khóa, nhân viên bán vé, tài khoản không có chi nhánh hợp lệ hay yêu cầu ngoài phạm vi nhận HTTP 403. Token thiếu, sai hoặc hết hạn nhận HTTP 401. Bộ lọc sai nhận HTTP 400.

Kết quả thành công gồm `success`, `data` và `meta`. Các trường `meta.branch_ids`, `meta.timezone` và `meta.currency` cho biết phạm vi chi nhánh, múi giờ và đơn vị tiền. Truy vấn trực tiếp theo quyền hiện tại, không dùng chung bộ nhớ đệm báo cáo giữa các tài khoản.

| Đường dẫn | Nội dung |
| --- | --- |
| `/branches` | Danh sách chi nhánh được phép xem, gồm `id`, `code` và `name` |
| `/revenue/total` | Tổng toàn kỳ, kể cả khi danh sách phim bị giới hạn |
| `/revenue/time` | Doanh thu theo ngày, tháng hoặc năm, kỳ mới nhất trước |
| `/revenue/by-branch` | So sánh theo rạp, gồm rạp chưa có doanh thu |
| `/revenue/by-movie` | Doanh thu theo phim |
| `/revenue/by-room` | Doanh thu theo phòng và rạp |
| `/revenue/by-showtime` | Suất có doanh thu trong kỳ và tỷ lệ lấp đầy của cả suất |
| `/revenue/by-genre` | Xếp mỗi phim vào thể loại ghi nhận đầu tiên để tránh cộng trùng |
| `/revenue/by-channel` | Đặt trực tuyến hoặc bán tại quầy |
| `/revenue/by-method` | Tiền mặt hoặc chuyển khoản |
| `/revenue/by-voucher` | Đơn có giảm giá, nhóm theo mã |
| `/revenue/by-product` | Số lượng và tiền từng món theo tên, giá lưu trên đơn |
| `/inventory` | Giá, tồn kho và trạng thái sản phẩm hiện tại theo rạp |
| `/occupancy` | Tỷ lệ lấp đầy theo giờ chiếu, gồm cả suất chưa bán vé, loại suất đã hủy hoặc đang chuẩn bị |

Dùng UUID từ `/branches` cho `branch_id`. Ngày bắt đầu và ngày kết thúc theo định dạng `YYYY-MM-DD`, tính cả hai ngày theo giờ Việt Nam. Bỏ cả hai để xem toàn kỳ. Các báo cáo doanh thu nhận thêm `movie_id`, `room_id`, `showtime_id` dạng UUID, `booking_type` (ONLINE hoặc OFFLINE) và `payment_method` (CASH hoặc BANK_TRANSFER). Riêng `/revenue/time` nhận `group_by` (day, month hoặc year). Các danh sách ngoài `/branches` hỗ trợ `limit` từ 1 đến 1000, mặc định 100 và `offset` từ 0 đến 1000000.

`/inventory` chỉ nhận chi nhánh và phân trang. `/occupancy` lọc theo ngày bắt đầu suất chiếu, chi nhánh, phim, phòng, suất và phân trang. Tỷ lệ lấp đầy bằng số ghế đã bán chia cho tổng số ghế có thể bán, tính cả ghế đã bán sau đó bị khóa. Ghế bị khóa chưa bán không vào mẫu số. Nếu không có ghế phù hợp, tỷ lệ bằng 0.

## Đối chiếu số tiền

Báo cáo dựa trên liên kết `cinema_booking_branches` của đơn, đối chiếu với chi nhánh sở hữu phòng. Đơn phải ở trạng thái `CONFIRMED`, thanh toán `COMPLETED`, số tiền dương và khớp tổng đơn. Dịch vụ kiểm tra cả phép tính khi có giá vé gốc. Mỗi đơn được cộng một lần dù có nhiều vé và nhiều mặt hàng.

| Chỉ số | Cách tính |
| --- | --- |
| `total_revenue` | Tổng tiền thực thu |
| `concession_revenue` | Tiền bỏng nước |
| `ticket_revenue` | Thực thu trừ tiền bỏng nước |
| `gross_ticket_revenue` | Tiền vé sau giảm cộng lại số tiền đã giảm |
| `voucher_discount` | Tổng tiền giảm trên đơn |
| `total_bookings` và `total_tickets` | Số đơn hợp lệ và số vé đã phát hành của các đơn đó |
| `avg_ticket_price` | Tiền vé sau giảm chia số vé, bằng 0 khi chưa có vé |

Ví dụ, một đơn tại HQ002 có một vé 65.000 đồng và một Coca-Cola M giá 27.000 đồng sẽ đóng góp 92.000 đồng doanh thu, giá vé trung bình 65.000 đồng. Đơn 57.000 đồng đã hủy với thanh toán thất bại không đóng góp doanh thu hoặc vé.

**Giới hạn về ngày ghi nhận.** Hiện tại dịch vụ thanh toán cập nhật `payments.updated_at` khi hoàn tất giao dịch. Báo cáo dùng trường này, dùng `payment_date` khi thiếu. Nếu sau này hệ thống sửa bản ghi sau thanh toán, ngày báo cáo có thể thay đổi. Khi bổ sung nghiệp vụ đó, cần ghi riêng thời điểm thanh toán thành công.

## Chạy lại kiểm thử tự động

Tại `analytics-service` chạy `npm ci` rồi `npm test`. Đặt biến môi trường `ANALYTICS_TEST_DSN` tới một PostgreSQL thử nghiệm đã có lược đồ Phase 8D để chạy cả nhóm HTTP và cơ sở dữ liệu. Nhóm này tạo bảng tạm trên một kết nối và bỏ qua nếu thiếu biến. Tại `FE` chạy `npm test -- --watchAll=false --runInBand` và `npm run build`.
