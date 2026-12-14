package main

import (
 "context"
 "database/sql"
 "net/http"
 "time"

 "github.com/uptrace/bun"
)

// Public sale reads and legacy HQ001 management reads are intentionally separate.
// Physical tables only: neither setup nor promoted DRAFT assets may be sold.
const saleShowtimeFrom = ` FROM showtimes st
 JOIN rooms r ON r.id=st.room_id
 JOIN cinema_room_branches m ON m.room_id=r.id AND m.branch_id=r.branch_id
 JOIN cinema_branches b ON b.id=r.branch_id
 JOIN movies mv ON mv.id=st.movie_id
 WHERE b.status='ACTIVE' AND r.status='ACTIVE'
 AND st.status='SCHEDULED' AND st.start_time>now() AND st.base_price>0`

type saleScope struct {
 ID string `json:"id"`
 BranchID string `json:"branch_id"`
 BranchCode string `json:"branch_code"`
 BranchName string `json:"branch_name"`
 BranchAddress string `json:"branch_address"`
 RoomID string `json:"room_id"`
 MovieID string `json:"movie_id"`
 StartTime time.Time `json:"start_time"`
 EndTime time.Time `json:"end_time"`
 Format string `json:"format"`
 BasePrice float64 `json:"base_price"`
 Status string `json:"status"`
}
type saleMovie struct {
 ID string `json:"id"`
 Title string `json:"title"`
 Genre string `json:"genre"`
 Description string `json:"description"`
 Duration int `json:"duration"`
 Director string `json:"director"`
 Cast string `json:"cast"`
 PosterURL string `json:"poster_url" bun:"poster_url"`
}
type saleRoom struct {
 ID string `json:"id"`
 BranchID string `json:"branch_id"`
 RoomNumber int `json:"room_number"`
 RoomType string `json:"room_type"`
 Capacity int `json:"capacity"`
 Status string `json:"status"`
}
type saleSeat struct {
 ID string `json:"id"`
 RoomID string `json:"room_id"`
 RowNumber string `json:"row_number"`
 SeatNumber string `json:"seat_number"`
 SeatType string `json:"seat_type"`
 Status string `json:"status"`
 Price float64 `json:"price"`
 Held bool `json:"-" bun:"held"`
 Sold bool `json:"-" bun:"sold"`
}
type saleAvailability struct {
 ShowtimeID string `json:"showtime_id"`
 BranchID string `json:"branch_id"`
 RoomID string `json:"room_id"`
 LockedSeatIDs []string `json:"locked_seat_ids"`
 BookedSeatIDs []string `json:"booked_seat_ids"`
 UnavailableSeatIDs []string `json:"unavailable_seat_ids"`
 AvailableCount int `json:"available_count"`
 ObservedAt time.Time `json:"observed_at"`
}
type saleDetail struct {
 saleScope
 Movie saleMovie `json:"movie"`
 Room saleRoom `json:"room"`
 Seats []saleSeat `json:"seats"`
 Availability saleAvailability `json:"availability"`
}

func saleRequest(r *http.Request)(id,branch string,err error){
 id=r.PathValue("showtime")
 branch=r.URL.Query().Get("branch_id")
 if !validID(id)|| (branch!=""&&!validID(branch)){return "","",fail(400,"Mã suất chiếu hoặc chi nhánh không hợp lệ")}
 return
}
func loadSaleScope(ctx context.Context,db bun.IDB,id,branch string)(saleScope,error){
 var out saleScope
 q:=`SELECT st.id,b.id AS branch_id,b.code AS branch_code,b.name AS branch_name,b.address AS branch_address,
 st.room_id,st.movie_id,st.start_time,st.end_time,st.format,st.base_price,st.status`+saleShowtimeFrom+" AND st.id=?"
 args:=[]any{id}
 if branch!=""{q+=" AND b.id=?";args=append(args,branch)}
 if err:=db.NewRaw(q,args...).Scan(ctx,&out);err!=nil{return out,err}
 return out,nil
}

// Same durable claim rule as booking-service: pending claims remain blocked
// until cancellation actually commits; any issued ticket blocks resale.
func loadSaleSeats(ctx context.Context,db bun.IDB,scope saleScope)([]saleSeat,error){
 rows:=[]saleSeat{}
 err:=db.NewRaw(`SELECT s.id,s.room_id,s.row_number,s.seat_number,s.seat_type,s.status,
 coalesce(round(?::numeric*CASE s.seat_type WHEN 'REGULAR' THEN 1 WHEN 'VIP' THEN 1.5 WHEN 'COUPLE' THEN 2.5 END,2),0)::float8 AS price,
 EXISTS(SELECT 1 FROM booking_seats bs JOIN bookings bk ON bk.id=bs.booking_id
 WHERE bs.seat_id=s.id AND bk.showtime_id=? AND bk.status='PENDING') AS held,
 (EXISTS(SELECT 1 FROM booking_seats bs JOIN bookings bk ON bk.id=bs.booking_id
 WHERE bs.seat_id=s.id AND bk.showtime_id=? AND bk.status='CONFIRMED')
 OR EXISTS(SELECT 1 FROM tickets t WHERE t.seat_id=s.id AND t.showtime_id=?)) AS sold
 FROM seats s WHERE s.room_id=? ORDER BY s.row_number,s.seat_number,s.id`,
 scope.BasePrice,scope.ID,scope.ID,scope.ID,scope.RoomID).Scan(ctx,&rows)
 return rows,err
}
func classifySaleSeats(scope saleScope,seats []saleSeat,now time.Time)saleAvailability{
 out:=saleAvailability{ShowtimeID:scope.ID,BranchID:scope.BranchID,RoomID:scope.RoomID,
 LockedSeatIDs:[]string{},BookedSeatIDs:[]string{},UnavailableSeatIDs:[]string{},ObservedAt:now}
 for _,s:=range seats{
  switch{
  case s.Sold:out.BookedSeatIDs=append(out.BookedSeatIDs,s.ID)
  case s.Held:out.LockedSeatIDs=append(out.LockedSeatIDs,s.ID)
  case s.Status!="AVAILABLE"||s.Price<=0:out.UnavailableSeatIDs=append(out.UnavailableSeatIDs,s.ID)
  default:out.AvailableCount++
  }
 }
 return out
}
func loadSaleDetail(ctx context.Context,tx bun.Tx,id,branch string)(saleDetail,error){
 d:=saleDetail{}
  scope,err:=loadSaleScope(ctx,tx,id,branch);if err!=nil{return d,err}
  d.saleScope=scope
  if err=tx.NewRaw(`SELECT id,title,coalesce(description,'') AS description,duration,
 coalesce(director,'') AS director,coalesce("cast",'') AS "cast",coalesce(poster_url,'') AS poster_url,
 coalesce((SELECT string_agg(g.name,', ' ORDER BY g.name) FROM movie_genres mg JOIN genres g ON g.id=mg.genre_id WHERE mg.movie_id=movies.id),'') AS genre FROM movies WHERE id=?`,scope.MovieID).Scan(ctx,&d.Movie);err!=nil{return d,err}
  if err=tx.NewRaw("SELECT id,branch_id,room_number,room_type,capacity,status FROM rooms WHERE id=? AND branch_id=?",scope.RoomID,scope.BranchID).Scan(ctx,&d.Room);err!=nil{return d,err}
  d.Seats,err=loadSaleSeats(ctx,tx,scope);if err!=nil{return d,err}
  d.Availability=classifySaleSeats(scope,d.Seats,time.Now().UTC())
  return d,nil
}
func loadSaleAvailability(ctx context.Context,tx bun.Tx,scope saleScope)(saleAvailability,error){
 seats,err:=loadSaleSeats(ctx,tx,scope);if err!=nil{return saleAvailability{},err}
 return classifySaleSeats(scope,seats,time.Now().UTC()),nil
}
func(s *server)saleShowtime(_ http.ResponseWriter,r *http.Request)(any,error){
 id,branch,err:=saleRequest(r);if err!=nil{return nil,err}
 var d saleDetail
 err=s.db.RunInTx(r.Context(),&sql.TxOptions{ReadOnly:true,Isolation:sql.LevelRepeatableRead},func(ctx context.Context,tx bun.Tx)error{
  var err error
  d,err=loadSaleDetail(ctx,tx,id,branch);return err
 })
 return d,err
}
func(s *server)saleSeatAvailability(_ http.ResponseWriter,r *http.Request)(any,error){
 id,branch,err:=saleRequest(r);if err!=nil{return nil,err}
 var out saleAvailability
 err=s.db.RunInTx(r.Context(),&sql.TxOptions{ReadOnly:true,Isolation:sql.LevelRepeatableRead},func(ctx context.Context,tx bun.Tx)error{
  scope,err:=loadSaleScope(ctx,tx,id,branch);if err!=nil{return err}
  seats,err:=loadSaleSeats(ctx,tx,scope);if err!=nil{return err}
  out=classifySaleSeats(scope,seats,time.Now().UTC());return nil
 })
 return out,err
}
