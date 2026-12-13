package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"movie-service/internal/module/seat/business"
	"movie-service/internal/module/seat/entity"

	"github.com/google/uuid"
	"github.com/samber/do"
	"github.com/uptrace/bun"
)

const legacySeatScope = "room_id IN (SELECT id FROM rooms WHERE branch_id='00000000-0000-4000-8000-000000000001')"

type Repository struct {
	db   *bun.DB
	roDb *bun.DB
}

func NewSeatRepository(i *do.Injector) (business.SeatRepository, error) {
	db, err := do.Invoke[*bun.DB](i)
	if err != nil {
		return nil, err
	}

	roDb, err := do.InvokeNamed[*bun.DB](i, "readonly-db")
	if err != nil {
		return nil, err
	}

	return &Repository{
		db:   db,
		roDb: roDb,
	}, nil
}

func (r *Repository) Create(ctx context.Context, seat *entity.Seat) error {
	if seat.Id == "" {
		seat.Id = uuid.New().String()
	}

	now := time.Now()
	seat.CreatedAt = now
	seat.UpdatedAt = &now

 return r.db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  var cap int
  if err:=tx.NewRaw("SELECT capacity FROM rooms WHERE id=? AND branch_id='00000000-0000-4000-8000-000000000001' FOR UPDATE",seat.RoomId).Scan(ctx,&cap);err!=nil{return err}
  var allowed bool
  if err:=tx.NewRaw("SELECT (SELECT count(*) FROM seats WHERE room_id=?) < ? AND NOT EXISTS(SELECT 1 FROM showtimes WHERE room_id=?)",seat.RoomId,cap,seat.RoomId).Scan(ctx,&allowed);err!=nil{return err}
  if !allowed{return business.ErrSeatLayoutProtected}
  var exists bool
  if err:=tx.NewRaw("SELECT EXISTS(SELECT 1 FROM seats WHERE room_id=? AND row_number=? AND seat_number=?)",seat.RoomId,seat.RowNumber,seat.SeatNumber).Scan(ctx,&exists);err!=nil{return err}
  if exists{return business.ErrSeatPositionExists}
  _,err:=tx.NewInsert().Model(seat).Exec(ctx);return err
 })
}

func (r *Repository) Delete(ctx context.Context, id string) error {
 return r.db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  var roomID string
  if err:=tx.NewRaw("SELECT room_id FROM seats WHERE id=? AND room_id IN (SELECT id FROM rooms WHERE branch_id='00000000-0000-4000-8000-000000000001')",id).Scan(ctx,&roomID);err!=nil{return err}
  var locked string
  if err:=tx.NewRaw("SELECT id FROM rooms WHERE id=? AND branch_id='00000000-0000-4000-8000-000000000001' FOR UPDATE",roomID).Scan(ctx,&locked);err!=nil{return err}
  var protected bool
  if err:=tx.NewRaw("SELECT EXISTS(SELECT 1 FROM showtimes WHERE room_id=?) OR EXISTS(SELECT 1 FROM tickets WHERE seat_id=?) OR EXISTS(SELECT 1 FROM booking_seats WHERE seat_id=?)",roomID,id,id).Scan(ctx,&protected);err!=nil{return err}
  if protected{return business.ErrSeatLayoutProtected}
  _,err:=tx.NewDelete().Model((*entity.Seat)(nil)).Where("id=?",id).Where(legacySeatScope).Exec(ctx);return err
 })
}

func (r *Repository) GetByID(ctx context.Context, id string) (*entity.Seat, error) {
	var seat entity.Seat
	err := r.roDb.NewSelect().
		Model(&seat).
		Where("id = ?", id).
        Where(legacySeatScope).
		Scan(ctx)
	if err != nil {
		return nil, err
	}

	return &seat, nil
}

func (r *Repository) GetByIDs(ctx context.Context, ids []string) ([]*entity.Seat, error) {
	if len(ids) == 0 {
		return []*entity.Seat{}, nil
	}

	var seats []*entity.Seat
	err := r.roDb.NewSelect().
		Model(&seats).
		Where("id IN (?)", bun.In(ids)).
        Where(legacySeatScope).
		Scan(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get seats by IDs: %w", err)
	}

	return seats, nil
}

func (r *Repository) GetMany(ctx context.Context, limit, offset int, search, roomId, rowNumber string, seatType entity.SeatType, status entity.SeatStatus) ([]*entity.Seat, error) {
	query := r.roDb.NewSelect().Model((*entity.Seat)(nil)).Where(legacySeatScope)

	if search != "" {
		searchPattern := "%" + strings.ToLower(search) + "%"
		query = query.Where("(LOWER(seat_number) LIKE ? OR LOWER(row_number) LIKE ?)", searchPattern, searchPattern)
	}

	if roomId != "" {
		query = query.Where("room_id = ?", roomId)
	}

	if rowNumber != "" {
		query = query.Where("row_number = ?", rowNumber)
	}

	if seatType != "" {
		query = query.Where("seat_type = ?", seatType)
	}

	if status != "" {
		query = query.Where("status = ?", status)
	}

	var seats []*entity.Seat
	err := query.
		OrderExpr("row_number ASC, seat_number ASC").
		Limit(limit).
		Offset(offset).
		Scan(ctx, &seats)
	if err != nil {
		return nil, err
	}

	return seats, nil
}

func (r *Repository) GetTotalCount(ctx context.Context, search, roomId, rowNumber string, seatType entity.SeatType, status entity.SeatStatus) (int, error) {
	query := r.roDb.NewSelect().Model((*entity.Seat)(nil)).Where(legacySeatScope)

	if search != "" {
		searchPattern := "%" + strings.ToLower(search) + "%"
		query = query.Where("(LOWER(seat_number) LIKE ? OR LOWER(row_number) LIKE ?)", searchPattern, searchPattern)
	}

	if roomId != "" {
		query = query.Where("room_id = ?", roomId)
	}

	if rowNumber != "" {
		query = query.Where("row_number = ?", rowNumber)
	}

	if seatType != "" {
		query = query.Where("seat_type = ?", seatType)
	}

	if status != "" {
		query = query.Where("status = ?", status)
	}

	count, err := query.Count(ctx)
	if err != nil {
		return 0, err
	}

	return count, nil
}

func (r *Repository) Update(ctx context.Context, seat *entity.Seat) error {
	now := time.Now()
	seat.UpdatedAt = &now

 return r.db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  var locked string
  if err:=tx.NewRaw("SELECT id FROM rooms WHERE id=? AND branch_id='00000000-0000-4000-8000-000000000001' FOR UPDATE",seat.RoomId).Scan(ctx,&locked);err!=nil{return err}
  var old entity.Seat
  if err:=tx.NewSelect().Model(&old).Where("s.id=?",seat.Id).Where(legacySeatScope).For("UPDATE").Scan(ctx);err!=nil{return err}
  if old.RowNumber!=seat.RowNumber||old.SeatNumber!=seat.SeatNumber||old.SeatType!=seat.SeatType {
   var protected bool
   if err:=tx.NewRaw("SELECT EXISTS(SELECT 1 FROM showtimes WHERE room_id=?) OR EXISTS(SELECT 1 FROM tickets WHERE seat_id=?) OR EXISTS(SELECT 1 FROM booking_seats WHERE seat_id=?)",seat.RoomId,seat.Id,seat.Id).Scan(ctx,&protected);err!=nil{return err}
   if protected{return business.ErrSeatLayoutProtected}
   var exists bool
   if err:=tx.NewRaw("SELECT EXISTS(SELECT 1 FROM seats WHERE room_id=? AND row_number=? AND seat_number=? AND id<>?)",seat.RoomId,seat.RowNumber,seat.SeatNumber,seat.Id).Scan(ctx,&exists);err!=nil{return err}
   if exists{return business.ErrSeatPositionExists}
  }
  _,err:=tx.NewUpdate().Model(seat).Where("id=?",seat.Id).Where(legacySeatScope).Exec(ctx);return err
 })
}

func (r *Repository) ExistsBySeatPosition(ctx context.Context, roomId, seatNumber, rowNumber string, excludeId string) (bool, error) {
	query := r.roDb.NewSelect().
		Model((*entity.Seat)(nil)).
        Where(legacySeatScope).
		Where("room_id = ? AND seat_number = ? AND row_number = ?", roomId, seatNumber, rowNumber)

	if excludeId != "" {
		query = query.Where("id != ?", excludeId)
	}

	exists, err := query.Exists(ctx)
	if err != nil {
		return false, fmt.Errorf("failed to check seat position existence: %w", err)
	}

	return exists, nil
}
