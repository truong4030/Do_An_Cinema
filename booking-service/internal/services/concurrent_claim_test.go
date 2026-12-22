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

// Explicitly opt in on a disposable database that has been migrated and seeded.
// No Redis or actual payment is involved. Two independent transactions race
// for the same showtime/seat; the second must fail after the first commits.
func TestConcurrentSeatClaimsWithDB(t *testing.T){
 dsn:=os.Getenv("BOOKING_TEST_DSN")
 if dsn==""{t.Skip("BOOKING_TEST_DSN not set; use disposable DB")}
 db:=bun.NewDB(sql.OpenDB(pgdriver.NewConnector(pgdriver.WithDSN(dsn))),pgdialect.New());defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),20*time.Second);defer cancel()
 rid,sid,stid,b1,b2:=uuid.NewString(),uuid.NewString(),uuid.NewString(),uuid.NewString(),uuid.NewString()
 err:=db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  var uid,mid string
  if err:=tx.NewRaw("SELECT id FROM users WHERE upper(status)='ACTIVE' LIMIT 1").Scan(ctx,&uid);err!=nil{return err}
  if err:=tx.NewRaw("SELECT id FROM movies WHERE status='SHOWING' LIMIT 1").Scan(ctx,&mid);err!=nil{return err}
  if _,err:=tx.ExecContext(ctx,"INSERT INTO rooms(id,room_number,room_type,capacity,status) SELECT ?,coalesce(max(room_number),0)+1,'STANDARD',1,'ACTIVE' FROM rooms WHERE branch_id='00000000-0000-4000-8000-000000000001'",rid);err!=nil{return err}
  if _,err:=tx.ExecContext(ctx,"INSERT INTO seats(id,room_id,row_number,seat_number,seat_type,status) VALUES(?,?,'A','1','REGULAR','AVAILABLE')",sid,rid);err!=nil{return err}
  if _,err:=tx.ExecContext(ctx,"INSERT INTO showtimes(id,room_id,movie_id,start_time,end_time,format,base_price,status) VALUES(?,?,?,now()+interval '1 day',now()+interval '1 day 2 hours','2D',60000,'SCHEDULED')",stid,rid,mid);err!=nil{return err}
  for _,id:=range []string{b1,b2}{if _,err:=tx.ExecContext(ctx,"INSERT INTO bookings(id,user_id,showtime_id,original_amount,total_amount,checkout_status,status,booking_type) VALUES(?,?,?,60000,60000,'CONFIRMED','PENDING','ONLINE')",id,uid,stid);err!=nil{return err}}
  return nil
 });if err!=nil{t.Fatal(err)}
 defer func(){
  cleanup,c:=context.WithTimeout(context.Background(),10*time.Second);defer c()
  if _,err:=db.ExecContext(cleanup,"DELETE FROM bookings WHERE id IN (?,?)",b1,b2);err!=nil{t.Error(err)}
  if _,err:=db.ExecContext(cleanup,"DELETE FROM rooms WHERE id=?",rid);err!=nil{t.Error(err)}
 }()
 tx1,err:=db.BeginTx(ctx,nil);if err!=nil{t.Fatal(err)};defer tx1.Rollback()
 if _,err=tx1.ExecContext(ctx,"INSERT INTO booking_seats(booking_id,seat_id,seat_number,price) VALUES(?,?,'A1',60000)",b1,sid);err!=nil{t.Fatal(err)}
 result:=make(chan error,1)
 go func(){
  tx2,err:=db.BeginTx(ctx,nil);if err!=nil{result<-err;return};defer tx2.Rollback()
  _,err=tx2.ExecContext(ctx,"INSERT INTO booking_seats(booking_id,seat_id,seat_number,price) VALUES(?,?,'A1',60000)",b2,sid)
  if err==nil{err=tx2.Commit()}
  result<-err
 }()
 select{
 case err:=<-result:t.Fatalf("second transaction returned before first committed: %v",err)
 case <-time.After(150*time.Millisecond):
 }
 if err=tx1.Commit();err!=nil{t.Fatal(err)}
 err=<-result
 var pg interface{Field(byte) string}
 if err==nil||!errors.As(err,&pg)||pg.Field('C')!="23505"{t.Fatalf("want duplicate claim SQLSTATE 23505, got %v",err)}
 var n int
 if err=db.NewRaw("SELECT count(*) FROM booking_seats WHERE seat_id=?",sid).Scan(ctx,&n);err!=nil||n!=1{t.Fatalf("claims=%d err=%v",n,err)}
}
