package main

import (
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "net/http/httptest"
 "os"
 "testing"
 "time"

 "github.com/google/uuid"
 "github.com/uptrace/bun"
 "github.com/uptrace/bun/dialect/pgdialect"
 "github.com/uptrace/bun/driver/pgdriver"
)

func TestSalesReadRejectsMalformedID(t *testing.T){
 s:=&server{}
 for _,suffix:=range []string{"/booking","/availability"}{
  for _,path:=range []string{"bad"+suffix,uuid.NewString()+suffix+"?branch_id=bad"}{
   w:=httptest.NewRecorder()
   s.routes().ServeHTTP(w,httptest.NewRequest("GET","/api/v1/cinemas/showtimes/"+path,nil))
   if w.Code!=400{t.Fatalf("got %d: %s",w.Code,w.Body.String())}
  }
 }
}
func TestSaleSeatClassification(t *testing.T){
 scope:=saleScope{ID:"st",BranchID:"branch",RoomID:"room"}
 rows:=[]saleSeat{
  {ID:"free",Status:"AVAILABLE",Price:60000},
  {ID:"held",Status:"AVAILABLE",Price:60000,Held:true},
  {ID:"sold",Status:"AVAILABLE",Price:60000,Held:true,Sold:true},
  {ID:"blocked",Status:"BLOCKED",Price:60000},
  {ID:"invalid",Status:"AVAILABLE",Price:0},
 }
 got:=classifySaleSeats(scope,rows,time.Unix(1,0))
 if got.AvailableCount!=1||len(got.LockedSeatIDs)!=1||got.LockedSeatIDs[0]!="held"||
 len(got.BookedSeatIDs)!=1||got.BookedSeatIDs[0]!="sold"||len(got.UnavailableSeatIDs)!=2{t.Fatalf("%+v",got)}
 raw,err:=json.Marshal(saleDetail{saleScope:scope,Seats:rows,Availability:got})
 if err!=nil{t.Fatal(err)}
 var m map[string]any
 if err=json.Unmarshal(raw,&m);err!=nil{t.Fatal(err)}
 if m["branch_id"]!="branch"||m["id"]!="st"{t.Fatalf("missing top-level attribution: %s",raw)}
 var seats []map[string]any
 sub,_:=json.Marshal(m["seats"]);if err=json.Unmarshal(sub,&seats);err!=nil{t.Fatal(err)}
 for _,seat:=range seats{if _,ok:=seat["held"];ok{t.Fatal("internal flag serialized")};if _,ok:=seat["sold"];ok{t.Fatal("internal flag serialized")}}
}

// Opt-in on disposable migrated DB. Every fixture is rolled back. Tests use
// the same SQL functions as the HTTP handlers, not a mock data source.
func TestSalesReadClaimsWithDB(t *testing.T){
 dsn:=os.Getenv("CINEMA_TEST_DSN")
 if dsn==""{t.Skip("CINEMA_TEST_DSN not set; use disposable DB")}
 db:=bun.NewDB(sql.OpenDB(pgdriver.NewConnector(pgdriver.WithDSN(dsn))),pgdialect.New())
 defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),20*time.Second);defer cancel()
 tx,err:=db.BeginTx(ctx,nil);if err!=nil{t.Fatal(err)};defer tx.Rollback()
 exec:=func(q string,args ...any){t.Helper();if _,err:=tx.ExecContext(ctx,q,args...);err!=nil{t.Fatal(err)}}
 var uid,mid string
 if err:=tx.NewRaw("SELECT id FROM users WHERE upper(status)='ACTIVE' LIMIT 1").Scan(ctx,&uid);err!=nil{t.Fatal(err)}
 if err:=tx.NewRaw("SELECT id FROM movies WHERE status='SHOWING' LIMIT 1").Scan(ctx,&mid);err!=nil{t.Fatal(err)}
 room,seatA,seatB,seatC,st,st2,bk,pay:=uuid.NewString(),uuid.NewString(),uuid.NewString(),uuid.NewString(),uuid.NewString(),uuid.NewString(),uuid.NewString(),uuid.NewString()
 exec("INSERT INTO rooms(id,room_number,room_type,capacity,status) SELECT ?,coalesce(max(room_number),0)+1,'STANDARD',3,'ACTIVE' FROM rooms WHERE branch_id=?",room,legacyID)
 exec("INSERT INTO seats(id,room_id,row_number,seat_number,seat_type,status) VALUES(?,?,'A','1','REGULAR','AVAILABLE'),(?,?,'A','2','VIP','AVAILABLE'),(?,?,'A','3','REGULAR','MAINTENANCE')",seatA,room,seatB,room,seatC,room)
 exec("INSERT INTO showtimes(id,room_id,movie_id,start_time,end_time,format,base_price,status) VALUES(?,?,?,now()+interval '1 day',now()+interval '1 day 2 hours','2D',60000,'SCHEDULED'),(?,?,?,now()+interval '1 day 3 hours',now()+interval '1 day 5 hours','2D',60000,'SCHEDULED')",st,room,mid,st2,room,mid)
 scope,err:=loadSaleScope(ctx,tx,st,legacyID);if err!=nil{t.Fatal(err)}
 if scope.RoomID!=room||scope.BranchID!=legacyID{t.Fatalf("wrong scope %+v",scope)}
 if _,err:=loadSaleScope(ctx,tx,st,"00000000-0000-4000-8000-000000000002");!errors.Is(err,sql.ErrNoRows){t.Fatalf("cross-branch scope returned %v",err)}
 check:=func(s saleScope,held,sold,free int){
  t.Helper()
  rows,err:=loadSaleSeats(ctx,tx,s);if err!=nil{t.Fatal(err)}
  if len(rows)!=3{t.Fatalf("seats=%d",len(rows))}
  if rows[1].ID!=seatB||rows[1].Price!=90000{t.Fatalf("wrong VIP price: %+v",rows)}
  a:=classifySaleSeats(s,rows,time.Now())
  if len(a.LockedSeatIDs)!=held||len(a.BookedSeatIDs)!=sold||a.AvailableCount!=free||len(a.UnavailableSeatIDs)!=1{t.Fatalf("wrong availability: %+v",a)}
 }
 check(scope,0,0,2)
 exec("INSERT INTO bookings(id,user_id,showtime_id,original_amount,total_amount,checkout_status,status,booking_type) VALUES(?,?,?,60000,60000,'CONFIRMED','PENDING','OFFLINE')",bk,uid,st)
 exec("INSERT INTO booking_seats(booking_id,seat_id,seat_number,price) VALUES(?,?,'A1',60000)",bk,seatA)
 check(scope,1,0,1)
 other,err:=loadSaleScope(ctx,tx,st2,legacyID);if err!=nil{t.Fatal(err)}
 check(other,0,0,2)
 exec("INSERT INTO payments(id,booking_id,amount,payment_date,payment_method,status) VALUES(?,?,60000,now(),'CASH','COMPLETED')",pay,bk)
 var n int
 if err:=tx.NewRaw("SELECT cinema_finalize_paid_booking(?)",bk).Scan(ctx,&n);err!=nil{t.Fatal(err)}
 if n!=1{t.Fatalf("tickets=%d",n)}
 check(scope,0,1,1)
 check(other,0,0,2)
 var draft string
 err=tx.NewRaw("SELECT st.id FROM showtimes st JOIN rooms r ON r.id=st.room_id JOIN cinema_branches c ON c.id=r.branch_id WHERE c.status='DRAFT' LIMIT 1").Scan(ctx,&draft)
 if err==nil{
  if _,err=loadSaleScope(ctx,tx,draft,"");!errors.Is(err,sql.ErrNoRows){t.Fatalf("draft showtime exposed: %v",err)}
 }else if !errors.Is(err,sql.ErrNoRows){t.Fatal(err)}
}
