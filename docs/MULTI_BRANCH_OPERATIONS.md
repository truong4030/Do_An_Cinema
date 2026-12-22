# Quản lý phòng, ghế và lịch theo chi nhánh

## Cập nhật bản đã chạy branch-activation

Dùng PowerShell tại thư mục chứa `docker-compose.yml`, trên nhánh `feature/multi-branch-cinema`. Các lệnh này dùng PostgreSQL hiện có. Chạy từng dòng và dừng nếu một lệnh báo lỗi. Nên chọn lúc quầy không có giao dịch vì các dịch vụ sẽ khởi động lại.

```powershell
git pull --ff-only origin feature/multi-branch-cinema
docker compose --parallel 1 --progress plain build migrate cinema-service movie-service frontend
docker compose run --rm --no-deps migrate branch-operations
docker compose up -d --no-deps --no-build --force-recreate cinema-service movie-service frontend
docker compose restart api-gateway nginx
docker compose ps cinema-service movie-service frontend api-gateway nginx
```

Lệnh `branch-operations` chỉ cập nhật các hàm PostgreSQL sau khi kiểm tra điều kiện cài đặt. Có thể chạy lại. Việc cài mới đã bao gồm các hàm này trong bước kích hoạt. Không chạy `reset`, `down -v` hoặc nạp lại dữ liệu mẫu để nâng cấp.

Tải lại trang bằng Ctrl + F5. Các tab cũ gọi API ghi không có mã rạp sẽ nhận HTTP 410. Nếu giao diện báo cần cập nhật cơ sở dữ liệu, kiểm tra lại bước `branch-operations` và phiên bản image `migrate`.

## Sử dụng

Chọn rạp ở **Chi nhánh quản lý**. Ba trang dùng chung lựa chọn trong một thẻ trình duyệt theo tài khoản. Đường dẫn có `branch_id` được ưu tiên và phải khớp một rạp được phép. Khi đổi rạp từ biểu mẫu, hệ thống hỏi xác nhận bỏ thay đổi và trở về danh sách. Rạp nháp tiếp tục dùng **Không gian chi nhánh** cho đến khi Admin kích hoạt.

| Phần | Thao tác | Giới hạn |
| --- | --- | --- |
| 10A · Phòng chiếu | Tạo phòng kèm sơ đồ từ 1 đến 500 vị trí. Điều chỉnh phòng, khởi tạo ghế còn thiếu hoặc đồng bộ sức chứa | Số phòng duy nhất trong từng rạp. Đổi loại hoặc sức chứa cần xác nhận tạo lại sơ đồ. Lịch chưa hủy hoặc giao dịch liên quan chặn thay đổi cấu trúc. Không xóa phòng có lịch sử suất chiếu. |
| 10B · Ghế ngồi | Chọn phòng, bấm vào ghế trên sơ đồ hoặc dùng bảng. Thêm và xóa ghế tự cập nhật sức chứa | Không chuyển ghế sang phòng khác. Không đổi loại ghế có lịch sử giao dịch. Không khóa hoặc bảo trì ghế có giao dịch còn hiệu lực trong suất chưa kết thúc. |
| 10C · Lịch chiếu | Chọn phim, phòng, giờ Việt Nam, định dạng và giá vé. Xem theo bảng hoặc dòng thời gian | Máy chủ tính giờ kết thúc. Giá cơ bản là số chẵn từ 2 đến 10.000.000 đồng. Hai suất cùng phòng cách ít nhất 15 phút. Chỉ sửa hoặc hủy suất sắp chiếu chưa có giao dịch. Hủy giữ lịch sử. |
| 10D · Phân quyền | Admin chọn mọi rạp hoạt động. Quản lý chỉ thấy rạp được phân công, theo `seat_manage` hoặc `showtime_manage` | Nhân viên bán vé không được quản lý ba chức năng này. Quyền và phân công được kiểm tra lại từ cơ sở dữ liệu cho từng yêu cầu. |

Các trang quản lý dùng `/api/v1/admin/cinemas/operations/{branch}/rooms`, `/seats` và `/showtimes` trong cùng phạm vi. Danh sách rạp lấy từ `/api/v1/admin/cinemas/workspaces`. Các API đọc phục vụ khách hàng vẫn hoạt động. Bán vé và báo cáo có bộ chọn rạp riêng.

## Kiểm thử trên môi trường phát triển

Khi HQ001 và HQ002 đã hoạt động, có tài khoản Admin, nhân viên bán vé và phim có thời lượng hợp lệ, chạy kiểm thử SQL dưới đây. Mỗi tệp tự hoàn tác trong giao dịch. Tệp `cinema_activation_smoke.sql` còn cần dữ liệu nhân viên, sản phẩm và quyền giao hàng của bước kích hoạt.

```powershell
foreach ($test in 'cinema_operations_smoke','cinema_activation_smoke','cinema_payment_integrity_smoke') {
    Get-Content -Raw ".\docs\tests\$test.sql" | docker compose exec -T postgres psql -U postgres -d cinema_app -v ON_ERROR_STOP=1
    if ($LASTEXITCODE -ne 0) { throw "Test failed - $test" }
}
```

Mỗi tệp phải kết thúc bằng `ROLLBACK` sau các thông báo `PASS`. Kiểm tra thêm trên giao diện bằng cách chọn HQ002, chuyển qua ba trang, tải lại và đổi về HQ001. Cùng một số phòng ở hai rạp phải có hai sơ đồ độc lập. Thử quản lý chỉ phụ trách HQ002 và kiểm tra không thể truy cập đường dẫn HQ001.

Kiểm thử Go `TestOperationPostgres` chỉ chạy khi đặt `CINEMA_OPERATIONS_TEST_DSN` trỏ đến **bản sao dùng riêng cho kiểm thử**. Bài này tạo dữ liệu có lưu lịch sử, cần HQ001, HQ002, một rạp nháp, một quản lý chỉ được phân công tại HQ002 có đủ hai quyền, một vé HQ002 chưa tới giờ chiếu và phim hợp lệ. Không đặt biến này cho cơ sở dữ liệu vận hành.

```powershell
Push-Location .\cinema-service
go test -count=1 ./...
Pop-Location
Push-Location .\FE
npm test -- --watchAll=false --runInBand
Pop-Location
```
