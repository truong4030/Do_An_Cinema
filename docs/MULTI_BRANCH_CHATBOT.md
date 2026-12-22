# Phase 10 · Trợ lý HQ Cinema theo chi nhánh

## Dùng trên website

Mở biểu tượng robot ở góc dưới bên phải. Chọn rạp trong danh sách hoặc hỏi bằng mã rạp, tên chi nhánh hay tên khu vực có trong tên rạp. Có thể viết tiếng Việt không dấu. Khi nhiều chi nhánh cùng khớp, trợ lý đề nghị chọn một rạp. Chỉ những rạp đang mở bán xuất hiện trong danh sách.

| Câu hỏi thử | Kết quả cần kiểm tra |
| --- | --- |
| Danh sách rạp | Tên, địa chỉ, thành phố và điện thoại nếu hệ thống đã có dữ liệu |
| Lịch chiếu ở Cầu Giấy ngày mai | Các suất đang mở bán theo ngày ở Việt Nam |
| Lịch chiếu phim “Tên phim” ngày 20/12/2026 | Thay tên và ngày bằng dữ liệu đang mở bán. Phim không khớp cần được báo rõ |
| Suất số 1 | Kiểm tra lại suất đầu trong danh sách vừa trả về |
| Còn ghế VIP không? | Xem số ghế còn trống và giá theo từng loại còn bán được |
| Bỏng nước tại HQ002 | Hiển thị sản phẩm đang bán còn hàng theo giá của HQ002 |
| Còn HQ001 thì sao? | Tra lại cùng nội dung tại rạp khác |
| Ưu đãi HQ002 | Mã toàn hệ thống và mã áp dụng tại rạp đã chọn, còn lượt nhận |
| Voucher của tôi | Kiểm tra ví của tài khoản đã đăng nhập |
| Voucher tốt nhất | Tại trang xác nhận đơn, gợi ý mã hợp lệ trong ví giúp giảm nhiều nhất |

**Chọn ghế** mở sơ đồ đúng suất và chi nhánh. Suất hết chỗ vẫn có thể kiểm tra lại. Hệ thống chỉ giữ ghế khi khách thực hiện quy trình đặt vé. Trợ lý không tạo đơn, thu tiền, nhận hoặc áp dụng voucher thay khách.

Các câu hỏi lịch chiếu mặc định tra 7 ngày tiếp theo, hiển thị tối đa 6 suất đầu mỗi lượt. Có thể thu hẹp bằng tên phim, ngày cụ thể hoặc giờ như `19:30`. Với tên phim dễ nhầm, dùng dấu ngoặc kép. Danh sách bỏng nước hiển thị tối đa 15 sản phẩm, voucher tối đa 8 mã mỗi lượt. Giá và số ghế là thông tin tại thời điểm tra cứu. Hãy kiểm tra lại khi đặt vé.

## Phạm vi dữ liệu

- `POST /api/v1/chatbot/message` nhận `message` cùng các trường tùy chọn `conversation_id`, `branch_id`, `showtime_id` và `booking_id`. Dùng `conversation_id` do hệ thống trả về. Khi có kết quả, `data.showtimes` chứa mã suất, nhãn hiển thị và số chỗ còn lại.
- Dữ liệu suất và ghế tuân theo quy tắc của `cinema-service/sales_read.go`. Rạp và phòng phải đang hoạt động, suất phải trong tương lai, đang mở bán, giá cơ bản dương. Loại ghế đã khóa, đang giữ, đã xác nhận hoặc đã có vé. Đơn chờ xử lý tiếp tục giữ chỗ tới khi hệ thống hoàn tất hủy.
- Danh mục dịch vụ chung lấy từ `chatbot_catalog_items`. Bỏng nước lấy từ `cinema_concession_inventory` theo UUID chi nhánh. Khi so sánh giá giữa hai rạp, dùng cùng một sản phẩm đang có hàng ở cả hai.
- Voucher cá nhân và thanh toán dùng thao tác đọc của `voucher-service`. Mã chi nhánh của đơn được kiểm tra với chủ đơn đã đăng nhập. Khi rạp được hỏi khác rạp của đơn, trợ lý yêu cầu quay lại trang lịch chiếu.
- Redis ghi nhớ lựa chọn trong 15 phút kể từ lần tra cứu gần nhất. Dữ liệu ghi nhớ không chứa nội dung câu hỏi, token, mã đơn, giá, số lượng tồn kho hoặc kết quả voucher. Chọn biểu tượng làm mới để bắt đầu lại. Đổi tài khoản sẽ đóng và đặt lại hội thoại.
- Các câu hỏi nghiệp vụ được nhận diện sẽ truy vấn trực tiếp. Câu hỏi chung tiếp tục dùng trợ lý tài liệu và Gemini, có ngữ cảnh riêng theo rạp. Dịch vụ vẫn cần cấu hình Gemini và Redis như phiên bản trước.

## Cập nhật từ Phase 9B

Không thay đổi lược đồ PostgreSQL. Trong PowerShell, chạy tại thư mục dự án đang dùng Docker Compose.

```powershell
& {
    if ((git branch --show-current) -ne 'feature/multi-branch-cinema') { throw 'Sai nhánh Git' }
    git pull --ff-only origin feature/multi-branch-cinema
    if ($LASTEXITCODE) { throw 'Git pull gặp lỗi' }
    docker compose --parallel 1 --progress plain build chatbot frontend
    if ($LASTEXITCODE) { throw 'Build gặp lỗi' }
    docker compose up -d --no-deps --no-build --force-recreate chatbot frontend
    if ($LASTEXITCODE) { throw 'Cần kiểm tra chatbot và frontend' }
    docker compose restart nginx
    if ($LASTEXITCODE) { throw 'Cần kiểm tra nginx' }
    Invoke-RestMethod http://localhost:8089/health
}
```

Kiểm tra nhanh qua API Gateway bằng hai câu hỏi liên tiếp. Thay `HQ002` nếu rạp này chưa được kích hoạt.

```powershell
$url = 'http://localhost:8000/api/v1/chatbot/message'
$first = Invoke-RestMethod -Method Post -Uri $url -ContentType 'application/json' -Body '{"message":"Lich chieu HQ002"}'
$first.data.response
$body = @{ message = 'Con ghe khong?'; conversation_id = $first.data.conversation_id } | ConvertTo-Json
(Invoke-RestMethod -Method Post -Uri $url -ContentType 'application/json' -Body $body).data.response
```

Trong thư mục `chatbot` chạy `npm ci`, `npm run build` và `npm test -- --runInBand`. Trong `FE` chạy `npm ci`, `npm test -- --watchAll=false --runInBand` và `npm run build`. Trước khi đổi quy tắc ghế, kiểm tra cùng một suất trên trang chọn ghế và trong chatbot ở các trạng thái còn chỗ, đang giữ, đã hủy và đã phát hành vé.
