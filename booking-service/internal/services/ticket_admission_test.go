package services

import (
 "context"
 "database/sql"
 "os"
 "testing"
 "time"

 "github.com/google/uuid"
 "github.com/uptrace/bun"
 "github.com/uptrace/bun/dialect/pgdialect"
 "github.com/uptrace/bun/driver/pgdriver"
)

func TestAdmissionPolicy(t *testing.T){
 start:=time.Date(2026,12,14,12,0,0,0,time.UTC)
 base:=admissionTicket{TicketStatus:"UNUSED",BookingStatus:"CONFIRMED",Paid:true,ShowtimeStatus:"SCHEDULED",RoomStatus:"ACTIVE",SeatStatus:"AVAILABLE",StartTime:start,EndTime:start.Add(2*time.Hour)}
 for _,tc:=range []struct{name string;at time.Time;mutate func(*admissionTicket);want string}{
  {"before opening",start.Add(-30*time.Minute-time.Second),nil,"TOO_EARLY"},
  {"exact opening",start.Add(-30*time.Minute),nil,"ACCEPTED"},
  {"at start",start,nil,"ACCEPTED"},
  {"during movie",start.Add(time.Hour),func(v *admissionTicket){v.ShowtimeStatus="ONGOING"},"ACCEPTED"},
  {"last instant",base.EndTime.Add(-time.Nanosecond),nil,"ACCEPTED"},
  {"exact end",base.EndTime,nil,"TOO_LATE"},
  {"used",start,func(v *admissionTicket){v.TicketStatus="USED"},"ALREADY_USED"},
  {"unpaid",start,func(v *admissionTicket){v.Paid=false},"UNPAID"},
  {"pending",start,func(v *admissionTicket){v.BookingStatus="PENDING"},"UNPAID"},
  {"cancelled",start,func(v *admissionTicket){v.ShowtimeStatus="CANCELED"},"SHOWTIME_CLOSED"},
  {"inactive room",start,func(v *admissionTicket){v.RoomStatus="INACTIVE"},"SHOWTIME_CLOSED"},
  {"bad seat",start,func(v *admissionTicket){v.SeatStatus="MAINTENANCE"},"INVALID_TICKET"},
 }{
  t.Run(tc.name,func(t *testing.T){v:=base;if tc.mutate!=nil{tc.mutate(&v)};if got:=admissionOutcome(v,tc.at);got!=tc.want{t.Fatalf("got %s want %s",got,tc.want)}})
 }
}
func TestAdmissionSource(t *testing.T){
 for _,s:=range []string{"MANUAL","SCANNER","QR_CAMERA"}{if !validAdmissionSource(s){t.Fatalf("rejected %s",s)}}
 for _,s:=range []string{"","invalid","qr_camera"}{if validAdmissionSource(s){t.Fatalf("accepted %s",s)}}
}

// Opt-in test against a disposable seeded DB with all migrations.
// Fixtures, accepted/rejected attempts and ticket changes roll back.
func TestAdmissionAuditWithDB(t *testing.T){
 dsn:=os.Getenv("BOOKING_TEST_DSN");if dsn==""{t.Skip("BOOKING_TEST_DSN not set; use disposable DB")}
 db:=bun.NewDB(sql.OpenDB(pgdriver.NewConnector(pgdriver.WithDSN(dsn))),pgdialect.New());defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),20*time.Second);defer cancel()
 tx,err:=db.BeginTx(ctx,nil);if err!=nil{t.Fatal(err)};defer tx.Rollback()
 exec:=func(q string,args ...any){t.Helper();if _,e:=tx.ExecContext(ctx,q,args...);e!=nil{t.Fatal(e)}}
 var uid,mid string
 if err=tx.NewRaw("SELECT u.id FROM users u JOIN roles r ON r.id=u.role_id WHERE r.name='admin' AND upper(u.status)='ACTIVE' LIMIT 1").Scan(ctx,&uid);err!=nil{t.Fatal(err)}
 if err=tx.NewRaw("SELECT id FROM movies WHERE status='SHOWING' LIMIT 1").Scan(ctx,&mid);err!=nil{t.Fatal(err)}
 const branch="00000000-0000-4000-8000-000000000001"
 room,seat,st,bk,pay:=uuid.NewString(),uuid.NewString(),uuid.NewString(),uuid.NewString(),uuid.NewString()
 exec("INSERT INTO rooms(id,room_number,room_type,capacity,status) SELECT ?,coalesce(max(room_number),0)+1,'STANDARD',1,'ACTIVE' FROM rooms WHERE branch_id=?",room,branch)
 exec("INSERT INTO seats(id,room_id,row_number,seat_number,seat_type,status) VALUES(?,?,'A','1','REGULAR','AVAILABLE')",seat,room)
 exec("INSERT INTO showtimes(id,room_id,movie_id,start_time,end_time,format,base_price,status) VALUES(?,?,?,now()+interval '10 minutes',now()+interval '130 minutes','2D',60000,'SCHEDULED')",st,room,mid)
 exec("INSERT INTO bookings(id,user_id,showtime_id,original_amount,total_amount,checkout_status,status,booking_type) VALUES(?,?,?,60000,60000,'CONFIRMED','PENDING','OFFLINE')",bk,uid,st)
 exec("INSERT INTO booking_seats(booking_id,seat_id,seat_number,price) VALUES(?,?,'A1',60000)",bk,seat)
 exec("INSERT INTO payments(id,booking_id,amount,payment_date,payment_method,status) VALUES(?,?,60000,now(),'CASH','COMPLETED')",pay,bk)
 var n int
 if err=tx.NewRaw("SELECT cinema_finalize_paid_booking(?)",bk).Scan(ctx,&n);err!=nil||n!=1{t.Fatalf("finalize: %d %v",n,err)}
 var ticket string
 if err=tx.NewRaw("SELECT id FROM tickets WHERE booking_id=?",bk).Scan(ctx,&ticket);err!=nil{t.Fatal(err)}
 for _,want:=range []string{"ACCEPTED","ALREADY_USED"}{
  result,e:=checkTicketAdmission(ctx,tx,uid,branch,ticket,"SCANNER")
  if e!=nil||result.Outcome!=want||result.TicketID!=ticket{t.Fatalf("want %s, got %+v %v",want,result,e)}
 }
 var status string
 if err=tx.NewRaw("SELECT status FROM tickets WHERE id=?",ticket).Scan(ctx,&status);err!=nil||status!="USED"{t.Fatalf("ticket status %s: %v",status,err)}
 if err=tx.NewRaw("SELECT count(*) FROM cinema_ticket_admission_logs WHERE ticket_id=? AND outcome='ACCEPTED'",ticket).Scan(ctx,&n);err!=nil||n!=1{t.Fatalf("accepted logs %d: %v",n,err)}
 if err=tx.NewRaw("SELECT count(*) FROM cinema_ticket_admission_logs WHERE ticket_id=? AND outcome='ALREADY_USED'",ticket).Scan(ctx,&n);err!=nil||n!=1{t.Fatalf("duplicate logs %d: %v",n,err)}
 missing,e:=checkTicketAdmission(ctx,tx,uid,branch,uuid.NewString(),"MANUAL")
 if e!=nil||missing.Outcome!="NOT_FOUND"||missing.TicketID!=""{t.Fatalf("unknown code leaked: %+v %v",missing,e)}
}
