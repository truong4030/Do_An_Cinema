package datastore

import (
	"context"
	"fmt"

	"worker-service/internal/models"

	"github.com/samber/do"
	"github.com/uptrace/bun"
)

type OutboxRepository interface {
	GetPendingEvents(ctx context.Context, limit int) ([]models.OutboxEvent, error)
	GetBookingEventByBookingID(ctx context.Context, bookingID string) (*models.OutboxEvent, error)
	MarkEventAsSent(ctx context.Context, eventID int) error
	MarkEventAsFailed(ctx context.Context, eventID int) error
 RetryPaymentEvent(ctx context.Context,eventID int)error
}

type outboxRepository struct {
	db *bun.DB
}

func EnsureOutboxEventTable(ctx context.Context, db *bun.DB) error {
	_, err := db.NewCreateTable().
		Model((*models.OutboxEvent)(nil)).
		IfNotExists().
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("failed to ensure outbox events table: %w", err)
	}

	return nil
}

func NewOutboxRepository(i *do.Injector) (OutboxRepository, error) {
	db, err := do.Invoke[*bun.DB](i)
	if err != nil {
		return nil, err
	}

	return &outboxRepository{
		db: db,
	}, nil
}

func (r *outboxRepository) GetPendingEvents(ctx context.Context, limit int) ([]models.OutboxEvent, error) {
	events := make([]models.OutboxEvent, 0)

	err:=r.db.NewRaw(`SELECT e.id,e.event_type,e.payload,e.status,e.created_at,e.updated_at
 FROM outbox_events e LEFT JOIN cinema_payment_delivery_retries x ON x.event_id=e.id
 WHERE e.status='PENDING' AND (x.event_id IS NULL OR x.next_attempt_at<=now())
 ORDER BY e.id LIMIT ?`,limit).Scan(ctx,&events)
	if err != nil {
		return nil, fmt.Errorf("failed to query outbox events: %w", err)
	}

	return events, nil
}

func (r *outboxRepository) GetBookingEventByBookingID(ctx context.Context, bookingID string) (*models.OutboxEvent, error) {
	event := new(models.OutboxEvent)
	err := r.db.NewSelect().
		Model(event).
		Where("event_type = ?", models.EventTypeBookingCreated).
		Where("payload::jsonb->>'booking_id' = ?", bookingID).
		Order("id DESC").
		Limit(1).
		Scan(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get booking event: %w", err)
	}

	return event, nil
}

func (r *outboxRepository) MarkEventAsSent(ctx context.Context, eventID int) error {
	_, err := r.db.NewUpdate().
		Model((*models.OutboxEvent)(nil)).
		Set("status = ?", models.OutboxStatusSent).
		SetColumn("updated_at", "NOW()").
		Where("id = ?", eventID).
		Exec(ctx)

	return err
}

func (r *outboxRepository) MarkEventAsFailed(ctx context.Context, eventID int) error {
	_, err := r.db.NewUpdate().
		Model((*models.OutboxEvent)(nil)).
		Set("status = ?", models.OutboxStatusFailed).
		SetColumn("updated_at", "NOW()").
		Where("id = ?", eventID).
		Exec(ctx)

	return err
}

func(r *outboxRepository)RetryPaymentEvent(ctx context.Context,id int)error{
 return r.db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  var state string
  if err:=tx.NewRaw("SELECT status FROM outbox_events WHERE id=? AND event_type='PAYMENT_COMPLETED' FOR UPDATE",id).Scan(ctx,&state);err!=nil{return err}
  if state!="PENDING"{return nil}
  var attempts int
  err:=tx.NewRaw(`INSERT INTO cinema_payment_delivery_retries(event_id,attempts,next_attempt_at) VALUES(?,1,now()+interval '15 seconds')
   ON CONFLICT(event_id) DO UPDATE SET attempts=least(cinema_payment_delivery_retries.attempts+1,5),
   next_attempt_at=now()+least(cinema_payment_delivery_retries.attempts+1,5)*interval '15 seconds'
   RETURNING attempts`,id).Scan(ctx,&attempts)
  if err!=nil{return err}
  if attempts>=5{_,err=tx.ExecContext(ctx,"UPDATE outbox_events SET status='FAILED',updated_at=now() WHERE id=? AND status='PENDING'",id)}
  return err
 })
}
