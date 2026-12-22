package main

import (
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "net/http"
 "strings"
 "time"

 "github.com/google/uuid"
 "github.com/uptrace/bun"
)

// Staff data is separate from the customer-owned cart endpoint.
type printBooking struct {
 BookingID string `json:"booking_id"`
 BranchID string `json:"branch_id"`
 BranchCode string `json:"branch_code"`
 BranchName string `json:"branch_name"`
 BranchAddress string `json:"branch_address"`
 BookingStatus string `json:"booking_status"`
 OriginalAmount int64 `json:"original_amount"`
 DiscountAmount int64 `json:"discount_amount"`
 TotalAmount int64 `json:"total_amount"`
 VoucherCode string `json:"voucher_code"`
 Paid bool `json:"paid"`
 ShowtimeStart time.Time `json:"showtime_start"`
 RoomNumber int `json:"room_number"`
 PrintedIDs []string `json:"printed_ids" bun:"printed_ids,type:jsonb"`
 MovieRequests int64 `json:"movie_requests"`
 ConcessionRequests int64 `json:"concession_requests"`
 LastRequestedAt *time.Time `json:"last_requested_at"`
 SeatPrices map[string]int64 `json:"seat_prices" bun:"-"`
 Order order `json:"order" bun:"-"`
}

func(s *server) canViewTickets(ctx context.Context,a actor)bool{
 return s.allowed(ctx,a,"ticket_view")
}

func validID(id string)bool{
 _,err:=uuid.Parse(id)
 return len(id)==36 && err==nil
}

func readPrintBookings(ctx context.Context,db bun.IDB,ids []string,branchID string)([]printBooking,error){
 rows:=[]printBooking{}
 if len(ids)==0{return rows,nil}
 q:=`SELECT b.id AS booking_id,b.status AS booking_status,cb.branch_id,c.code AS branch_code,c.name AS branch_name,c.address AS branch_address,
 round(coalesce(b.original_amount,b.total_amount-b.concession_amount+b.discount_amount))::bigint AS original_amount,
 round(b.discount_amount)::bigint AS discount_amount,round(b.total_amount)::bigint AS total_amount,
 coalesce(b.voucher_code,'') AS voucher_code,st.start_time AS showtime_start,r.room_number,
 (b.status='CONFIRMED' AND EXISTS(SELECT 1 FROM payments p WHERE p.booking_id=b.id AND p.status='COMPLETED' AND p.amount=b.total_amount)) AS paid,
 coalesce((SELECT jsonb_agg(DISTINCT j.id) FROM concession_print_logs l CROSS JOIN LATERAL jsonb_array_elements_text(l.ticket_ids) j(id)
 WHERE l.booking_id=b.id AND l.print_type IN ('MOVIE','ALL')),'[]'::jsonb) AS printed_ids,
 coalesce(pl.movie_requests,0) AS movie_requests,coalesce(pl.concession_requests,0) AS concession_requests,pl.last_requested_at
 FROM bookings b JOIN cinema_booking_branches cb ON cb.booking_id=b.id JOIN cinema_branches c ON c.id=cb.branch_id JOIN showtimes st ON st.id=b.showtime_id JOIN rooms r ON r.id=st.room_id AND r.branch_id=cb.branch_id
 LEFT JOIN LATERAL (SELECT count(*) FILTER (WHERE print_type IN ('MOVIE','ALL')) AS movie_requests,
 count(*) FILTER (WHERE print_type IN ('CONCESSION','ALL')) AS concession_requests,
 max(created_at) AS last_requested_at FROM concession_print_logs WHERE booking_id=b.id) pl ON true
 WHERE b.id IN (?) AND cb.branch_id=?`
 if err:=db.NewRaw(q,bun.In(ids),branchID).Scan(ctx,&rows);err!=nil{return nil,err}
 // Restrict all dependent reads to bookings actually returned by the branch filter.
 ids=make([]string,0,len(rows));for _,row:=range rows{ids=append(ids,row.BookingID)}
 if len(ids)==0{return rows,nil}
 // Two bulk queries for concessions; no request/query per ticket.
 orders:=[]order{}
 if err:=db.NewRaw("SELECT booking_id,pickup_code,status,total FROM concession_orders WHERE booking_id IN (?)",bun.In(ids)).Scan(ctx,&orders);err!=nil{return nil,err}
 type linkedItem struct{
  BookingID string
  ProductID string
  Name string
  UnitPrice int64
  Quantity int
 }
 items:=[]linkedItem{}
 if err:=db.NewRaw("SELECT booking_id,product_id,name,unit_price,quantity FROM concession_order_items WHERE booking_id IN (?) ORDER BY booking_id,product_id",bun.In(ids)).Scan(ctx,&items);err!=nil{return nil,err}
 byID:=map[string]order{}
 for _,o:=range orders{o.Items=[]item{};byID[o.BookingID]=o}
 for _,i:=range items{o:=byID[i.BookingID];o.Items=append(o.Items,item{ProductID:i.ProductID,Name:i.Name,UnitPrice:i.UnitPrice,Quantity:i.Quantity});byID[i.BookingID]=o}
 type seatPrice struct { BookingID, SeatID string; Price int64 }
 prices:=[]seatPrice{}
 if err:=db.NewRaw("SELECT booking_id,seat_id,round(price)::bigint AS price FROM booking_seats WHERE booking_id IN (?)",bun.In(ids)).Scan(ctx,&prices);err!=nil{return nil,err}
 bySeat:=map[string]map[string]int64{}
 for _,p:=range prices{if bySeat[p.BookingID]==nil{bySeat[p.BookingID]=map[string]int64{}};bySeat[p.BookingID][p.SeatID]=p.Price}
 for i:=range rows{
  rows[i].SeatPrices=bySeat[rows[i].BookingID]
  o,ok:=byID[rows[i].BookingID]
  if !ok{o=order{BookingID:rows[i].BookingID,Items:[]item{}}}
  if !rows[i].Paid||!claimable(o.Status)||o.Total<=0{o.PickupCode=""}
  rows[i].Order=o
 }
 return rows,nil
}
func claimable(status string)bool{
 return status=="PAID"||status=="PREPARING"||status=="READY"
}

func printBranch(ctx context.Context,db bun.IDB,r *http.Request,a actor)(string,error){
 id:=strings.TrimSpace(r.URL.Query().Get("branch_id"))
 if !validID(id){return "",fail(400,"Vui lòng chọn chi nhánh in vé")}
 id=strings.ToLower(id)
 var view bool
 if err:=db.NewRaw("SELECT cinema_can(?,'ticket_view')",a.ID).Scan(ctx,&view);err!=nil{return "",err}
 if !view{return "",fail(403,"Không có quyền tra cứu vé")}
 if err:=requireStaffBranch(ctx,db,a,id);err!=nil{return "",err}
 return id,activeBranch(ctx,db,id)
}

func(s *server) staffBatch(w http.ResponseWriter,r *http.Request,a actor)(any,error){
 if !s.canViewTickets(r.Context(),a){return nil,fail(403,"Không có quyền tra cứu vé")}
 var req struct{IDs []string `json:"booking_ids"`}
 if err:=decode(w,r,&req);err!=nil{return nil,err}
 if len(req.IDs)<1||len(req.IDs)>200{return nil,fail(400,"Mỗi lần tra cứu từ 1 đến 200 đơn")}
 seen:=map[string]bool{};ids:=[]string{}
 for _,id:=range req.IDs{if !validID(id){return nil,fail(400,"Mã đặt vé không hợp lệ")};if !seen[id]{seen[id]=true;ids=append(ids,id)}}
 var rows []printBooking
 err:=s.db.RunInTx(r.Context(),nil,func(ctx context.Context,tx bun.Tx)error{
  branchID,err:=printBranch(ctx,tx,r,a);if err!=nil{return err}
  rows,err=readPrintBookings(ctx,tx,ids,branchID);return err
 })
 return rows,err
}

func(s *server) staffBooking(_ http.ResponseWriter,r *http.Request,a actor)(any,error){
 if !s.canViewTickets(r.Context(),a){return nil,fail(403,"Không có quyền tra cứu vé")}
 id:=r.PathValue("id");if !validID(id){return nil,fail(400,"Mã đặt vé không hợp lệ")}
 var rows []printBooking
 err:=s.db.RunInTx(r.Context(),nil,func(ctx context.Context,tx bun.Tx)error{
  branchID,err:=printBranch(ctx,tx,r,a);if err!=nil{return err}
  rows,err=readPrintBookings(ctx,tx,[]string{id},branchID);return err
 })
 if err!=nil{return nil,err}
 if len(rows)!=1{return nil,fail(404,"Không tìm thấy đơn đặt vé")};return rows[0],nil
}

func(s *server) lookupPickup(w http.ResponseWriter,r *http.Request,a actor)(any,error){
 if !s.allowed(r.Context(),a,"concession_fulfill")&&!s.canViewTickets(r.Context(),a){return nil,fail(403,"Không có quyền tra cứu mã nhận hàng")}
 var req struct{Code string `json:"code"`}
 if err:=decode(w,r,&req);err!=nil{return nil,err}
 code:=strings.ToLower(strings.TrimSpace(req.Code));if !validID(code){return nil,fail(400,"Mã nhận hàng không hợp lệ")}
 branchID,err:=staffBranch(r.Context(),s.db,r,a);if err!=nil{return nil,err}
 var id string
 if err:=s.db.NewRaw("SELECT o.booking_id FROM concession_orders o JOIN cinema_booking_branches cb ON cb.booking_id=o.booking_id WHERE o.pickup_code=? AND o.total>0 AND cb.branch_id=?",code,branchID).Scan(r.Context(),&id);err!=nil{return nil,err}
 rows,err:=readPrintBookings(r.Context(),s.db,[]string{id},branchID);if err!=nil{return nil,err}
 if len(rows)!=1{return nil,fail(404,"Không tìm thấy đơn")};return rows[0],nil
}

func(s *server) logPrint(w http.ResponseWriter,r *http.Request,a actor)(any,error){
 // Printing is a privileged action distinct from read-only ticket_view.
 var req struct{
  BookingID string `json:"booking_id"`
  TicketIDs []string `json:"ticket_ids"`
  Mode string `json:"print_type"`
 }
 if err:=decode(w,r,&req);err!=nil{return nil,err}
 if !validID(req.BookingID)||len(req.TicketIDs)>100{return nil,fail(400,"Thông tin in không hợp lệ")}
 movie:=req.Mode=="ALL"||req.Mode=="MOVIE"
 food:=req.Mode=="ALL"||req.Mode=="CONCESSION"
 if !movie&&!food||movie&&len(req.TicketIDs)==0||!movie&&len(req.TicketIDs)!=0{return nil,fail(400,"Chế độ in không hợp lệ")}
 seen:=map[string]bool{}
 for _,id:=range req.TicketIDs{if !validID(id)||seen[id]{return nil,fail(400,"Danh sách vé không hợp lệ")};seen[id]=true}
 if req.TicketIDs==nil{req.TicketIDs=[]string{}}
 raw,err:=json.Marshal(req.TicketIDs);if err!=nil{return nil,err}
 var printed printBooking
 err=s.db.RunInTx(r.Context(),nil,func(ctx context.Context,tx bun.Tx)error{
  branchID,err:=printBranch(ctx,tx,r,a);if err!=nil{return err}
  var id string
  if err:=tx.NewRaw("SELECT b.id FROM bookings b JOIN cinema_booking_branches cb ON cb.booking_id=b.id WHERE b.id=? AND cb.branch_id=? FOR UPDATE OF b",req.BookingID,branchID).Scan(ctx,&id);err!=nil{return err}
  rows,err:=readPrintBookings(ctx,tx,[]string{id},branchID);if err!=nil{return err};if len(rows)!=1{return sql.ErrNoRows}
  printed=rows[0]
  if !printed.Paid||printed.BookingStatus!="CONFIRMED"{return fail(409,"Đơn chưa xác nhận thanh toán hoặc đã hủy")}
  if movie{
   var n int
   if err=tx.NewRaw("SELECT count(*) FROM tickets WHERE booking_id=? AND id IN (?)",id,bun.In(req.TicketIDs)).Scan(ctx,&n);err!=nil{return err}
   if n!=len(req.TicketIDs){return fail(400,"Vé không thuộc đơn đặt vé")}
  }
  if food&&(!claimable(printed.Order.Status)||printed.Order.Total<=0||printed.Order.PickupCode==""){return fail(409,"Phiếu bỏng nước chưa sẵn sàng, đã hủy hoặc đã nhận")}
  // The booking row lock serializes first issue and reprints, even for mixed batches.
  first,repeat:=food&&printed.ConcessionRequests==0,food&&printed.ConcessionRequests>0
  prior:=map[string]bool{}
  for _,tid:=range printed.PrintedIDs{prior[tid]=true}
  for _,tid:=range req.TicketIDs{if prior[tid]{repeat=true}else{first=true}}
  var issue,reprint bool
  if err=tx.NewRaw("SELECT cinema_can(?,'ticket_issue'),cinema_can(?,'ticket_reprint')",a.ID,a.ID).Scan(ctx,&issue,&reprint);err!=nil{return err}
  if first&&!issue||repeat&&!reprint{return fail(403,"Chưa có quyền in lần đầu hoặc in lại cho các phiếu đã chọn")}
  _,err=tx.ExecContext(ctx,"INSERT INTO concession_print_logs(booking_id,ticket_ids,print_type,actor_id) VALUES(?,?::jsonb,?,?)",id,string(raw),req.Mode,a.ID)
  return err
 })
 if errors.Is(err,sql.ErrNoRows){return nil,fail(404,"Không tìm thấy đơn đặt vé")}
 return printed,err
}
