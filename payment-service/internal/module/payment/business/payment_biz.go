package business

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"payment-service/internal/module/payment/entity"
	grpcRepo "payment-service/internal/module/payment/repository/grpc"
	repository "payment-service/internal/module/payment/repository/postgres"
	"payment-service/internal/module/payment/service"
	"payment-service/internal/pkg/pubsub"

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

type paymentBiz struct {
	container         *do.Injector
	db                *bun.DB
	repo              repository.PaymentRepository
	outboxClient      *grpcRepo.OutboxClient
	blockchainService service.BlockchainService
	pubsub            pubsub.PubSub
}

func NewPaymentBiz(i *do.Injector) (PaymentBiz, error) {
	db, err := do.Invoke[*bun.DB](i)
	if err != nil {
		return nil, err
	}

	repo, err := do.Invoke[repository.PaymentRepository](i)
	if err != nil {
		return nil, err
	}

	outboxClient, err := do.Invoke[*grpcRepo.OutboxClient](i)
	if err != nil {
		return nil, err
	}

	pubsubClient, err := do.Invoke[pubsub.PubSub](i)
	if err != nil {
		return nil, err
	}

	blockchainService, err := service.NewBlockchainService()
	if err != nil {
		return nil, err
	}

	return &paymentBiz{
		container:         i,
		db:                db,
		repo:              repo,
		outboxClient:      outboxClient,
		blockchainService: blockchainService,
		pubsub:            pubsubClient,
	}, nil
}

type actorKey struct{}
type Actor struct {
	ID   string
	Role string
}

func WithActor(ctx context.Context, id, role string) context.Context {
	return context.WithValue(ctx, actorKey{}, Actor{id, role})
}

type checkoutBooking struct {
	UserID         string
	BookingType    string
	Status         string
	CheckoutStatus string
	TotalAmount    float64
	DiscountAmount float64
	ConcessionAmount float64
	CreatedAt      time.Time
}

func (b *paymentBiz) loadCheckout(ctx context.Context, db bun.IDB, bookingID string, lock bool) (checkoutBooking, error) {
	var bk checkoutBooking
	query := "SELECT user_id,booking_type,status,checkout_status,total_amount,discount_amount,concession_amount,created_at FROM bookings WHERE id=?"
	if lock {
		query += " FOR UPDATE"
	}
	err := db.NewRaw(query, bookingID).Scan(ctx, &bk)
	if err != nil {
		return bk, err
	}
	actor, ok := ctx.Value(actorKey{}).(Actor)
	if !ok || actor.ID != bk.UserID {
		return bk, fmt.Errorf("booking access denied")
	}
	return bk, nil
}
func (b *paymentBiz) CreatePayment(ctx context.Context, bookingId string, amount float64) (*entity.Payment, error) {
	var payment *entity.Payment
	err := b.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		bk, err := b.loadCheckout(ctx, tx, bookingId, true)
		if err != nil {
			return err
		}
		if bk.Status != "PENDING" || bk.BookingType == "ONLINE" && (bk.CheckoutStatus != "CONFIRMED" && bk.CheckoutStatus != "LEGACY" || time.Since(bk.CreatedAt) >= 5*time.Minute) {
			return fmt.Errorf("checkout not confirmed or booking expired")
		}
		if absFloat(amount-bk.TotalAmount) > 0.01 || bk.TotalAmount <= 0 {
			return fmt.Errorf("invalid payment amount")
		}
		existing := new(entity.Payment)
		err = tx.NewSelect().Model(existing).Where("booking_id=?", bookingId).Scan(ctx)
		if err == nil {
			if absFloat(existing.Amount-bk.TotalAmount) > 0.01 {
				return fmt.Errorf("payment amount mismatch")
			}
			payment = existing
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		payment = &entity.Payment{Id: uuid.NewString(), BookingId: bookingId, Amount: bk.TotalAmount, PaymentDate: time.Now(), Status: entity.PaymentStatusPending, CreatedAt: time.Now()}
		_, err = tx.NewInsert().Model(payment).Exec(ctx)
		return err
	})
	return payment, err
}
func (b *paymentBiz) GetPaymentByBookingId(ctx context.Context, bookingId string) (*entity.Payment, error) {
	if _, err := b.loadCheckout(ctx, b.db, bookingId, false); err != nil {
		return nil, err
	}
	return b.repo.FindByBookingId(ctx, bookingId)
}
func (b *paymentBiz) saveCompletedEvent(ctx context.Context, tx bun.Tx, data map[string]interface{}) error {
	payload, err := json.Marshal(data)
	if err != nil {
		return err
	}
	event := &entity.OutboxEvent{EventType: string(entity.EventTypePaymentCompleted), Payload: string(payload), Status: string(entity.OutboxStatusPending)}
	_, err = tx.NewInsert().Model(event).Exec(ctx)
	return err
}

func (b *paymentBiz) ProcessSePayWebhook(ctx context.Context, webhook *entity.SePayWebhook) error {
	if strings.EqualFold(webhook.TransferType, "out") {
		return fmt.Errorf("ignored outgoing transfer")
	}

	uuidNoHyphens := b.extractUUIDNoHyphens(webhook.Content, webhook.Description)
	if uuidNoHyphens == "" {
		return fmt.Errorf("failed to extract booking UUID from webhook content: %s", webhook.Content)
	}

	transactionId := fmt.Sprintf("%d", webhook.Id)

	payment, err := b.repo.FindByUUIDNoHyphens(ctx, uuidNoHyphens)
	if err != nil || payment == nil {
		return fmt.Errorf("payment not found with UUID (no hyphens) %s", uuidNoHyphens)
	}

	// Check idempotency: if already processed this transaction
	if payment.TransactionId != nil && *payment.TransactionId == transactionId {
		return nil
	}

	if payment.Status == entity.PaymentStatusCompleted {
		return nil
	}
	if payment.Status != entity.PaymentStatusPending {
		return fmt.Errorf("cannot process webhook for payment with status %s", payment.Status)
	}

	if absFloat(webhook.TransferAmount-payment.Amount) > 0.01 {
		return fmt.Errorf("amount mismatch: expected %.2f, got %.2f", payment.Amount, webhook.TransferAmount)
	}

	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin payment confirmation: %w", err)
	}
	defer tx.Rollback()

	var bookingState struct {
		Status string `bun:"status"`
	}
	err = tx.NewSelect().
		TableExpr("bookings").
		Column("status").
		Where("id = ?", payment.BookingId).
		For("UPDATE").
		Scan(ctx, &bookingState)
	if err != nil {
		return fmt.Errorf("failed to lock booking: %w", err)
	}
	if bookingState.Status != "PENDING" {
		return fmt.Errorf("cannot process payment for booking with status %s", bookingState.Status)
	}

	lockedPayment := new(entity.Payment)
	err = tx.NewSelect().
		Model(lockedPayment).
		Where("id = ?", payment.Id).
		For("UPDATE").
		Scan(ctx)
	if err != nil {
		return fmt.Errorf("failed to lock payment: %w", err)
	}
	if lockedPayment.Status == entity.PaymentStatusCompleted {
		return tx.Commit()
	}
	if lockedPayment.Status != entity.PaymentStatusPending {
		return fmt.Errorf("cannot process webhook for payment with status %s", lockedPayment.Status)
	}

	payload, err := webhook.ToPayload()
	if err != nil {
		return fmt.Errorf("failed to marshal webhook payload: %w", err)
	}

	eventData := map[string]interface{}{
		"payment_id":     lockedPayment.Id,
		"booking_id":     lockedPayment.BookingId,
		"amount":         lockedPayment.Amount,
		"status":         entity.PaymentStatusCompleted,
		"payment_method": entity.PaymentMethodBankTransfer,
		"transaction_id": transactionId,
		"timestamp":      time.Now().Unix(),
	}

	fields := map[string]interface{}{
		"transaction_id": transactionId,
		"payload":        payload,
		"status":         entity.PaymentStatusCompleted,
		"payment_method": entity.PaymentMethodBankTransfer,
		"updated_at":     time.Now(),
	}

	if err = b.repo.UpdatePaymentFields(ctx, tx, lockedPayment.Id, fields); err != nil {
		return err
	}
	if err = b.saveCompletedEvent(ctx, tx, eventData); err != nil {
		return err
	}
	return tx.Commit()
}

func (b *paymentBiz) VerifyCryptoPayment(ctx context.Context, req *entity.CryptoVerificationRequest) error {
	bk, err := b.loadCheckout(ctx, b.db, req.BookingId, false)
	if err != nil {
		return err
	}
	if bk.DiscountAmount > 0 || bk.ConcessionAmount > 0 {
		return fmt.Errorf("voucher or concession bookings require VND bank transfer")
	}
	if bk.Status != "PENDING" || absFloat(bk.TotalAmount-req.AmountVnd) > 0.01 {
		return fmt.Errorf("invalid booking or amount")
	}

	if err := b.blockchainService.VerifyTransaction(ctx, req.TxHash, req.FromAddress, req.ToAddress, req.AmountEth); err != nil {
		return fmt.Errorf("blockchain verification failed: %w", err)
	}

	payment, err := b.repo.FindByBookingId(ctx, req.BookingId)
	if err != nil {
		return err
	}

	_ = b.repo.UpdatePaymentFields(ctx, b.db, payment.Id, map[string]interface{}{
		"transaction_id": req.TxHash,
		"payment_method": entity.PaymentMethodCryptoCurrency,
		"status":         entity.PaymentStatusCompleted,
		"updated_at":     time.Now(),
	})

	return b.outboxClient.CreateOutboxEvent(ctx, string(entity.EventTypePaymentCompleted), map[string]interface{}{
		"payment_id":     payment.Id,
		"booking_id":     req.BookingId,
		"amount":         req.AmountVnd,
		"payment_method": entity.PaymentMethodCryptoCurrency,
		"tx_hash":        req.TxHash,
		"status":         entity.PaymentStatusCompleted,
	})
}

func (b *paymentBiz) ConfirmPayment(ctx context.Context, paymentId string, paymentMethod entity.PaymentMethod) error {
 if paymentMethod != entity.PaymentMethodCash && paymentMethod != entity.PaymentMethodBankTransfer {
  return fmt.Errorf("invalid box office payment method")
 }
 initial, err := b.repo.GetById(ctx, paymentId)
 if err != nil { return err }
 return b.db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx) error {
  bk,err:=b.loadCheckout(ctx,tx,initial.BookingId,true)
  if err!=nil{return err}
  actor,_:=ctx.Value(actorKey{}).(Actor)
  if bk.BookingType!="OFFLINE" || (actor.Role!="admin" && actor.Role!="ticket_staff" && actor.Role!="manager_staff"){return fmt.Errorf("manual confirmation is only available at box office")}
  var p entity.Payment
  if err=tx.NewSelect().Model(&p).Where("id=?",paymentId).For("UPDATE").Scan(ctx);err!=nil{return err}
  if p.Status==entity.PaymentStatusCompleted{return nil}
  if bk.Status!="PENDING" || p.Status!=entity.PaymentStatusPending || absFloat(p.Amount-bk.TotalAmount)>0.01{return fmt.Errorf("booking or payment is no longer valid")}
  if err=b.repo.UpdatePaymentFields(ctx,tx,p.Id,map[string]interface{}{"status":entity.PaymentStatusCompleted,"payment_method":paymentMethod,"updated_at":time.Now()});err!=nil{return err}
  return b.saveCompletedEvent(ctx,tx,map[string]interface{}{"payment_id":p.Id,"booking_id":p.BookingId,"amount":p.Amount,"status":entity.PaymentStatusCompleted,"payment_method":paymentMethod,"timestamp":time.Now().Unix()})
 })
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
			if isValidUUIDNoHyphens(candidate) {
				return candidate
			}
		}
	}

	for i := 0; i+32 <= len(text); i++ {
		candidate := text[i : i+32]
		if isValidUUIDNoHyphens(candidate) {
			return candidate
		}
	}

	return ""
}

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
