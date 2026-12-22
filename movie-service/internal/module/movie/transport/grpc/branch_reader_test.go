package grpc

import (
 "context"
 "database/sql"
 "testing"

 seatEntity "movie-service/internal/module/seat/entity"
 "movie-service/internal/module/showtime/entity"
 "movie-service/proto/pb"
)

var _ ShowtimeBusiness=(*BranchReader)(nil)
var _ SeatBusiness=(*BranchReader)(nil)

type quoteReader struct{
 show *entity.Showtime
 seats []*seatEntity.Seat
 claims map[string]bool
 sellable bool
}
func(r *quoteReader)GetShowtimeById(context.Context,string)(*entity.Showtime,error){return r.show,nil}
func(r *quoteReader)GetShowtimesByIds(context.Context,[]string)([]*entity.Showtime,error){return []*entity.Showtime{r.show},nil}
func(r *quoteReader)GetSellableShowtime(context.Context,string)(*entity.Showtime,error){if !r.sellable{return nil,sql.ErrNoRows};return r.show,nil}
func(r *quoteReader)GetClaimedSeatIDs(context.Context,string,[]string)(map[string]bool,error){return r.claims,nil}
func(r *quoteReader)GetSeatById(context.Context,string)(*seatEntity.Seat,error){return r.seats[0],nil}
func(r *quoteReader)GetSeatsByIds(context.Context,[]string)([]*seatEntity.Seat,error){return r.seats,nil}

func TestPriceQuoteRequiresSellableScopeAndMatchingRoom(t *testing.T){
 r:=&quoteReader{
  show:&entity.Showtime{Id:"show",RoomId:"room",BasePrice:60000},
  seats:[]*seatEntity.Seat{{Id:"a",RoomId:"room",SeatType:seatEntity.SeatTypeVIP,Status:seatEntity.SeatStatusAvailable}},
  claims:map[string]bool{"a":true},
 }
 server:=NewMovieGRPCServer(r,r)
 req:=&pb.GetSeatsWithPriceRequest{ShowtimeId:"show",SeatIds:[]string{"a"}}
 ctx:=context.Background()
 res,err:=server.GetSeatsWithPrice(ctx,req)
 if err!=nil||res.Success{t.Fatalf("closed showtime quote accepted: %v %v",res,err)}
 r.sellable=true
 res,err=server.GetSeatsWithPrice(ctx,req)
 if err!=nil||!res.Success||res.TotalAmount!=90000||len(res.Data)!=1||res.Data[0].Available{t.Fatalf("claimed seat quote: %v %v",res,err)}
 r.claims=map[string]bool{}
 res,err=server.GetSeatsWithPrice(ctx,req)
 if err!=nil||!res.Success||!res.Data[0].Available{t.Fatalf("free seat quote: %v %v",res,err)}
 r.seats[0].RoomId="other-room"
 res,err=server.GetSeatsWithPrice(ctx,req)
 if err!=nil||res.Success{t.Fatalf("foreign room quote accepted: %v %v",res,err)}
}
