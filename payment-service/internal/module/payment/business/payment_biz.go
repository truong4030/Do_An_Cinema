package business

import (
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "fmt"
 "math"
 "os"
 "strings"
 "time"

 "payment-service/internal/module/payment/entity"
 repository "payment-service/internal/module/payment/repository/postgres"

 "github.com/google/uuid"
 "github.com/samber/do"
 "github.com/uptrace/bun"
)

type PaymentBiz interface {
 CreatePayment(ctx context.Context, bookingId string, amount float64) (*entity.Payment, error)
 GetPaymentByBookingId(ctx context.Context, bookingId string) (*entity.Payment, error)
 ProcessSePayWebhook(ctx context.Context, webhook *entity.SePayWebhook) error
 VerifyCryptoPayment(ctx context.Context, req *entity.CryptoVerificationRequest) error
 ConfirmPayment(ctx context.Context, paymentId string, paymentMethod entity.PaymentMethod) error
}

var (
 ErrPaymentAccess = errors.New("Không có quyền thanh toán tại chi nhánh này")
 ErrPaymentInvalid = errors.New("Đơn hoặc số tiền thanh toán không hợp lệ")
 ErrPaymentReview = errors.New("Giao dịch cần đối soát thủ công")
 ErrCryptoDisabled = errors.New("Tạm dừng thanh toán crypto; vui lòng chọn VND")
 ErrPaymentConfig = errors.New("Chưa cấu hình tài khoản nhận chuyển khoản")
)

type paymentBiz struct {
 db *bun.DB
 repo repository.PaymentRepository
}

func NewPaymentBiz(i *do.Injector) (PaymentBiz,error){
 db,err:=do.Invoke[*bun.DB](i);if err!=nil{return nil,err}
 repo,err:=do.Invoke[repository.PaymentRepository](i);if err!=nil{return nil,err}
 return &paymentBiz{db:db,repo:repo},nil
}

type actorKey struct{}
type Actor struct{ ID,Role string }
func WithActor(ctx context.Context,id,role string)context.Context{
 return context.WithValue(ctx,actorKey{},Actor{id,role})
}
type checkoutBooking struct {
 UserID string
 BookingType string
 Status string
 CheckoutStatus string
 TotalAmount float64
 BranchID string
 BranchName string
 BranchCode string
}
func readCheckout(ctx context.Context,db bun.IDB,bookingID string,lock bool)(checkoutBooking,error){
 var bk checkoutBooking
 q:=`SELECT b.user_id,b.booking_type,b.status,b.checkout_status,b.total_amount,x.branch_id,c.name AS branch_name,c.code AS branch_code
 FROM bookings b JOIN cinema_booking_branches x ON x.booking_id=b.id JOIN cinema_branches c ON c.id=x.branch_id WHERE b.id=?`
 if lock{q+=" FOR UPDATE OF b"}
 err:=db.NewRaw(q,bookingID).Scan(ctx,&bk);return bk,err
}
func authorizeCheckout(ctx context.Context,db bun.IDB,bk checkoutBooking,lock bool)error{
 actor,ok:=ctx.Value(actorKey{}).(Actor)
 if !ok||actor.ID==""||actor.ID!=bk.UserID{return ErrPaymentAccess}
 var role string
 err:=db.NewRaw("SELECT r.name FROM users u JOIN roles r ON r.id=u.role_id WHERE u.id=? AND upper(u.status)='ACTIVE'",actor.ID).Scan(ctx,&role)
 if errors.Is(err,sql.ErrNoRows){return ErrPaymentAccess};if err!=nil{return err}
 if bk.BookingType!="OFFLINE"{return nil}
 if role=="admin"{return nil}
 if role!="manager_staff"&&role!="ticket_staff"{return ErrPaymentAccess}
 var permitted bool
 if err=db.NewRaw("SELECT EXISTS(SELECT 1 FROM users u JOIN role_permissions rp ON rp.role_id=u.role_id JOIN permissions p ON p.id=rp.permission_id WHERE u.id=? AND p.code='ticket_issue')",actor.ID).Scan(ctx,&permitted);err!=nil{return err}
 if !permitted{return ErrPaymentAccess}
 if lock{
  if err=db.NewRaw("SELECT EXISTS(SELECT 1 FROM users u JOIN role_permissions rp ON rp.role_id=u.role_id JOIN permissions p ON p.id=rp.permission_id WHERE u.id=? AND p.code='payment_process')",actor.ID).Scan(ctx,&permitted);err!=nil{return err}
  if !permitted{return ErrPaymentAccess}
 }
 q:="SELECT user_id FROM staff_branch_assignments WHERE user_id=? AND branch_id=?"
 if lock{q+=" FOR SHARE"}
 var uid string
 err=db.NewRaw(q,actor.ID,bk.BranchID).Scan(ctx,&uid)
 if errors.Is(err,sql.ErrNoRows){return ErrPaymentAccess};return err
}
func validAmount(amount,expected float64)bool{
 return !math.IsNaN(amount)&&!math.IsInf(amount,0)&&!math.IsNaN(expected)&&!math.IsInf(expected,0)&&amount>0&&expected>0&&math.Abs(amount-expected)<0.005
}
func setBranch(p *entity.Payment,b checkoutBooking){
 p.BranchID=b.BranchID;p.BranchName=b.BranchName;p.BranchCode=b.BranchCode
 p.Payload=nil // provider payload is for internal reconciliation only
}
func assertPayable(ctx context.Context,tx bun.Tx,bookingID string)error{
 var branch string
 return tx.NewRaw("SELECT cinema_assert_payable(?)",bookingID).Scan(ctx,&branch)
}
func isIntegrityError(err error)bool{
 // Bun pgdriver.Error exposes the PostgreSQL error field C (SQLSTATE).
 var pg interface{Field(byte) string}
 if errors.As(err,&pg){switch pg.Field('C'){case "23514","23505","P0002":return true}}
 return false
}
func paymentError(err error)error{
 if isIntegrityError(err){return fmt.Errorf("%w: %s",ErrPaymentInvalid,err.Error())}
 return err
}

func(b *paymentBiz)CreatePayment(ctx context.Context,bookingID string,amount float64)(*entity.Payment,error){
 var p *entity.Payment
 err:=b.db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  bk,err:=readCheckout(ctx,tx,bookingID,true);if err!=nil{return err}
  if err=authorizeCheckout(ctx,tx,bk,true);err!=nil{return err}
  if !validAmount(amount,bk.TotalAmount){return ErrPaymentInvalid}
  existing:=new(entity.Payment)
  err=tx.NewSelect().Model(existing).Where("booking_id=?",bookingID).For("UPDATE").Scan(ctx)
  if err==nil{
   if !validAmount(existing.Amount,bk.TotalAmount){return ErrPaymentInvalid}
   if existing.Status==entity.PaymentStatusCompleted{p=existing;setBranch(p,bk);return nil}
   if existing.Status!=entity.PaymentStatusPending{return ErrPaymentInvalid}
   if err=assertPayable(ctx,tx,bookingID);err!=nil{return err}
   p=existing;setBranch(p,bk);return nil
  }
  if !errors.Is(err,sql.ErrNoRows){return err}
  if err=assertPayable(ctx,tx,bookingID);err!=nil{return err}
  p=&entity.Payment{Id:uuid.NewString(),BookingId:bookingID,Amount:bk.TotalAmount,PaymentDate:time.Now(),Status:entity.PaymentStatusPending,CreatedAt:time.Now()}
  if _,err=tx.NewInsert().Model(p).Exec(ctx);err!=nil{return err}
  setBranch(p,bk);return nil
 })
 if err!=nil{return nil,paymentError(err)}
 return p,nil
}
func(b *paymentBiz)GetPaymentByBookingId(ctx context.Context,bookingID string)(*entity.Payment,error){
 bk,err:=readCheckout(ctx,b.db,bookingID,false);if err!=nil{return nil,err}
 if err=authorizeCheckout(ctx,b.db,bk,false);err!=nil{return nil,err}
 p,err:=b.repo.FindByBookingId(ctx,bookingID);if err!=nil{return nil,err}
 setBranch(p,bk);return p,nil
}

// Payment, booking confirmation, tickets and event are committed together.
// The worker is responsible for notification delivery, not financial truth.
func(b *paymentBiz)complete(ctx context.Context,tx bun.Tx,p *entity.Payment,bk checkoutBooking,method entity.PaymentMethod,reference,payload *string)error{
 if p.Status!=entity.PaymentStatusPending||!validAmount(p.Amount,bk.TotalAmount){return ErrPaymentInvalid}
 if err:=assertPayable(ctx,tx,p.BookingId);err!=nil{return err}
 fields:=map[string]interface{}{"status":entity.PaymentStatusCompleted,"payment_method":method,"updated_at":time.Now()}
 if reference!=nil{fields["transaction_id"]=*reference}
 if payload!=nil{fields["payload"]=*payload}
 if err:=b.repo.UpdatePaymentFields(ctx,tx,p.Id,fields);err!=nil{return err}
 var issued int
 if err:=tx.NewRaw("SELECT cinema_finalize_paid_booking(?)",p.BookingId).Scan(ctx,&issued);err!=nil{return err}
 data:=map[string]interface{}{"payment_id":p.Id,"booking_id":p.BookingId,"branch_id":bk.BranchID,"branch_name":bk.BranchName,"amount":p.Amount,"status":entity.PaymentStatusCompleted,"payment_method":method,"timestamp":time.Now().Unix()}
 if reference!=nil{data["transaction_id"]=*reference}
 raw,err:=json.Marshal(data);if err!=nil{return err}
 event:=&entity.OutboxEvent{EventType:string(entity.EventTypePaymentCompleted),Payload:string(raw),Status:string(entity.OutboxStatusPending)}
 _,err=tx.NewInsert().Model(event).Exec(ctx);return err
}
func(b *paymentBiz)recordReview(ctx context.Context,reference,bookingID string,amount float64,reason string)error{
 _,err:=b.db.ExecContext(ctx,"INSERT INTO cinema_payment_reviews(transaction_id,booking_id,amount,reason) VALUES(?,(SELECT id FROM bookings WHERE id=?),?,?) ON CONFLICT(transaction_id) DO NOTHING",reference,bookingID,amount,reason)
 if err!=nil{return err}
 return ErrPaymentReview
}
func(b *paymentBiz)ProcessSePayWebhook(ctx context.Context,w *entity.SePayWebhook)error{
 if w==nil||w.Id<=0||!strings.EqualFold(strings.TrimSpace(w.TransferType),"in")||!validAmount(w.TransferAmount,w.TransferAmount){return ErrPaymentInvalid}
 // Do not settle incoming money against an unconfigured receiving account.
 account:=strings.TrimSpace(os.Getenv("SEPAY_RECEIVER_ACCOUNT"))
 if account==""{return ErrPaymentConfig}
 if strings.TrimSpace(w.AccountNumber)!=account{return ErrPaymentInvalid}
 reference:=fmt.Sprintf("%d",w.Id)
 bookingRef:=b.extractUUIDNoHyphens(w.Content,w.Description)
 if bookingRef==""{return b.recordReview(ctx,reference,"",w.TransferAmount,"MISSING_BOOKING_REFERENCE")}
 payment,err:=b.repo.FindByUUIDNoHyphens(ctx,bookingRef)
 if err!=nil||payment==nil{
  // Distinguish missing records from temporary database failure.
  var id string
  lookup:=b.db.NewRaw("SELECT id FROM bookings WHERE REPLACE(UPPER(id),'-','')=UPPER(?)",bookingRef).Scan(ctx,&id)
  if lookup!=nil&&!errors.Is(lookup,sql.ErrNoRows){return lookup}
  if lookup==nil{
   var exists bool
   if e:=b.db.NewRaw("SELECT EXISTS(SELECT 1 FROM payments WHERE booking_id=?)",id).Scan(ctx,&exists);e!=nil{return e}
   if exists{if err!=nil{return err};return fmt.Errorf("payment lookup failed")}
  }
  return b.recordReview(ctx,reference,id,w.TransferAmount,"PAYMENT_NOT_FOUND")
 }
 err=b.db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  bk,err:=readCheckout(ctx,tx,payment.BookingId,true);if err!=nil{return err}
  p:=new(entity.Payment)
  if err=tx.NewSelect().Model(p).Where("id=?",payment.Id).For("UPDATE").Scan(ctx);err!=nil{return err}
  if p.Status==entity.PaymentStatusCompleted{
   if p.PaymentMethod==entity.PaymentMethodBankTransfer&&p.TransactionId!=nil&&*p.TransactionId==reference&&validAmount(w.TransferAmount,p.Amount){return nil}
   return ErrPaymentReview
  }
  var reviewed bool
  if err=tx.NewRaw("SELECT EXISTS(SELECT 1 FROM cinema_payment_reviews WHERE transaction_id=?)",reference).Scan(ctx,&reviewed);err!=nil{return err}
  if reviewed{return ErrPaymentReview}
  if !validAmount(w.TransferAmount,p.Amount){return ErrPaymentReview}
  if p.Status!=entity.PaymentStatusPending{return ErrPaymentReview}
  payload,err:=w.ToPayload();if err!=nil{return err}
  return b.complete(ctx,tx,p,bk,entity.PaymentMethodBankTransfer,&reference,&payload)
 })
 if errors.Is(err,ErrPaymentReview)||errors.Is(err,ErrPaymentInvalid)||isIntegrityError(err){
  return b.recordReview(ctx,reference,payment.BookingId,w.TransferAmount,"AMOUNT_STATE_REFERENCE_OR_TICKET_CONFLICT")
 }
 return err
}
func(b *paymentBiz)VerifyCryptoPayment(_ context.Context,_ *entity.CryptoVerificationRequest)error{
 // No server-bound quote, recipient, chain and booking reference contract yet.
 return ErrCryptoDisabled
}
func(b *paymentBiz)ConfirmPayment(ctx context.Context,paymentID string,method entity.PaymentMethod)error{
 if method!=entity.PaymentMethodCash&&method!=entity.PaymentMethodBankTransfer{return ErrPaymentInvalid}
 initial,err:=b.repo.GetById(ctx,paymentID);if err!=nil{return err}
 err=b.db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  bk,err:=readCheckout(ctx,tx,initial.BookingId,true);if err!=nil{return err}
  if bk.BookingType!="OFFLINE"{return ErrPaymentAccess}
  if err=authorizeCheckout(ctx,tx,bk,true);err!=nil{return err}
  p:=new(entity.Payment)
  if err=tx.NewSelect().Model(p).Where("id=?",paymentID).For("UPDATE").Scan(ctx);err!=nil{return err}
  if p.Status==entity.PaymentStatusCompleted{
   if p.PaymentMethod==method{return nil}
   return ErrPaymentInvalid
  }
  return b.complete(ctx,tx,p,bk,method,nil,nil)
 })
 return paymentError(err)
}

// extractUUIDNoHyphens extracts 32-character UUID without hyphens from content or description
// Expected formats:
// - "QH" + 32 hexadecimal characters (UUID without hyphens)
// - Example: "QHFFBEF88798BE46D9917B5D41747F0DC1"
func (b *paymentBiz) extractUUIDNoHyphens(content, description string) string {
	// Try content first
	if uuid := extractUUIDFromText(content); uuid != "" {
		return uuid
	}

	if uuid := extractUUIDFromText(description); uuid != "" {
		return uuid
	}

	return ""
}

// extractUUIDFromText extracts 32-char UUID without hyphens from a single text field
func extractUUIDFromText(text string) string {
	text = strings.ToUpper(text)

	for i := 0; i+34 <= len(text); i++ {
		if text[i:i+2] == "QH" {
			candidate := text[i+2 : i+34]
			if isValidUUIDNoHyphens(candidate) && (i+34==len(text) || !isHexByte(text[i+34])) {
				return candidate
			}
		}
	}

	// Legacy exact reference only; do not accept unrelated substrings.
	candidate := strings.TrimSpace(text)
	if isValidUUIDNoHyphens(candidate) {return candidate}

	return ""
}

func isHexByte(c byte)bool{return (c>='0'&&c<='9')||(c>='A'&&c<='F')||(c>='a'&&c<='f')}

// isValidUUIDNoHyphens checks if string is 32 hexadecimal characters (UUID without hyphens)
func isValidUUIDNoHyphens(s string) bool {
	if len(s) != 32 {
		return false
	}

	for _, c := range s {
		if !((c >= 'A' && c <= 'F') || (c >= 'a' && c <= 'f') || (c >= '0' && c <= '9')) {
			return false
		}
	}

	return true
}

func absFloat(value float64) float64 {
	if value < 0 {
		return -value
	}
	return value
}
