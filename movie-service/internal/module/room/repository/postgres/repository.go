package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"movie-service/internal/module/room/business"
	"movie-service/internal/module/room/entity"
 seatEntity "movie-service/internal/module/seat/entity"

	"github.com/google/uuid"
	"github.com/samber/do"
	"github.com/uptrace/bun"
)

const legacyRoomScope = "r.branch_id = '00000000-0000-4000-8000-000000000001'"

type Repository struct {
	db   *bun.DB
	roDb *bun.DB
}

func NewRoomRepository(i *do.Injector) (business.RoomRepository, error) {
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

func (r *Repository) Create(ctx context.Context, room *entity.Room) error {
	if room.Id == "" {
		room.Id = uuid.New().String()
	}

	now := time.Now()
	room.CreatedAt = now
	room.UpdatedAt = &now

 return r.db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  if _,err:=tx.NewInsert().Model(room).Exec(ctx);err!=nil{return err}
  if err:=insertSeats(ctx,tx,room);err!=nil{return err}
  room.BranchID="00000000-0000-4000-8000-000000000001"
  room.ActualSeats=room.Capacity
  return nil
 })
}

func insertSeats(ctx context.Context,tx bun.Tx,room *entity.Room)error{
 positions,err:=entity.BuildSeatLayout(room.RoomType,room.Capacity);if err!=nil{return err}
 now:=time.Now()
 seats:=make([]seatEntity.Seat,0,len(positions))
 for _,p:=range positions{
  seats=append(seats,seatEntity.Seat{Id:uuid.NewString(),RoomId:room.Id,RowNumber:p.Row,SeatNumber:p.Number,SeatType:seatEntity.SeatType(p.Type),Status:seatEntity.SeatStatusAvailable,CreatedAt:now,UpdatedAt:&now})
 }
 _,err=tx.NewInsert().Model(&seats).Exec(ctx)
 return err
}

// Only initialize completely empty rooms; never replace existing seat IDs.
func (r *Repository) RepairLayout(ctx context.Context,id string,initialize bool)error{
 return r.db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  var room entity.Room
  if err:=tx.NewSelect().Model(&room).Where("r.id=?",id).Where(legacyRoomScope).For("UPDATE").Scan(ctx);err!=nil{return err}
  var count int
  if err:=tx.NewRaw("SELECT count(*) FROM seats WHERE room_id=?",id).Scan(ctx,&count);err!=nil{return err}
  if initialize {
   if count!=0{return business.ErrLayoutProtected}
   if !room.IsValid(){return business.ErrInvalidRoomData}
   // Existing bookings on a zero-seat room are abnormal; require review.
   var booked bool
   if err:=tx.NewRaw("SELECT EXISTS(SELECT 1 FROM bookings b JOIN showtimes st ON st.id=b.showtime_id WHERE st.room_id=?)",id).Scan(ctx,&booked);err!=nil{return err}
   if booked{return business.ErrLayoutProtected}
   return insertSeats(ctx,tx,&room)
  }
  if count<1||count>500{return business.ErrRoomLayoutIncomplete}
  _,err:=tx.ExecContext(ctx,"UPDATE rooms SET capacity=?,updated_at=now() WHERE id=? AND branch_id='00000000-0000-4000-8000-000000000001'",count,id)
  return err
 })
}

func (r *Repository) Delete(ctx context.Context, id string) error {
 return r.db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  var locked string
  if err:=tx.NewRaw("SELECT id FROM rooms WHERE id=? AND branch_id='00000000-0000-4000-8000-000000000001' FOR UPDATE",id).Scan(ctx,&locked);err!=nil{return err}
  var protected bool
  if err:=tx.NewRaw("SELECT EXISTS(SELECT 1 FROM showtimes WHERE room_id=?) OR EXISTS(SELECT 1 FROM tickets t JOIN seats s ON s.id=t.seat_id WHERE s.room_id=?) OR EXISTS(SELECT 1 FROM booking_seats bs JOIN seats s ON s.id=bs.seat_id WHERE s.room_id=?)",id,id,id).Scan(ctx,&protected);err!=nil{return err}
  if protected{return business.ErrLayoutProtected}
  if _,err:=tx.ExecContext(ctx,"DELETE FROM seats WHERE room_id=?",id);err!=nil{return err}
  _,err:=tx.NewDelete().Model((*entity.Room)(nil)).Where("id=?",id).Where(legacyRoomScope).Exec(ctx);return err
 })
}

func (r *Repository) GetByID(ctx context.Context, id string) (*entity.Room, error) {
	var room entity.Room
	err := r.db.NewSelect().
		Model(&room).
        ColumnExpr("r.*, (SELECT count(*) FROM seats s WHERE s.room_id=r.id) AS actual_seats").
		Where("id = ?", id).
        Where(legacyRoomScope).
		Scan(ctx)
	if err != nil {
		return nil, err
	}

	return &room, nil
}

func (r *Repository) GetMany(ctx context.Context, limit, offset int, search string, roomType entity.RoomType, status entity.RoomStatus) ([]*entity.Room, error) {
	query := r.roDb.NewSelect().Model((*entity.Room)(nil)).Where(legacyRoomScope)

	if search != "" {
		searchPattern := "%" + strings.ToLower(search) + "%"
		query = query.Where("(LOWER(CAST(room_number AS TEXT)) LIKE ? OR LOWER(room_type) LIKE ?)", searchPattern, searchPattern)
	}

	if roomType != "" {
		query = query.Where("room_type = ?", roomType)
	}

	if status != "" {
		query = query.Where("status = ?", status)
	}

	var rooms []*entity.Room
	err := query.ColumnExpr("r.*, (SELECT count(*) FROM seats s WHERE s.room_id=r.id) AS actual_seats").
		Order("created_at DESC").
		Limit(limit).
		Offset(offset).
		Scan(ctx, &rooms)
	if err != nil {
		return nil, fmt.Errorf("failed to get rooms: %w", err)
	}

	return rooms, nil
}

func (r *Repository) GetTotalCount(ctx context.Context, search string, roomType entity.RoomType, status entity.RoomStatus) (int, error) {
	query := r.roDb.NewSelect().Model((*entity.Room)(nil)).Where(legacyRoomScope)

	if search != "" {
		searchPattern := "%" + strings.ToLower(search) + "%"
		query = query.Where("(LOWER(CAST(room_number AS TEXT)) LIKE ? OR LOWER(room_type) LIKE ?)", searchPattern, searchPattern)
	}

	if roomType != "" {
		query = query.Where("room_type = ?", roomType)
	}

	if status != "" {
		query = query.Where("status = ?", status)
	}

	count, err := query.Count(ctx)
	if err != nil {
		return 0, fmt.Errorf("failed to get total count: %w", err)
	}

	return count, nil
}

func (r *Repository) Update(ctx context.Context, room *entity.Room) error {
	now := time.Now()
	room.UpdatedAt = &now

 return r.db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  var current entity.Room
  if err:=tx.NewSelect().Model(&current).Where("r.id=?",room.Id).Where(legacyRoomScope).For("UPDATE").Scan(ctx);err!=nil{return err}
  if current.Capacity!=room.Capacity||current.RoomType!=room.RoomType {
   var protected bool
   if err:=tx.NewRaw("SELECT EXISTS(SELECT 1 FROM seats WHERE room_id=?) OR EXISTS(SELECT 1 FROM showtimes WHERE room_id=?)",room.Id,room.Id).Scan(ctx,&protected);err!=nil{return err}
   if protected{return business.ErrLayoutProtected}
  }
  _,err:=tx.NewUpdate().Model(room).Column("room_number","capacity","room_type","status","updated_at").Where("id=?",room.Id).Where(legacyRoomScope).Exec(ctx)
  return err
 })
}

func (r *Repository) ExistsByRoomNumber(ctx context.Context, roomNumber int, excludeId string) (bool, error) {
	query := r.roDb.NewSelect().
		Model((*entity.Room)(nil)).
        Where(legacyRoomScope).
		Where("room_number = ?", roomNumber)

	if excludeId != "" {
		query = query.Where("id != ?", excludeId)
	}

	exists, err := query.Exists(ctx)
	if err != nil {
		return false, fmt.Errorf("failed to check room number existence: %w", err)
	}

	return exists, nil
}
