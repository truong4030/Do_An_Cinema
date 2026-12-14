package grpc

import (
 "context"
 "fmt"
 "time"

 seatEntity "movie-service/internal/module/seat/entity"
 "movie-service/internal/module/showtime/entity"

 "github.com/uptrace/bun"
)

// Internal read-only adapter. Legacy REST repositories and their writes
// remain HQ001-scoped. No cache key from legacy management is reused.
type BranchReader struct{ db *bun.DB }

func NewBranchReader(db *bun.DB)*BranchReader{return &BranchReader{db:db}}

const activeRoomScope = `SELECT r.id FROM rooms r JOIN cinema_room_branches m ON m.room_id=r.id AND m.branch_id=r.branch_id
 JOIN cinema_branches b ON b.id=r.branch_id WHERE b.status='ACTIVE'`

func(r *BranchReader)GetShowtimeById(ctx context.Context,id string)(*entity.Showtime,error){
 return r.showtime(ctx,id,false)
}
func(r *BranchReader)GetSellableShowtime(ctx context.Context,id string)(*entity.Showtime,error){
 return r.showtime(ctx,id,true)
}
func(r *BranchReader)showtime(ctx context.Context,id string,sellable bool)(*entity.Showtime,error){
 out:=new(entity.Showtime)
 q:=r.db.NewSelect().Model(out).Relation("Movie").Relation("Room").Where("st.id=?",id).
 Where("st.room_id IN ("+activeRoomScope+")")
 if sellable{
  q=q.Where("st.status='SCHEDULED' AND st.start_time>? AND st.base_price>0",time.Now()).
  Where("st.room_id IN (SELECT id FROM rooms WHERE status='ACTIVE')")
 }
 if err:=q.Scan(ctx);err!=nil{return nil,err}
 if out.Movie==nil||out.Room==nil{return nil,fmt.Errorf("showtime relations unavailable")}
 return out,nil
}
func(r *BranchReader)GetShowtimesByIds(ctx context.Context,ids []string)([]*entity.Showtime,error){
 out:=[]*entity.Showtime{}
 if len(ids)==0{return out,nil}
 if len(ids)>10000{return nil,fmt.Errorf("too many showtime IDs")}
 err:=r.db.NewSelect().Model(&out).Relation("Movie").Relation("Room").
 Where("st.id IN (?)",bun.In(ids)).Where("st.room_id IN ("+activeRoomScope+")").Scan(ctx)
 if err!=nil{return nil,err}
 for _,st:=range out{if st.Movie==nil||st.Room==nil{return nil,fmt.Errorf("showtime relations unavailable")}}
 return out,nil
}
// The price RPC is advisory: availability reflects committed claims at the
// time of this read, never a reservation or authorization to purchase.
func(r *BranchReader)GetClaimedSeatIDs(ctx context.Context,showtimeID string,ids []string)(map[string]bool,error){
 out:=map[string]bool{}
 if len(ids)==0{return out,nil}
 var rows []string
 err:=r.db.NewRaw(`SELECT bs.seat_id FROM booking_seats bs JOIN bookings b ON b.id=bs.booking_id
 WHERE b.showtime_id=? AND b.status IN ('PENDING','CONFIRMED') AND bs.seat_id IN (?)
 UNION SELECT t.seat_id FROM tickets t WHERE t.showtime_id=? AND t.seat_id IN (?)`,showtimeID,bun.In(ids),showtimeID,bun.In(ids)).Scan(ctx,&rows)
 if err!=nil{return nil,err}
 for _,id:=range rows{out[id]=true}
 return out,nil
}
func(r *BranchReader)GetSeatById(ctx context.Context,id string)(*seatEntity.Seat,error){
 out:=new(seatEntity.Seat)
 err:=r.db.NewSelect().Model(out).Where("s.id=?",id).Where("s.room_id IN ("+activeRoomScope+")").Scan(ctx)
 if err!=nil{return nil,err};return out,nil
}
func(r *BranchReader)GetSeatsByIds(ctx context.Context,ids []string)([]*seatEntity.Seat,error){
 out:=[]*seatEntity.Seat{}
 if len(ids)==0{return out,nil}
 if len(ids)>10000{return nil,fmt.Errorf("too many seat IDs")}
 err:=r.db.NewSelect().Model(&out).Where("s.id IN (?)",bun.In(ids)).
 Where("s.room_id IN ("+activeRoomScope+")").Scan(ctx)
 return out,err
}
