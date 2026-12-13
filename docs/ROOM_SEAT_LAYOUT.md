# Quản lý phòng và sơ đồ ghế

## Tạo phòng
Mẫu mặc định STANDARD 150 (100 thường + 50 VIP), VIP 80 (24 thường + 40 VIP + 16 đôi), IMAX 200 (84 thường + 84 VIP + 32 đôi). Loại phòng và sức chứa đồng bộ hai chiều trong chế độ mẫu; bật tùy chỉnh nếu cần 1–500 vị trí. Mỗi bản ghi COUPLE vẫn là một vị trí đặt vé như nghiệp vụ hiện tại, không tự động nhân đôi số người hoặc giá. Xem trước sơ đồ, nhấn Tạo phòng và ghế. Backend sinh mã ghế và lưu cùng phòng trong một transaction. Không gọi API tạo từng ghế từ trình duyệt.

## Phòng cũ
Danh sách phòng hiển thị actual_seats / capacity. Khởi tạo ghế chỉ cho phòng có 0 ghế và không có booking. Không cần xóa Phòng 6. Phòng có ghế nhưng lệch sức chứa có thể đồng bộ capacity về số bản ghi hiện có sau xác nhận; không thay đổi ID hoặc loại ghế cũ. Không tự động bổ sung/xóa ghế ở các phòng có dữ liệu. Phòng chưa đủ ghế không tạo được suất chiếu mới. Chỉnh sửa thủ công cấu trúc ghế bị hạn chế khi có lịch chiếu; trạng thái ghế vẫn quản lý được. Xóa phòng chỉ khi không có lịch chiếu, vé hoặc booking_seats liên quan. Các suất chiếu cũ không bị sửa tự động.

## API
GET /api/v1/rooms và /rooms/{id} thêm actual_seats. POST /rooms tự tạo phòng và ghế. PUT /rooms/{id} với duy nhất initialize_seats:true khởi tạo phòng rỗng; với duy nhất sync_capacity:true cập nhật sức chứa khai báo. Các thao tác ghi room/seat cần admin hoặc nhân viên có seat_manage, thao tác ghi showtime cần showtime_manage. JWT_SECRET từ .env gốc được truyền vào movie-service. GET vẫn giữ nguyên. Không thay đổi quyền mặc định, không đổi mã RBAC.

## Triển khai
Kiểm tra git status rồi pull feature/concession-service. Build movie-service frontend migrate (migrate chỉ đổi seed cho lần cài mới, không cần chạy lại trên DB hiện tại). Tạo lại movie-service và frontend, restart nginx. Không reset dữ liệu.
```powershell
git pull --ff-only origin feature/concession-service
docker compose --parallel 1 --progress plain build movie-service frontend migrate
docker compose up -d --no-deps --no-build --force-recreate movie-service frontend
docker compose restart nginx
docker compose ps movie-service frontend nginx
```
Sau khi tải lại trang, mở quản lý phòng. Kiểm tra Phòng 6, nhấn Khởi tạo ghế nếu 0 ghế, tạo suất chiếu phù hợp và thử chọn ghế khách hàng/POS. Với phòng cũ lệch số lượng, chỉ đồng bộ sau khi kiểm tra số ghế thực tế.
```sql
SELECT r.room_number,r.room_type,r.capacity,count(s.id) AS actual_seats
FROM rooms r LEFT JOIN seats s ON s.room_id=r.id
GROUP BY r.id,r.room_number,r.room_type,r.capacity ORDER BY r.room_number;
```
## Kiểm thử
Go: go test ./... trong movie-service và migrate. FE: npm test -- --watchAll=false --runInBand, npm run build.
Kiểm tra 3 mẫu, tùy chỉnh 100/500, hàng AA, các vị trí COUPLE, tạo trùng số phòng, gọi khởi tạo lần hai, khách gọi API ghi phải bị từ chối, phòng thiếu ghế không tạo lịch chiếu mới, phòng đã có vé không xóa được. Kiểm tra rollback nếu insert ghế thất bại. Bản nâng cấp không thay đổi cơ chế giá/đặt ghế đôi hoặc tự động cải tạo các phòng cũ.
