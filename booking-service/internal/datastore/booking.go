package datastore

import (
	"context"
	"fmt"
	"time"

	"booking-service/internal/models"

	"github.com/uptrace/bun"
)

func CreateBookingTable(ctx context.Context, db *bun.DB) error {
	_, err := db.NewCreateTable().
		Model((*models.Booking)(nil)).
		IfNotExists().
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("failed to create booking table: %w", err)
	}

	return nil
}

// Online history belongs to its customer. Counter history follows the
// current assignment even after a seller has been transferred.
const visibleHistory = `(b.booking_type <> 'OFFLINE' OR (cinema_can(b.user_id,'booking_history') AND EXISTS(
 SELECT 1 FROM cinema_booking_branches x JOIN users u ON u.id=b.user_id JOIN roles r ON r.id=u.role_id
 WHERE x.booking_id=b.id AND (r.name='admin' OR EXISTS(
 SELECT 1 FROM cinema_staff_scope a WHERE a.user_id=u.id AND a.branch_id=x.branch_id)))))`

func GetBookingsByUserId(ctx context.Context, db *bun.DB, userId string, limit, offset int) ([]*models.Booking, error) {
	bookings := make([]*models.Booking, 0)

	err := db.NewSelect().
		Model(&bookings).
		Where("user_id = ?", userId).Where(visibleHistory).
		Where("status IN (?, ?, ?)", models.BookingStatusPending, models.BookingStatusConfirmed, models.BookingStatusCancelled).
		Order("created_at DESC").
		Limit(limit).
		Offset(offset).
		Scan(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get bookings by user id: %w", err)
	}

	return bookings, nil
}

func GetBookingsByUserIdAndStatus(ctx context.Context, db *bun.DB, userId string, status models.BookingStatus, limit, offset int) ([]*models.Booking, error) {
	bookings := make([]*models.Booking, 0)

	err := db.NewSelect().
		Model(&bookings).
		Where("user_id = ?", userId).Where(visibleHistory).
		Where("status = ?", status).
		Order("created_at DESC").
		Limit(limit).
		Offset(offset).
		Scan(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get bookings by user id and status: %w", err)
	}

	return bookings, nil
}

func GetTotalBookingsByUserId(ctx context.Context,db *bun.DB,userID string)(int,error){
 return db.NewSelect().Model((*models.Booking)(nil)).Where("user_id=?",userID).Where(visibleHistory).Where("status IN ('PENDING','CONFIRMED','CANCELLED')").Count(ctx)
}

func GetTotalBookingsByUserIdAndStatus(ctx context.Context, db *bun.DB, userId string, status models.BookingStatus) (int, error) {
	count, err := db.NewSelect().
		Model((*models.Booking)(nil)).
		Where("user_id = ?", userId).Where(visibleHistory).
		Where("status = ?", status).
		Count(ctx)
	if err != nil {
		return 0, fmt.Errorf("failed to get total bookings count by status: %w", err)
	}

	return count, nil
}

func GetBookingById(ctx context.Context, db *bun.DB, id string) (*models.Booking, error) {
	booking := new(models.Booking)

	err := db.NewSelect().
		Model(booking).
		Where("id = ?", id).
		Scan(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get booking by id: %w", err)
	}

	return booking, nil
}

func GetBookingByIdWithTickets(ctx context.Context, db bun.IDB, id string) (*models.Booking, error) {
	booking := new(models.Booking)

	err := db.NewSelect().
		Model(booking).
		Relation("Ticket").
		Where("id = ?", id).
		Scan(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get booking with tickets: %w", err)
	}

	return booking, nil
}

func GetBookingsByIds(ctx context.Context, db bun.IDB, ids []string) ([]*models.Booking, error) {
	if len(ids) == 0 {
		return []*models.Booking{}, nil
	}

	bookings := make([]*models.Booking, 0)

	err := db.NewSelect().
		Model(&bookings).
		Where("id IN (?)", bun.In(ids)).
		Scan(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get bookings by ids: %w", err)
	}

	return bookings, nil
}

func CreateBooking(ctx context.Context, db bun.IDB, booking *models.Booking) error {
	_, err := db.NewInsert().
		Model(booking).
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("failed to create booking: %w", err)
	}

	return nil
}

func UpdateBookingStatus(ctx context.Context, db *bun.DB, bookingId string, status models.BookingStatus) error {
	query := db.NewUpdate().
		Model((*models.Booking)(nil)).
		Set("status = ?", status).
		Where("id = ?", bookingId).
		Set("updated_at = ?", time.Now())

	if status == models.BookingStatusConfirmed {
		query = query.Where("status != ?", models.BookingStatusCancelled)
	}

	_, err := query.Exec(ctx)
	if err != nil {
		return fmt.Errorf("failed to update booking status: %w", err)
	}

	return nil
}

func CancelExpiredOnlineBookings(ctx context.Context, db *bun.DB, cutoff time.Time) (int, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("failed to begin expiry transaction: %w", err)
	}
	defer tx.Rollback()

	var bookings []*models.Booking
	err = tx.NewSelect().
		Model(&bookings).
		Column("id").
		Where("status = ?", models.BookingStatusPending).
        Where("booking_type IN ('ONLINE','OFFLINE')").
		Where("created_at <= ?", cutoff).
		For("UPDATE SKIP LOCKED").
		Scan(ctx)
	if err != nil {
		return 0, fmt.Errorf("failed to find expired bookings: %w", err)
	}
	if len(bookings) == 0 {
		if err = tx.Commit(); err != nil {
			return 0, fmt.Errorf("failed to commit expiry transaction: %w", err)
		}
		return 0, nil
	}

	bookingIDs := make([]string, 0, len(bookings))
	for _, booking := range bookings {
		bookingIDs = append(bookingIDs, booking.Id)
	}

	var completedPayments []*models.Payment
	err = tx.NewSelect().
		Model(&completedPayments).
		Column("booking_id").
		Where("booking_id IN (?)", bun.In(bookingIDs)).
		Where("status = ?", "COMPLETED").
		Scan(ctx)
	if err != nil {
		return 0, fmt.Errorf("failed to check completed payments: %w", err)
	}

	completedBookingIDs := make(map[string]struct{}, len(completedPayments))
	for _, payment := range completedPayments {
		completedBookingIDs[payment.BookingId] = struct{}{}
	}

	expiredBookingIDs := make([]string, 0, len(bookingIDs))
	for _, bookingID := range bookingIDs {
		if _, isPaid := completedBookingIDs[bookingID]; !isPaid {
			expiredBookingIDs = append(expiredBookingIDs, bookingID)
		}
	}
	if len(expiredBookingIDs) == 0 {
		if err = tx.Commit(); err != nil {
			return 0, fmt.Errorf("failed to commit expiry transaction: %w", err)
		}
		return 0, nil
	}

	now := time.Now()

	_, err = tx.NewUpdate().
		Model((*models.Booking)(nil)).
		Set("status = ?", models.BookingStatusCancelled).
		Set("updated_at = ?", now).
		Where("id IN (?)", bun.In(expiredBookingIDs)).
		Where("status = ?", models.BookingStatusPending).
		Exec(ctx)
	if err != nil {
		return 0, fmt.Errorf("failed to cancel expired bookings: %w", err)
	}

	_, err = tx.NewUpdate().
		Model((*models.Payment)(nil)).
		Set("status = ?", "FAILED").
		Set("updated_at = ?", now).
		Where("booking_id IN (?)", bun.In(expiredBookingIDs)).
		Where("status = ?", "PENDING").
		Exec(ctx)
	if err != nil {
		return 0, fmt.Errorf("failed to expire pending payments: %w", err)
	}

	_, err = tx.NewUpdate().
		Model((*models.OutboxEvent)(nil)).
		Set("status = ?", models.OutboxStatusFailed).
		Set("updated_at = ?", now).
		Where("event_type = ?", models.EventTypeBookingCreated).
		Where("status = ?", models.OutboxStatusPending).
		Where("payload::jsonb->>'booking_id' IN (?)", bun.In(expiredBookingIDs)).
		Exec(ctx)
	if err != nil {
		return 0, fmt.Errorf("failed to discard expired booking events: %w", err)
	}

	if err = tx.Commit(); err != nil {
		return 0, fmt.Errorf("failed to commit expiry transaction: %w", err)
	}

	return len(expiredBookingIDs), nil
}

func GetBookingsByShowtimeId(ctx context.Context, db *bun.DB, showtimeId string, limit, offset int) ([]*models.Booking, error) {
	bookings := make([]*models.Booking, 0)

	err := db.NewSelect().
		Model(&bookings).
		Where("showtime_id = ?", showtimeId).
		Order("created_at DESC").
		Limit(limit).
		Offset(offset).
		Scan(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get bookings by showtime id: %w", err)
	}

	return bookings, nil
}

func CountBookingsByShowtimeId(ctx context.Context, db *bun.DB, showtimeId string) (int, error) {
	count, err := db.NewSelect().
		Model((*models.Booking)(nil)).
		Where("showtime_id = ?", showtimeId).
		Count(ctx)
	if err != nil {
		return 0, fmt.Errorf("failed to count bookings by showtime id: %w", err)
	}

	return count, nil
}
