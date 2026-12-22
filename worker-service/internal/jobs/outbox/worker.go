package outbox

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"worker-service/internal/datastore"
	"worker-service/internal/grpc"
	"worker-service/internal/models"
	"worker-service/internal/pkg/logger"
	"worker-service/internal/pkg/pubsub"

	"github.com/redis/go-redis/v9"
	"github.com/samber/do"
 "github.com/uptrace/bun"
)

type Worker struct {
 db *bun.DB
	logger        logger.Logger
	pubsub        pubsub.PubSub
	redisClient   redis.UniversalClient
	bookingClient *grpc.BookingClient
	userClient    *grpc.UserClient
	movieClient   *grpc.MovieClient
	outboxRepo    datastore.OutboxRepository
}

func NewWorker(ctn *do.Injector) (*Worker, error) {
 db,err:=do.Invoke[*bun.DB](ctn);if err!=nil{return nil,err}
	log, err := do.Invoke[logger.Logger](ctn)
	if err != nil {
		return nil, err
	}

	pubsub, err := do.Invoke[pubsub.PubSub](ctn)
	if err != nil {
		return nil, err
	}

	redisClient, err := do.InvokeNamed[redis.UniversalClient](ctn, "redis-db")
	if err != nil {
		return nil, err
	}

	outboxRepo, err := do.Invoke[datastore.OutboxRepository](ctn)
	if err != nil {
		return nil, fmt.Errorf("failed to get outbox repository: %w", err)
	}

	bookingClient, err := grpc.NewBookingClient()
	if err != nil {
		return nil, fmt.Errorf("failed to create booking client: %w", err)
	}

	userClient, err := grpc.NewUserClient()
	if err != nil {
		return nil, fmt.Errorf("failed to create user client: %w", err)
	}

	movieClient, err := grpc.NewMovieClient()
	if err != nil {
		return nil, fmt.Errorf("failed to create movie client: %w", err)
	}

	return &Worker{
 db:db,
		logger:        log,
		pubsub:        pubsub,
		redisClient:   redisClient,
		outboxRepo:    outboxRepo,
		bookingClient: bookingClient,
		userClient:    userClient,
		movieClient:   movieClient,
	}, nil
}

func (w *Worker) Start(ctx context.Context) error {
	w.logger.Info("Starting outbox worker...")

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			w.logger.Info("Outbox worker stopped")
			return ctx.Err()
		case <-ticker.C:
			if err := w.processEvents(ctx); err != nil {
				w.logger.Error("Failed to process outbox events: %v", err)
			}
		}
	}
}

func (w *Worker) processEvents(ctx context.Context) error {
	events, err := w.outboxRepo.GetPendingEvents(ctx, 100)
	if err != nil {
		return err
	}

	if len(events) == 0 {
		return nil
	}

	w.logger.Debug("Processing %d outbox events", len(events))

	for _, event := range events {
		if err = w.processEvent(ctx, event); err != nil {
            w.logger.Error("Outbox event %d failed: %v",event.ID,err)
            if event.EventType==models.EventTypePaymentCompleted{err=w.outboxRepo.RetryPaymentEvent(ctx,event.ID)}else{err=w.markEventAsFailed(ctx,event.ID,err)}
			if err != nil {
				return err
			}
			continue
		}

		if err = w.markEventAsSent(ctx, event.ID); err != nil {
			w.logger.Error("Failed to mark event %d as sent: %v", event.ID, err)
		}
	}

	return nil
}

func (w *Worker) processEvent(ctx context.Context, event models.OutboxEvent) error {
	w.logger.Debug("Processing event: %s id=%d", event.EventType,event.ID)

	switch event.EventType {
	case models.EventTypeBookingCreated:
		return w.handleBookingCreated(ctx, event)
	case models.EventTypePaymentCompleted:
		return w.handlePaymentCompleted(ctx, event)
	default:
		w.logger.Warn("Unknown event type: %s", event.EventType)
		return nil
	}
}

type eventBooking struct{
 ID,UserID,ShowtimeID,BranchID,BranchName,Status string
 TotalAmount float64
 CreatedAt,EndTime time.Time
 SeatIDs []string `bun:"-"`
}
func(w *Worker)readEventBooking(ctx context.Context,id string)(eventBooking,error){
 var b eventBooking
 err:=w.db.NewRaw(`SELECT b.id,b.user_id,b.showtime_id,b.status,b.total_amount,b.created_at,st.end_time,x.branch_id,c.name AS branch_name
 FROM bookings b JOIN cinema_booking_branches x ON x.booking_id=b.id JOIN cinema_branches c ON c.id=x.branch_id
 JOIN showtimes st ON st.id=b.showtime_id WHERE b.id=?`,id).Scan(ctx,&b)
 if err!=nil{return b,err}
 err=w.db.NewRaw("SELECT seat_id FROM booking_seats WHERE booking_id=? ORDER BY seat_id",id).Scan(ctx,&b.SeatIDs)
 return b,err
}
func(w *Worker)cacheBookingSeats(ctx context.Context,b eventBooking)error{
 deadline:=b.CreatedAt.Add(5*time.Minute)
 if b.Status=="CONFIRMED"{deadline=b.EndTime}else if b.Status!="PENDING"{return nil}
 ttl:=time.Until(deadline);if ttl<=0{return nil}
 for _,id:=range b.SeatIDs{
  key:=fmt.Sprintf("seat_lock:%s:%s",b.ShowtimeID,id)
  // DB owns the claim; the legacy key format is retained for the seat map.
  if err:=w.redisClient.Set(ctx,key,b.ID,ttl).Err();err!=nil{return err}
 }
 return nil
}
func(w *Worker)handleBookingCreated(ctx context.Context,event models.OutboxEvent)error{
 var data models.BookingEventData
 if err:=json.Unmarshal([]byte(event.Payload),&data);err!=nil{return err}
 b,err:=w.readEventBooking(ctx,data.BookingId);if err!=nil{return err}
 return w.cacheBookingSeats(ctx,b)
}

func(w *Worker)handlePaymentCompleted(ctx context.Context,event models.OutboxEvent)error{
 var data struct{PaymentID string `json:"payment_id"`;BookingID string `json:"booking_id"`;BranchID string `json:"branch_id"`;Amount float64 `json:"amount"`}
 if err:=json.Unmarshal([]byte(event.Payload),&data);err!=nil{return err}
 if data.PaymentID==""||data.BookingID==""{return fmt.Errorf("Missing payment or booking ID")}
 b,err:=w.readEventBooking(ctx,data.BookingID);if err!=nil{return err}
 if data.BranchID!=""&&data.BranchID!=b.BranchID{return fmt.Errorf("Payment event branch mismatch")}
 var paid bool
 if err=w.db.NewRaw("SELECT EXISTS(SELECT 1 FROM payments WHERE id=? AND booking_id=? AND status='COMPLETED' AND amount=? AND amount=?)",data.PaymentID,b.ID,b.TotalAmount,data.Amount).Scan(ctx,&paid);err!=nil{return err}
 if !paid||len(b.SeatIDs)==0{return fmt.Errorf("Payment or seat snapshot mismatch")}
 // New payment transactions already finalized the booking. These RPCs
 // also safely recover older pending paid events without issuing duplicates.
 resp,err:=w.bookingClient.UpdateBookingStatusWithResponse(ctx,b.ID,"CONFIRMED");if err!=nil{return err}
 if resp.UserId!=b.UserID{return fmt.Errorf("Booking user mismatch")}
 ticketResp,err:=w.bookingClient.CreateTicketsWithDetails(ctx,b.ID,b.SeatIDs);if err!=nil{return err}
 b.Status="CONFIRMED"
 if err=w.cacheBookingSeats(ctx,b);err!=nil{w.logger.Error("Failed to cache paid seats: %v",err)}
 email,err:=w.userClient.GetUserEmailById(ctx,b.UserID);if err!=nil{return err}
 notification:=map[string]interface{}{"user_id":b.UserID,"booking_id":b.ID,"payment_id":data.PaymentID,"branch_id":b.BranchID,"branch_name":b.BranchName,"amount":b.TotalAmount,"status":"COMPLETED","timestamp":time.Now().Unix(),"title":"Payment Successful","message":fmt.Sprintf("Booking %s has been confirmed at %s.",b.ID,b.BranchName)}
 emailData:=map[string]interface{}{"user_id":b.UserID,"user_email":email,"to":email,"booking_id":b.ID,"branch_id":b.BranchID,"branch_name":b.BranchName}
 if ticketResp!=nil&&ticketResp.BookingDetails!=nil{
  details:=ticketResp.BookingDetails
  seats:=make([]map[string]interface{},0,len(details.Seats))
  for _,seat:=range details.Seats{seats=append(seats,map[string]interface{}{"seat_row":seat.SeatRow,"seat_number":seat.SeatNumber,"seat_type":seat.SeatType})}
  emailData["seats"]=seats
  if details.Showtime!=nil{emailData["showtime"]=map[string]interface{}{"showtime_id":details.Showtime.ShowtimeId,"start_time":details.Showtime.StartTime,"movie_name":details.Showtime.MovieName,"room_name":details.Showtime.RoomName}}
 }
 if err=w.pubsub.Publish(ctx,&pubsub.Message{Topic:"booking_success",Data:emailData});err!=nil{return err}
 return w.pubsub.Publish(ctx,&pubsub.Message{Topic:fmt.Sprintf("booking_%s",b.UserID),Data:notification})
}

func (w *Worker) markEventAsSent(ctx context.Context, eventID int) error {
	return w.outboxRepo.MarkEventAsSent(ctx, eventID)
}

func (w *Worker) markEventAsFailed(ctx context.Context, eventID int, _ error) error {
	return w.outboxRepo.MarkEventAsFailed(ctx, eventID)
}
