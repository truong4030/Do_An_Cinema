package main

import(
 "context"
 "database/sql"
 "errors"
 "net/http"
 "time"
 "github.com/google/uuid"
 "github.com/uptrace/bun"
)

type activationState struct{
 BranchID string `json:"branch_id"`
 Status string `json:"status"`
 Blockers []string `json:"blockers"`
 CanActivate bool `json:"can_activate"`
 ActivatedAt *time.Time `json:"activated_at"`
}
func activationDetail(ctx context.Context,tx bun.Tx,b branchRecord,a workspaceAccess,_ http.ResponseWriter,_ *http.Request)(any,error){
 if a.Role!="admin"{return nil,fail(403,"Chỉ Admin được kiểm tra kích hoạt")}
 d:=activationState{BranchID:b.ID,Status:b.Status,Blockers:[]string{}}
 if b.Status=="ACTIVE"{
  err:=tx.NewRaw("SELECT (SELECT activated_at FROM cinema_branch_activations WHERE branch_id=?)",b.ID).Scan(ctx,&d.ActivatedAt)
  return d,err
 }
 // Expand array to rows, avoiding driver-specific PostgreSQL array parsing.
 if err:=tx.NewRaw("SELECT unnest(cinema_activation_blockers(?))",b.ID).Scan(ctx,&d.Blockers);err!=nil{return nil,err}
 d.CanActivate=len(d.Blockers)==0
 return d,nil
}
func activateBranch(ctx context.Context,tx bun.Tx,b branchRecord,a workspaceAccess,w http.ResponseWriter,r *http.Request)(any,error){
 if a.Role!="admin"{return nil,fail(403,"Chỉ Admin được kích hoạt")}
 var in struct{Code string `json:"code"`}
 if err:=decode(w,r,&in);err!=nil{return nil,err}
 if in.Code!=b.Code{return nil,fail(400,"Nhập đúng mã chi nhánh để xác nhận")}
 if b.Status=="ACTIVE"{return activationDetail(ctx,tx,b,a,w,r)}
 v,err:=activationDetail(ctx,tx,b,a,w,r);if err!=nil{return nil,err}
 d:=v.(activationState);if !d.CanActivate{return nil,fail(409,d.Blockers[0])}
 if _,err=tx.ExecContext(ctx,"SELECT cinema_activate_branch(?,?)",b.ID,a.UserID);err!=nil{return nil,err}
 b.Status="ACTIVE"
 return activationDetail(ctx,tx,b,a,w,r)
}

func createOperationalShowtime(ctx context.Context,tx bun.Tx,b branchRecord,_ workspaceAccess,w http.ResponseWriter,r *http.Request)(any,error){
 var in scheduleInput
 if err:=decode(w,r,&in);err!=nil{return nil,err}
 if err:=validateSchedule(in,time.Now());err!=nil{return nil,err}
 if in.BasePrice%2!=0{return nil,fail(400,"Giá cơ bản phải là số nguyên chẵn (VNĐ)")}
 var room existingRoom
 if err:=tx.NewRaw("SELECT id,room_number,room_type,capacity,status,(SELECT count(*) FROM seats s WHERE s.room_id=r.id) AS actual_seats FROM rooms r WHERE branch_id=? AND id=? FOR SHARE",b.ID,in.RoomID).Scan(ctx,&room);err!=nil{return nil,err}
 if room.ActualSeats!=room.Capacity||(b.Status=="ACTIVE"&&room.Status!="ACTIVE")||(b.Status=="DRAFT"&&room.Status!="INACTIVE"){return nil,fail(409,"Phòng chưa sẵn sàng")}
 if (room.RoomType=="IMAX")!=(in.Format=="IMAX"){return nil,fail(400,"Định dạng IMAX phải khớp loại phòng")}
 var movie draftMovie
 if err:=tx.NewRaw("SELECT id,title,duration,status FROM movies WHERE id=? AND status IN ('SHOWING','UPCOMING') AND duration BETWEEN 1 AND 600 FOR SHARE",in.MovieID).Scan(ctx,&movie);err!=nil{return nil,err}
 end:=in.StartTime.Add(time.Duration(movie.Duration)*time.Minute)
 var available bool
 if err:=tx.NewRaw("SELECT EXISTS(SELECT 1 FROM seats WHERE room_id=? AND status='AVAILABLE')",room.ID).Scan(ctx,&available);err!=nil{return nil,err}
 if !available{return nil,fail(409,"Phòng không còn ghế khả dụng")}
 id:=r.PathValue("showtime")
 if id!=""{
  var editable bool
  if err:=tx.NewRaw(`SELECT st.status='SCHEDULED' AND st.start_time>clock_timestamp()
    AND NOT EXISTS(SELECT 1 FROM bookings WHERE showtime_id=st.id)
    AND NOT EXISTS(SELECT 1 FROM tickets WHERE showtime_id=st.id)
    FROM showtimes st JOIN rooms r ON r.id=st.room_id WHERE st.id=? AND r.branch_id=? FOR UPDATE OF st`,id,b.ID).Scan(ctx,&editable);err!=nil{return nil,err}
  if !editable{return nil,fail(409,"Chỉ được sửa suất chưa bắt đầu, chưa hủy và chưa có giao dịch")}
 }
 var overlap bool
 if err:=tx.NewRaw("SELECT EXISTS(SELECT 1 FROM showtimes WHERE room_id=? AND id<>? AND status IN ('PREPARED','SCHEDULED','ONGOING') AND start_time<? AND end_time+interval '15 minutes'>?)",room.ID,id,end.Add(15*time.Minute),in.StartTime).Scan(ctx,&overlap);err!=nil{return nil,err}
 if overlap{return nil,fail(409,"Trùng lịch hoặc chưa đủ 15 phút chuyển suất")}
 status:="PREPARED";if b.Status=="ACTIVE"{status="SCHEDULED"}
 if id!=""{
  _,err:=tx.ExecContext(ctx,"UPDATE showtimes SET room_id=?,movie_id=?,start_time=?,end_time=?,format=?,base_price=?,updated_at=now() WHERE id=?",room.ID,movie.ID,in.StartTime,end,in.Format,in.BasePrice,id)
  return map[string]any{"id":id,"status":status},err
 }
 id=uuid.NewString()
 _,err:=tx.ExecContext(ctx,"INSERT INTO showtimes(id,room_id,movie_id,start_time,end_time,format,base_price,status) VALUES(?,?,?,?,?,?,?,?)",id,room.ID,movie.ID,in.StartTime,end,in.Format,in.BasePrice,status)
 return map[string]any{"id":id,"status":status},err
}
func cancelOperationalShowtime(ctx context.Context,tx bun.Tx,b branchRecord,_ workspaceAccess,_ http.ResponseWriter,r *http.Request)(any,error){
 id:=r.PathValue("showtime");if !validID(id){return nil,fail(400,"Mã suất chiếu không hợp lệ")}
 var status string
 var start time.Time
 err:=tx.NewRaw("SELECT st.status,st.start_time FROM showtimes st JOIN rooms r ON r.id=st.room_id WHERE st.id=? AND r.branch_id=? FOR UPDATE OF st",id,b.ID).Scan(ctx,&status,&start)
 if err!=nil{return nil,err}
 if status=="CANCELED"{return true,nil}
 if b.Status=="ACTIVE"&&!start.After(time.Now()){return nil,fail(409,"Không được hủy suất đã bắt đầu")}
 if status!="PREPARED"&&status!="SCHEDULED"{return nil,fail(409,"Không thể hủy suất chiếu này")}
 var exists bool
 if err=tx.NewRaw("SELECT EXISTS(SELECT 1 FROM bookings WHERE showtime_id=?) OR EXISTS(SELECT 1 FROM tickets WHERE showtime_id=?)",id,id).Scan(ctx,&exists);err!=nil{return nil,err}
 if exists{return nil,fail(409,"Suất chiếu đã có giao dịch; không được hủy hoặc sửa lịch")}
 _,err=tx.ExecContext(ctx,"UPDATE showtimes SET status='CANCELED',updated_at=now() WHERE id=?",id)
 return true,err
}
func operationalSeatStatus(ctx context.Context,tx bun.Tx,b branchRecord,_ workspaceAccess,w http.ResponseWriter,r *http.Request)(any,error){
 id,room:=r.PathValue("seat"),r.PathValue("room")
 if !validID(id)||!validID(room){return nil,fail(400,"Mã phòng hoặc ghế không hợp lệ")}
 var in struct{Status string `json:"status"`}
 if err:=decode(w,r,&in);err!=nil{return nil,err}
 switch in.Status{case "AVAILABLE","MAINTENANCE","BLOCKED":default:return nil,fail(400,"Trạng thái ghế không hợp lệ")}
 var current string
 err:=tx.NewRaw("SELECT s.status FROM seats s JOIN rooms r ON r.id=s.room_id WHERE s.id=? AND r.id=? AND r.branch_id=? FOR UPDATE OF s",id,room,b.ID).Scan(ctx,&current)
 if errors.Is(err,sql.ErrNoRows){return nil,fail(404,"Không tìm thấy ghế")};if err!=nil{return nil,err}
 if current==in.Status{return true,nil}
 var busy bool
 if err=tx.NewRaw(`SELECT EXISTS(SELECT 1 FROM booking_seats x JOIN bookings b ON b.id=x.booking_id JOIN showtimes st ON st.id=b.showtime_id WHERE x.seat_id=? AND b.status IN ('PENDING','CONFIRMED') AND st.end_time>now()) OR EXISTS(SELECT 1 FROM tickets t JOIN showtimes st ON st.id=t.showtime_id WHERE t.seat_id=? AND st.end_time>now())`,id,id).Scan(ctx,&busy);err!=nil{return nil,err}
 if busy{return nil,fail(409,"Ghế đang có giao dịch trong suất chiếu chưa kết thúc")}
 _,err=tx.ExecContext(ctx,"UPDATE seats SET status=?,updated_at=now() WHERE id=?",in.Status,id)
 return true,err
}
