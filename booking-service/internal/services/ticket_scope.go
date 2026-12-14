package services

import (
 "context"
 "database/sql"
 

 "booking-service/internal/types"
 "github.com/google/uuid"
 "github.com/uptrace/bun"
)

func validTicketUUID(s string)bool{u,err:=uuid.Parse(s);return err==nil&&u.String()==s}

func validateTicketSearch(branch,booking,showtime,ticket string)error{
 if !validTicketUUID(branch){return ErrInvalidBookingData}
 count:=0
 for _,id:=range []string{booking,showtime,ticket}{
  if id!=""{if !validTicketUUID(id){return ErrInvalidBookingData};count++}
 }
 if count!=1{return ErrInvalidBookingData};return nil
}

func authorizeTicketBranch(ctx context.Context,db bun.IDB,uid,branch string,issue,lock bool)error{
 if err:=authorizeBooking(ctx,db,uid,branch,"ticket_view",true,lock);err!=nil{return err}
 if issue{if err:=authorizeBooking(ctx,db,uid,branch,"ticket_admit",true,lock);err!=nil{return err}}
 var active bool
 if err:=db.NewRaw("SELECT EXISTS(SELECT 1 FROM cinema_branches WHERE id=? AND status='ACTIVE')",branch).Scan(ctx,&active);err!=nil{return err}
 if !active{return ErrBranchAccess}
 return nil
}

// Ticket lookup uses the immutable booking branch snapshot, never a browser
// supplied owner or the legacy movie service's branch default. A ticket ID
// lookup returns its booking's tickets only if the seed ticket is in scope.
func readScopedTickets(ctx context.Context,db bun.IDB,branch,booking,showtime,ticket string)([]*types.TicketWithBookingInfo,error){
 rows:=[]*types.TicketWithBookingInfo{}
 q:=`SELECT t.id,t.booking_id,t.showtime_id,t.seat_id,t.status,t.created_at,t.updated_at,
 b.booking_type,b.total_amount,c.id AS branch_id,c.code AS branch_code,c.name AS branch_name,
 mv.title AS movie_title,to_char(st.start_time AT TIME ZONE 'Asia/Ho_Chi_Minh','YYYY-MM-DD') AS showtime_date,
 to_char(st.start_time AT TIME ZONE 'Asia/Ho_Chi_Minh','HH24:MI') AS showtime_time,
 'Phòng '||r.room_number::text AS room_name,s.row_number AS seat_row,s.seat_number,s.seat_type
 FROM tickets t JOIN bookings b ON b.id=t.booking_id AND b.showtime_id=t.showtime_id
 JOIN cinema_booking_branches x ON x.booking_id=b.id
 JOIN cinema_branches c ON c.id=x.branch_id
 JOIN showtimes st ON st.id=b.showtime_id
 JOIN rooms r ON r.id=st.room_id AND r.branch_id=x.branch_id
 JOIN seats s ON s.id=t.seat_id AND s.room_id=r.id
 JOIN movies mv ON mv.id=st.movie_id
 WHERE x.branch_id=? AND b.status='CONFIRMED'`
 args:=[]any{branch}
 switch{
 case booking!="":q+=" AND b.id=?";args=append(args,booking)
 case showtime!="":q+=" AND b.showtime_id=?";args=append(args,showtime)
 case ticket!="":q+=" AND b.id IN (SELECT seed.booking_id FROM tickets seed JOIN cinema_booking_branches bx ON bx.booking_id=seed.booking_id WHERE seed.id=? AND bx.branch_id=?)";args=append(args,ticket,branch)
 default:return nil,ErrInvalidBookingData
 }
 if err:=db.NewRaw(q+" ORDER BY st.start_time,b.id,s.row_number,s.seat_number,t.id LIMIT 1001",args...).Scan(ctx,&rows);err!=nil{return nil,err}
 if len(rows)>1000{return nil,ErrInvalidBookingData}
 return rows,nil
}
func(s *BookingService) SearchTickets(ctx context.Context,uid,branch,booking,showtime,ticket string)([]*types.TicketWithBookingInfo,error){
 if err:=validateTicketSearch(branch,booking,showtime,ticket);err!=nil{return nil,err}
 var rows []*types.TicketWithBookingInfo
 err:=s.db.RunInTx(ctx,&sql.TxOptions{ReadOnly:true,Isolation:sql.LevelRepeatableRead},func(ctx context.Context,tx bun.Tx)error{
  if err:=authorizeTicketBranch(ctx,tx,uid,branch,false,false);err!=nil{return err}
  if showtime!=""{if err:=authorizeBooking(ctx,tx,uid,branch,"booking_history",true,false);err!=nil{return err}}
  var err error;rows,err=readScopedTickets(ctx,tx,branch,booking,showtime,ticket);return err
 })
 return rows,err
}

