package services

import (
 "context"
 "database/sql"
 "errors"
 "os"
 "testing"
 "time"

 "github.com/google/uuid"
 "github.com/uptrace/bun"
 "github.com/uptrace/bun/dialect/pgdialect"
 "github.com/uptrace/bun/driver/pgdriver"
)

func TestTicketSearchRequiresBranchAndOneSelector(t *testing.T){
 branch,id,other:=uuid.NewString(),uuid.NewString(),uuid.NewString()
 for _,tc:=range []struct{branch,booking,showtime,ticket string;ok bool}{
  {branch,id,"","",true},{branch,"",id,"",true},{branch,"","",id,true},
  {"",id,"","",false},{branch,"","","",false},{branch,id,other,"",false},
  {branch,"","","not-uuid",false},{"bad",id,"","",false},
 }{
  err:=validateTicketSearch(tc.branch,tc.booking,tc.showtime,tc.ticket)
  if (err==nil)!=tc.ok{t.Fatalf("%+v: %v",tc,err)}
 }
}

// Opt-in only against a disposable migrated DB. Fixtures and role edits are
// rolled back, never use this test on a production DB.
func TestScopedTicketReadsWithDB(t *testing.T){
 dsn:=os.Getenv("BOOKING_TEST_DSN");if dsn==""{t.Skip("BOOKING_TEST_DSN not set; use disposable DB")}
 db:=bun.NewDB(sql.OpenDB(pgdriver.NewConnector(pgdriver.WithDSN(dsn))),pgdialect.New());defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),20*time.Second);defer cancel()
 tx,err:=db.BeginTx(ctx,nil);if err!=nil{t.Fatal(err)};defer tx.Rollback()
 exec:=func(q string,args ...any){t.Helper();if _,err:=tx.ExecContext(ctx,q,args...);err!=nil{t.Fatal(err)}}
 user:=func(role string)string{
  t.Helper();var rid string
  if err:=tx.NewRaw("SELECT id FROM roles WHERE name=?",role).Scan(ctx,&rid);err!=nil{t.Fatal(err)}
  id:=uuid.NewString();exec("INSERT INTO users(id,name,email,password,status,role_id,created_at) VALUES(?,?,?,?, 'ACTIVE',?,now())",id,"Ticket scope fixture",id+"@example.invalid","not-a-real-password",rid);return id
 }
 const hq1="00000000-0000-4000-8000-000000000001"
 const hq2="00000000-0000-4000-8000-000000000002"
 staff,customer,admin:=user("ticket_staff"),user("customer"),user("admin")
 if err=authorizeTicketBranch(ctx,tx,staff,hq1,false,false);!errors.Is(err,ErrBranchAccess){t.Fatalf("unassigned: %v",err)}
 exec("INSERT INTO staff_branch_assignments(user_id,branch_id) VALUES(?,?)",staff,hq1)
 if err=authorizeTicketBranch(ctx,tx,staff,hq1,false,false);err!=nil{t.Fatal(err)}
 if err=authorizeTicketBranch(ctx,tx,staff,hq1,true,false);err!=nil{t.Fatal(err)}
 if err=authorizeTicketBranch(ctx,tx,customer,hq1,false,false);!errors.Is(err,ErrBranchAccess){t.Fatalf("customer: %v",err)}
 if err=authorizeTicketBranch(ctx,tx,admin,hq1,true,false);err!=nil{t.Fatal(err)}
 if err=authorizeTicketBranch(ctx,tx,admin,hq2,false,false);!errors.Is(err,ErrBranchAccess){t.Fatalf("draft branch: %v",err)}
 var mid string
 if err=tx.NewRaw("SELECT id FROM movies WHERE status='SHOWING' LIMIT 1").Scan(ctx,&mid);err!=nil{t.Fatal(err)}
 room,seat,st,bk,pay:=uuid.NewString(),uuid.NewString(),uuid.NewString(),uuid.NewString(),uuid.NewString()
 exec("INSERT INTO rooms(id,room_number,room_type,capacity,status) SELECT ?,coalesce(max(room_number),0)+1,'STANDARD',1,'ACTIVE' FROM rooms WHERE branch_id=?",room,hq1)
 exec("INSERT INTO seats(id,room_id,row_number,seat_number,seat_type,status) VALUES(?,?,'A','1','REGULAR','AVAILABLE')",seat,room)
 exec("INSERT INTO showtimes(id,room_id,movie_id,start_time,end_time,format,base_price,status) VALUES(?,?,?,now()+interval '1 day',now()+interval '1 day 2 hours','2D',60000,'SCHEDULED')",st,room,mid)
 exec("INSERT INTO bookings(id,user_id,showtime_id,original_amount,total_amount,checkout_status,status,booking_type) VALUES(?,?,?,60000,60000,'CONFIRMED','PENDING','OFFLINE')",bk,staff,st)
 exec("INSERT INTO booking_seats(booking_id,seat_id,seat_number,price) VALUES(?,?,'A1',60000)",bk,seat)
 exec("INSERT INTO payments(id,booking_id,amount,payment_date,payment_method,status) VALUES(?,?,60000,now(),'CASH','COMPLETED')",pay,bk)
 var n int
 if err=tx.NewRaw("SELECT cinema_finalize_paid_booking(?)",bk).Scan(ctx,&n);err!=nil||n!=1{t.Fatalf("finalize: %d %v",n,err)}
 rows,err:=readScopedTickets(ctx,tx,hq1,bk,"","")
 if err!=nil||len(rows)!=1{t.Fatalf("booking lookup: %v %v",rows,err)}
 row:=rows[0]
 if row.BranchID!=hq1||row.BranchCode!="HQ001"||row.SeatId!=seat||row.SeatNumber!="1"||row.RoomName==""{t.Fatalf("bad ticket metadata: %+v",row)}
 for _,q:=range [][3]string{{bk,"",""},{"",st,""},{"","",row.Id}}{
  good,e:=readScopedTickets(ctx,tx,hq1,q[0],q[1],q[2]);if e!=nil||len(good)!=1{t.Fatalf("correct branch: %v %v",good,e)}
  bad,e:=readScopedTickets(ctx,tx,hq2,q[0],q[1],q[2]);if e!=nil||len(bad)!=0{t.Fatalf("cross-branch exposure: %v %v",bad,e)}
 }
 exec("DELETE FROM role_permissions WHERE role_id=(SELECT id FROM roles WHERE name='ticket_staff') AND permission_id=(SELECT id FROM permissions WHERE code='ticket_issue')")
 if err=authorizeTicketBranch(ctx,tx,staff,hq1,false,false);err!=nil{t.Fatal("view-only: ",err)}
 if err=authorizeTicketBranch(ctx,tx,staff,hq1,true,false);!errors.Is(err,ErrBranchAccess){t.Fatalf("view-only issue allowed: %v",err)}
 exec("DELETE FROM staff_branch_assignments WHERE user_id=? AND branch_id=?",staff,hq1)
 if err=authorizeTicketBranch(ctx,tx,staff,hq1,false,false);!errors.Is(err,ErrBranchAccess){t.Fatalf("revoked: %v",err)}
}
