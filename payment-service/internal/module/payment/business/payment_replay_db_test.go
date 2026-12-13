package business

import (
 "context"
 "database/sql"
 "errors"
 "fmt"
 "os"
 "strings"
 "testing"
 "time"

 "payment-service/internal/module/payment/entity"
 repository "payment-service/internal/module/payment/repository/postgres"
 "github.com/google/uuid"
 "github.com/uptrace/bun"
 "github.com/uptrace/bun/dialect/pgdialect"
 "github.com/uptrace/bun/driver/pgdriver"
)

// Opt in only on a migrated, seeded, disposable DB without live workers.
// The fake provider callback is exercised in-process, not sent to SePay.
func TestPaymentReplayWithDB(t *testing.T){
 dsn:=os.Getenv("PAYMENT_TEST_DSN");if dsn==""{t.Skip("PAYMENT_TEST_DSN not set; use disposable DB")}
 t.Setenv("SEPAY_RECEIVER_ACCOUNT","fixture-receiver")
 db:=bun.NewDB(sql.OpenDB(pgdriver.NewConnector(pgdriver.WithDSN(dsn))),pgdialect.New());defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 rid,s1,s2,stid,b1,b2:=uuid.NewString(),uuid.NewString(),uuid.NewString(),uuid.NewString(),uuid.NewString(),uuid.NewString()
 var uid string
 err:=db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  var mid string
  if err:=tx.NewRaw("SELECT id FROM users WHERE upper(status)='ACTIVE' LIMIT 1").Scan(ctx,&uid);err!=nil{return err}
  if err:=tx.NewRaw("SELECT id FROM movies WHERE status='SHOWING' LIMIT 1").Scan(ctx,&mid);err!=nil{return err}
  if _,err:=tx.ExecContext(ctx,"INSERT INTO rooms(id,room_number,room_type,capacity,status) SELECT ?,coalesce(max(room_number),0)+1,'STANDARD',2,'ACTIVE' FROM rooms WHERE branch_id='00000000-0000-4000-8000-000000000001'",rid);err!=nil{return err}
  if _,err:=tx.ExecContext(ctx,"INSERT INTO seats(id,room_id,row_number,seat_number,seat_type,status) VALUES(?,?,'A','1','REGULAR','AVAILABLE'),(?,?,'A','2','REGULAR','AVAILABLE')",s1,rid,s2,rid);err!=nil{return err}
  if _,err:=tx.ExecContext(ctx,"INSERT INTO showtimes(id,room_id,movie_id,start_time,end_time,format,base_price,status) VALUES(?,?,?,now()+interval '1 day',now()+interval '1 day 2 hours','2D',60000,'SCHEDULED')",stid,rid,mid);err!=nil{return err}
  for i,id:=range []string{b1,b2}{
   if _,err:=tx.ExecContext(ctx,"INSERT INTO bookings(id,user_id,showtime_id,original_amount,total_amount,checkout_status,status,booking_type) VALUES(?,?,?,60000,60000,'CONFIRMED','PENDING','ONLINE')",id,uid,stid);err!=nil{return err}
   if _,err:=tx.ExecContext(ctx,"INSERT INTO booking_seats(booking_id,seat_id,seat_number,price) VALUES(?,?,?,60000)",id,[]string{s1,s2}[i],fmt.Sprintf("A%d",i+1));err!=nil{return err}
  }
  return nil
 });if err!=nil{t.Fatal(err)}
 defer func(){
  c,stop:=context.WithTimeout(context.Background(),10*time.Second);defer stop()
  for _,q:=range []string{"DELETE FROM cinema_payment_reviews WHERE booking_id IN (?,?)","DELETE FROM outbox_events WHERE payload::jsonb->>'booking_id' IN (?,?)","DELETE FROM bookings WHERE id IN (?,?)"}{
   if _,err:=db.ExecContext(c,q,b1,b2);err!=nil{t.Error(err)}
  }
  if _,err:=db.ExecContext(c,"DELETE FROM rooms WHERE id=?",rid);err!=nil{t.Error(err)}
 }()
 biz:=&paymentBiz{db:db,repo:repository.NewPaymentRepository(db)}
 actor:=WithActor(ctx,uid,"customer")
 if _,err:=biz.CreatePayment(WithActor(ctx,uuid.NewString(),"customer"),b1,60000);!errors.Is(err,ErrPaymentAccess){t.Fatalf("owner check: %v",err)}
 if _,err:=biz.CreatePayment(actor,b1,1);!errors.Is(err,ErrPaymentInvalid){t.Fatalf("amount check: %v",err)}
 p,err:=biz.CreatePayment(actor,b1,60000);if err!=nil{t.Fatal(err)}
 again,err:=biz.CreatePayment(actor,b1,60000);if err!=nil||again.Id!=p.Id{t.Fatalf("creation replay: %v %v",again,err)}
 if _,err:=biz.CreatePayment(actor,b2,60000);err!=nil{t.Fatal(err)}
 now:=time.Now().UnixNano()
 callback:=func(id string,ref int64,amount float64)*entity.SePayWebhook{
  return &entity.SePayWebhook{Id:ref,Gateway:"fixture",AccountNumber:"fixture-receiver",TransferType:"in",Content:"QH"+strings.ReplaceAll(id,"-",""),TransferAmount:amount}
 }
 if err:=biz.ProcessSePayWebhook(ctx,callback(b1,now,1));!errors.Is(err,ErrPaymentReview){t.Fatalf("wrong amount: %v",err)}
 if err:=biz.ProcessSePayWebhook(ctx,callback(b1,now,60000));!errors.Is(err,ErrPaymentReview){t.Fatalf("reviewed reference auto-settled: %v",err)}
 for i:=0;i<2;i++{if err:=biz.ProcessSePayWebhook(ctx,callback(b1,now+1,60000));err!=nil{t.Fatal(err)}}
 if err:=biz.ProcessSePayWebhook(ctx,callback(b2,now+1,60000));!errors.Is(err,ErrPaymentReview){t.Fatalf("reference replay on other booking: %v",err)}
 var status string
 var tickets,events int
 if err:=db.NewRaw("SELECT status FROM bookings WHERE id=?",b1).Scan(ctx,&status);err!=nil||status!="CONFIRMED"{t.Fatalf("booking=%s %v",status,err)}
 if err:=db.NewRaw("SELECT count(*) FROM tickets WHERE booking_id=?",b1).Scan(ctx,&tickets);err!=nil||tickets!=1{t.Fatalf("tickets=%d %v",tickets,err)}
 if err:=db.NewRaw("SELECT count(*) FROM outbox_events WHERE event_type='PAYMENT_COMPLETED' AND payload::jsonb->>'booking_id'=?",b1).Scan(ctx,&events);err!=nil||events!=1{t.Fatalf("events=%d %v",events,err)}
 if err:=db.NewRaw("SELECT status FROM bookings WHERE id=?",b2).Scan(ctx,&status);err!=nil||status!="PENDING"{t.Fatalf("second booking=%s %v",status,err)}
}
