package services

import (
 "context"
 "database/sql"
 "errors"
 "time"

 "github.com/uptrace/bun"
)

// Policy: entry is allowed from 30 minutes before start until end (exclusive).
// The database clock after acquiring the locks is the authority.
const admissionLead=30*time.Minute
type AdmissionResult struct {
 Outcome string `json:"outcome"`
 TicketID string `json:"ticket_id,omitempty"`
 BranchID string `json:"branch_id"`
 MovieTitle string `json:"movie_title,omitempty"`
 RoomNumber int `json:"room_number,omitempty"`
 SeatLabel string `json:"seat_label,omitempty"`
 StartTime *time.Time `json:"start_time,omitempty"`
 EndTime *time.Time `json:"end_time,omitempty"`
 CheckedAt time.Time `json:"checked_at"`
}
type admissionTicket struct{
 ID string
 TicketStatus string
 BookingStatus string
 ShowtimeStatus string
 RoomStatus string
 SeatStatus string
 Paid bool
 MovieTitle string
 RoomNumber int
 SeatLabel string
 StartTime time.Time
 EndTime time.Time
}
func validAdmissionSource(s string)bool{return s=="MANUAL"||s=="QR_CAMERA"||s=="SCANNER"}
func admissionOutcome(t admissionTicket,now time.Time)string{
 if t.TicketStatus=="USED"{return "ALREADY_USED"}
 if t.TicketStatus!="UNUSED"{return "INVALID_TICKET"}
 if t.BookingStatus!="CONFIRMED"||!t.Paid{return "UNPAID"}
 if (t.ShowtimeStatus!="SCHEDULED"&&t.ShowtimeStatus!="ONGOING")||t.RoomStatus!="ACTIVE"||!t.EndTime.After(t.StartTime){return "SHOWTIME_CLOSED"}
 if t.SeatStatus!="AVAILABLE"{return "INVALID_TICKET"}
 if now.Before(t.StartTime.Add(-admissionLead)){return "TOO_EARLY"}
 if !now.Before(t.EndTime){return "TOO_LATE"}
 return "ACCEPTED"
}
func writeAdmission(ctx context.Context,tx bun.Tx,uid,source string,r AdmissionResult)error{
 var id any
 if r.TicketID!=""{id=r.TicketID}
 _,err:=tx.ExecContext(ctx,`INSERT INTO cinema_ticket_admission_logs(branch_id,actor_id,ticket_id,source,outcome,checked_at) VALUES(?,?,?,?,?,?)`,r.BranchID,uid,id,source,r.Outcome,r.CheckedAt)
 return err
}
func checkTicketAdmission(ctx context.Context,tx bun.Tx,uid,branch,ticket,source string)(AdmissionResult,error){
 result:=AdmissionResult{BranchID:branch}
 if err:=authorizeTicketBranch(ctx,tx,uid,branch,true,true);err!=nil{return result,err}
 // Keep the branch active and its identity stable until the decision commits.
 var locked string
 if err:=tx.NewRaw("SELECT id FROM cinema_branches WHERE id=? AND status='ACTIVE' FOR SHARE",branch).Scan(ctx,&locked);err!=nil{
  if errors.Is(err,sql.ErrNoRows){return result,ErrBranchAccess};return result,err
 }
 var t admissionTicket
 // Filter by immutable branch ownership before reading ticket metadata.
 // Payment is immutable after completion under the existing payment guards.
 err:=tx.NewRaw(`SELECT t.id,t.status AS ticket_status,b.status AS booking_status,
 st.status AS showtime_status,r.status AS room_status,s.status AS seat_status,
 mv.title AS movie_title,r.room_number,s.row_number||s.seat_number AS seat_label,
 st.start_time,st.end_time,
 EXISTS(SELECT 1 FROM payments p WHERE p.booking_id=b.id AND p.status='COMPLETED' AND p.amount=b.total_amount) AS paid
 FROM tickets t JOIN bookings b ON b.id=t.booking_id AND b.showtime_id=t.showtime_id
 JOIN cinema_booking_branches x ON x.booking_id=b.id
 JOIN showtimes st ON st.id=b.showtime_id JOIN rooms r ON r.id=st.room_id AND r.branch_id=x.branch_id
 JOIN seats s ON s.id=t.seat_id AND s.room_id=r.id
 JOIN movies mv ON mv.id=st.movie_id
 WHERE t.id=? AND x.branch_id=?
 FOR UPDATE OF b,t FOR SHARE OF st,r,s`,ticket,branch).Scan(ctx,&t)
 if err!=nil&&!errors.Is(err,sql.ErrNoRows){return result,err}
 if e:=tx.NewRaw("SELECT clock_timestamp()").Scan(ctx,&result.CheckedAt);e!=nil{return result,e}
 if errors.Is(err,sql.ErrNoRows){
  result.Outcome="NOT_FOUND"
  return result,writeAdmission(ctx,tx,uid,source,result)
 }
 result.TicketID=t.ID;result.MovieTitle=t.MovieTitle;result.RoomNumber=t.RoomNumber;result.SeatLabel=t.SeatLabel
 result.StartTime=&t.StartTime;result.EndTime=&t.EndTime
 result.Outcome=admissionOutcome(t,result.CheckedAt)
 if result.Outcome=="ACCEPTED"{
  res,e:=tx.ExecContext(ctx,"UPDATE tickets SET status='USED',updated_at=? WHERE id=? AND status='UNUSED'",result.CheckedAt,t.ID)
  if e!=nil{return result,e};n,e:=res.RowsAffected();if e!=nil{return result,e}
  if n!=1{result.Outcome="ALREADY_USED"}
 }
 // An accepted scan and its audit must commit together. Failure rolls back
 // the status update. Rejections are also committed, not returned as tx errors.
 return result,writeAdmission(ctx,tx,uid,source,result)
}
func(s *BookingService)MarkTicketAsUsed(ctx context.Context,uid,branch,ticket,source string)(AdmissionResult,error){
 if !validTicketUUID(branch)||!validTicketUUID(ticket)||!validAdmissionSource(source){return AdmissionResult{},ErrInvalidBookingData}
 var result AdmissionResult
 err:=s.db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  var err error;result,err=checkTicketAdmission(ctx,tx,uid,branch,ticket,source);return err
 })
 if err!=nil{return AdmissionResult{},err};return result,nil
}
