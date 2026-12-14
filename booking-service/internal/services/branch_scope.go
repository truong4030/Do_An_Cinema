package services

import (
 "context"
 "database/sql"
 "errors"
 "fmt"

 "github.com/uptrace/bun"
)

var ErrBranchAccess=errors.New("Không có quyền thực hiện nghiệp vụ tại chi nhánh")

type bookingScope struct{
 RoomID string
 BranchID string
 BranchName string
 BranchCode string
 BranchAddress string
}
type pricedSeat struct{
 ID string
 SeatNumber string
 Price float64
}

// Uses the primary database and the authoritative room mapping; browser
// branch IDs and cached RPC prices are not a source of financial truth.
func readSellableScope(ctx context.Context,db bun.IDB,showtimeID string)(bookingScope,error){
 var scope bookingScope
 err:=db.NewRaw(`SELECT st.room_id,c.id AS branch_id,c.name AS branch_name,c.code AS branch_code,c.address AS branch_address FROM showtimes st
 JOIN rooms r ON r.id=st.room_id
 JOIN cinema_room_branches m ON m.room_id=r.id AND m.branch_id=r.branch_id
 JOIN cinema_branches c ON c.id=m.branch_id
 WHERE st.id=? AND c.status='ACTIVE' AND r.status='ACTIVE'
 AND st.status='SCHEDULED' AND st.start_time>now()
 FOR SHARE OF st,r`,showtimeID).Scan(ctx,&scope)
 if errors.Is(err,sql.ErrNoRows){return scope,fmt.Errorf("%w: suất chiếu chưa mở bán hoặc đã bắt đầu",ErrInvalidBookingData)}
 return scope,err
}

func readPricedSeats(ctx context.Context,db bun.IDB,showtimeID,roomID string,seatIDs []string)([]pricedSeat,error){
 seats:=[]pricedSeat{}
 err:=db.NewRaw(`SELECT s.id,s.row_number||s.seat_number AS seat_number,
 round(st.base_price * CASE s.seat_type WHEN 'REGULAR' THEN 1 WHEN 'VIP' THEN 1.5 WHEN 'COUPLE' THEN 2.5 END,2)::float8 AS price
 FROM seats s JOIN showtimes st ON st.room_id=s.room_id AND st.id=?
 WHERE s.room_id=? AND s.id IN (?) AND s.status='AVAILABLE'
 AND s.seat_type IN ('REGULAR','VIP','COUPLE')
 ORDER BY s.id FOR UPDATE OF s`,showtimeID,roomID,bun.In(seatIDs)).Scan(ctx,&seats)
 if err!=nil{return nil,err}
 if len(seats)!=len(seatIDs){return nil,fmt.Errorf("%w: ghế không thuộc phòng chiếu hoặc không khả dụng",ErrInvalidBookingData)}
 for _,s:=range seats{if s.Price<=0{return nil,ErrInvalidBookingData}}
 return seats,nil
}

func validateBookingScope(ctx context.Context,db bun.IDB,showtimeID string,seatIDs []string)error{
 scope,err:=readSellableScope(ctx,db,showtimeID);if err!=nil{return err}
 _,err=readPricedSeats(ctx,db,showtimeID,scope.RoomID,seatIDs);return err
}

// Existing JWT authentication identifies the user, but staff permissions and
// branch assignments are re-read from the primary database at transaction time.
func authorizeBooking(ctx context.Context,db bun.IDB,userID,branchID,permission string,staffOnly,lock bool)error{
 var actor struct{Role string;Allowed bool}
 err:=db.NewRaw(`SELECT r.name AS role,EXISTS(SELECT 1 FROM role_permissions rp JOIN permissions p ON p.id=rp.permission_id WHERE rp.role_id=r.id AND p.code=?) AS allowed
 FROM users u JOIN roles r ON r.id=u.role_id WHERE u.id=? AND upper(u.status)='ACTIVE'`,permission,userID).Scan(ctx,&actor)
 if errors.Is(err,sql.ErrNoRows){return ErrBranchAccess};if err!=nil{return err}
 if actor.Role=="admin"{return nil}
 if !actor.Allowed{return ErrBranchAccess}
 if !staffOnly{return nil}
 if actor.Role!="manager_staff"&&actor.Role!="ticket_staff"{return ErrBranchAccess}
 q:="SELECT user_id FROM staff_branch_assignments WHERE user_id=? AND branch_id=?"
 if lock{q+=" FOR SHARE"}
 var id string
 err=db.NewRaw(q,userID,branchID).Scan(ctx,&id)
 if errors.Is(err,sql.ErrNoRows){return ErrBranchAccess};return err
}

func bookingScopeForID(ctx context.Context,db bun.IDB,id string)(bookingScope,error){
 var scope bookingScope
 err:=db.NewRaw(`SELECT st.room_id,c.id AS branch_id,c.name AS branch_name,c.code AS branch_code,c.address AS branch_address
 FROM cinema_booking_branches x JOIN cinema_branches c ON c.id=x.branch_id JOIN bookings b ON b.id=x.booking_id
 JOIN showtimes st ON st.id=b.showtime_id WHERE x.booking_id=?`,id).Scan(ctx,&scope)
 return scope,err
}

func checkExpectedBookingBranch(offline bool,expected,actual string)error{
 if offline&&expected==""{return fmt.Errorf("%w: cần chọn chi nhánh bán vé",ErrInvalidBookingData)}
 if expected!=""&&expected!=actual{return ErrBranchAccess}
 return nil
}
