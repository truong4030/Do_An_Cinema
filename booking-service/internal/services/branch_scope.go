package services

import (
 "context"
 "database/sql"
 "errors"
 "fmt"

 "github.com/uptrace/bun"
)

// Uses the primary database. A setup room/showtime is never a sellable
// resource. The query does not trust a branch supplied by a browser.
func validateBookingScope(ctx context.Context,db bun.IDB,showtimeID string,seatIDs []string)error{
 var roomID string
 err:=db.NewRaw(`SELECT st.room_id FROM showtimes st
 JOIN rooms r ON r.id=st.room_id
 JOIN cinema_room_branches m ON m.room_id=r.id
 JOIN cinema_branches c ON c.id=m.branch_id
 WHERE st.id=? AND c.status='ACTIVE' AND r.status='ACTIVE'
 AND st.status='SCHEDULED' AND st.start_time>now()
 FOR SHARE OF st,r`,showtimeID).Scan(ctx,&roomID)
 if errors.Is(err,sql.ErrNoRows){return fmt.Errorf("%w: suất chiếu chưa mở bán hoặc đã bắt đầu",ErrInvalidBookingData)}
 if err!=nil{return fmt.Errorf("failed to check showtime scope: %w",err)}
 var found []string
 err=db.NewRaw("SELECT id FROM seats WHERE room_id=? AND id IN (?) AND status='AVAILABLE' ORDER BY id FOR SHARE",roomID,bun.In(seatIDs)).Scan(ctx,&found)
 if err!=nil{return fmt.Errorf("failed to check seat scope: %w",err)}
 if len(found)!=len(seatIDs){return fmt.Errorf("%w: ghế không thuộc phòng chiếu hoặc không khả dụng",ErrInvalidBookingData)}
 return nil
}
