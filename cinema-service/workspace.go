package main

import (
 "context"
 "database/sql"
 "errors"
 "net/http"
 "time"

 "github.com/google/uuid"
 "github.com/uptrace/bun"
)

type workspaceAccess struct {
 Role string `json:"-"`
 UserID string `json:"-" bun:"-"`
 ManageInventory bool `json:"manage_inventory"`
 ViewRooms bool `json:"view_rooms"`
 ManageSeats bool `json:"manage_seats"`
 Setup bool `json:"setup"`
 ManageRooms bool `json:"manage_rooms"`
 ManageShowtimes bool `json:"manage_showtimes"`
}
type workspaceBranch struct {
 branchRecord
 workspaceAccess
}
type setupSeat struct {
 bun.BaseModel `bun:"table:cinema_setup_seats"`
 ID string `json:"id" bun:"id,pk"`
 BranchID string `json:"-" bun:"branch_id"`
 RoomID string `json:"room_id" bun:"room_id"`
 RowNumber string `json:"row_number"`
 SeatNumber string `json:"seat_number"`
 SeatType string `json:"seat_type"`
 Status string `json:"status"`
}
type draftMovie struct {
 ID string `json:"id"`
 Title string `json:"title"`
 Duration int `json:"duration"`
 Status string `json:"status"`
}
type draftShowtime struct {
 ID string `json:"id"`
 RoomID string `json:"room_id"`
 RoomNumber int `json:"room_number"`
 MovieID string `json:"movie_id"`
 MovieTitle string `json:"movie_title"`
 StartTime time.Time `json:"start_time"`
 EndTime time.Time `json:"end_time"`
 Format string `json:"format"`
 BasePrice int64 `json:"base_price"`
 Status string `json:"status"`
}
type workspaceData struct {
 Branch branchRecord `json:"branch"`
 Access workspaceAccess `json:"access"`
 Operational bool `json:"operational"`
 CanActivate bool `json:"can_activate"`
 Rooms []existingRoom `json:"rooms"`
 Plans []roomPlan `json:"room_plans"`
 Movies []draftMovie `json:"movies"`
 Showtimes []draftShowtime `json:"showtimes"`
}
func loadAccess(ctx context.Context,tx bun.Tx,userID string)(workspaceAccess,error){
 var a workspaceAccess
 err:=tx.NewRaw(`SELECT r.name AS role,
 cinema_can(u.id,'room_manage') AS manage_rooms,cinema_can(u.id,'room_view') AS view_rooms,
 cinema_can(u.id,'seat_manage') AS manage_seats,cinema_can(u.id,'branch_setup') AS setup,
 cinema_can(u.id,'showtime_manage') AS manage_showtimes,
 (cinema_can(u.id,'stock_manage') OR cinema_can(u.id,'stock_price') OR cinema_can(u.id,'stock_history')) AS manage_inventory
 FROM users u JOIN roles r ON r.id=u.role_id WHERE u.id=? AND upper(u.status)='ACTIVE'`,userID).Scan(ctx,&a)
 if errors.Is(err,sql.ErrNoRows){return a,fail(403,"Tài khoản không hoạt động")}
 if err!=nil{return a,err}
 a.UserID=userID
 if a.Role!="admin"&&(a.Role!="manager_staff"||(!a.ViewRooms&&!a.ManageInventory&&!a.Setup)){return a,fail(403,"Không có quyền quản lý chi nhánh")}
 return a,nil
}
func requireMember(ctx context.Context,tx bun.Tx,userID,branchID string,a workspaceAccess)error{
 // Require actual branch assignment for every non-admin workspace.
 if a.Role=="admin"{return nil}
 var yes bool
 if err:=tx.NewRaw("SELECT EXISTS(SELECT 1 FROM cinema_staff_scope WHERE user_id=? AND branch_id=?)",userID,branchID).Scan(ctx,&yes);err!=nil{return err}
 if !yes{return fail(403,"Bạn không được phân công tại chi nhánh này")}
 return nil
}
func(s *server)workspaces(_ http.ResponseWriter,r *http.Request)(any,error){
 userID,err:=s.userID(r);if err!=nil{return nil,err}
 result:=[]workspaceBranch{}
 err=s.db.RunInTx(r.Context(),&sql.TxOptions{ReadOnly:true,Isolation:sql.LevelRepeatableRead},func(ctx context.Context,tx bun.Tx)error{
  a,err:=loadAccess(ctx,tx,userID);if err!=nil{return err}
  rows:=[]branchRecord{}
  if a.Role=="admin"{err=tx.NewRaw("SELECT "+branchColumns+" FROM cinema_branches ORDER BY code").Scan(ctx,&rows)
  }else{err=tx.NewRaw("SELECT "+branchColumns+" FROM cinema_branches WHERE id IN (SELECT branch_id FROM cinema_staff_scope WHERE user_id=?) ORDER BY code",userID).Scan(ctx,&rows)}
  if err!=nil{return err}
  for _,b:=range rows{if b.Status=="DRAFT"&&a.Role!="admin"&&!a.Setup{continue};result=append(result,workspaceBranch{branchRecord:b,workspaceAccess:a})}
  return nil
 });return result,err
}
type workspaceHandler func(context.Context,bun.Tx,branchRecord,workspaceAccess,http.ResponseWriter,*http.Request)(any,error)
// Writes serialize with admin assignment edits via the same branch row lock.
func(s *server)workspace(writeAccess string,h workspaceHandler)handler{
 return func(w http.ResponseWriter,r *http.Request)(any,error){
  userID,err:=s.userID(r);if err!=nil{return nil,err}
  id:=r.PathValue("branch");if !validID(id){return nil,fail(400,"Mã chi nhánh không hợp lệ")}
  var result any
  var opts *sql.TxOptions
  if writeAccess==""{opts=&sql.TxOptions{ReadOnly:true,Isolation:sql.LevelRepeatableRead}}
  err=s.db.RunInTx(r.Context(),opts,func(ctx context.Context,tx bun.Tx)error{
   var b branchRecord
   q:="SELECT "+branchColumns+" FROM cinema_branches WHERE id=?"
   if writeAccess!=""{q+=" FOR UPDATE"}
   if err:=tx.NewRaw(q,id).Scan(ctx,&b);err!=nil{return err}
   a,err:=loadAccess(ctx,tx,userID);if err!=nil{return err}
   if err:=requireMember(ctx,tx,userID,id,a);err!=nil{return err}
   if b.Status=="DRAFT"&&!a.Setup&&(a.Role!="admin"||writeAccess!=""&&writeAccess!="activate"){return fail(403,"Chưa có quyền thiết lập rạp nháp")}
   if writeAccess!=""{
    operational:=writeAccess=="live_rooms"||writeAccess=="live_showtimes"
    if writeAccess=="operate_seats"{
     if !a.ManageSeats||b.Status!="ACTIVE"{return fail(403,"Không được quản lý ghế tại rạp này")}
     if _,err:=tx.ExecContext(ctx,"SELECT cinema_begin_operations(?,?,?)",b.ID,a.UserID,"seat_manage");err!=nil{return err}
    }else if writeAccess=="operate_rooms"||writeAccess=="operate_showtimes"{
     if err:=authorizeOperation(ctx,tx,b,a,writeAccess=="operate_showtimes",true);err!=nil{return err}
    }else if writeAccess=="activate"{
     if a.Role!="admin"{return fail(403,"Chỉ Admin được kích hoạt")}
    }else if operational{
     if b.Status!="DRAFT"{return fail(409,"Chi nhánh đã mở bán. Hãy sử dụng các trang quản lý phòng, ghế và lịch chiếu.")}
     var promoted bool
     if err:=tx.NewRaw("SELECT EXISTS(SELECT 1 FROM cinema_branch_promotions WHERE branch_id=? AND completed_at IS NOT NULL)",id).Scan(ctx,&promoted);err!=nil{return err}
     if !promoted{return fail(409,"Cần chuyển dữ liệu vận hành trước")}
    }else if (id==legacyID||b.Status!="DRAFT")&&writeAccess!="inventory"{return fail(409,"Chỉ thiết lập cấu hình tại chi nhánh đang chuẩn bị")}
    if (writeAccess=="live_rooms"&&!a.ManageSeats)||(writeAccess=="live_showtimes"&&!a.ManageShowtimes){return fail(403,"Không có quyền quản lý vận hành")}
    if writeAccess=="rooms"&&r.Method=="PATCH"&&!a.ManageSeats{return fail(403,"Chưa có quyền quản lý ghế")}
    if (writeAccess=="rooms"&&r.Method!="PATCH"&&!a.ManageRooms)||(writeAccess=="showtimes"&&!a.ManageShowtimes)||(writeAccess=="inventory"&&!a.ManageInventory)||(writeAccess=="prepare"&&a.Role!="admin"){return fail(403,"Không có quyền thực hiện chức năng này")}
    if writeAccess=="rooms"||writeAccess=="showtimes"{if err:=requireUnsealed(ctx,tx,id);err!=nil{return err}}
   }
   result,err=h(ctx,tx,b,a,w,r)
   if d,ok:=result.(workspaceData);ok{
    if !a.ViewRooms||b.Status=="DRAFT"&&!a.Setup{d.Rooms=[]existingRoom{};d.Plans=[]roomPlan{}}
    if !a.ManageShowtimes||b.Status=="DRAFT"&&!a.Setup{d.Showtimes=[]draftShowtime{};d.Movies=[]draftMovie{}}
    result=d
   }
   return err
  });return result,err
 }
}
func workspaceDetail(ctx context.Context,tx bun.Tx,b branchRecord,a workspaceAccess,_ http.ResponseWriter,_ *http.Request)(any,error){
 d:=workspaceData{Branch:b,Access:a,CanActivate:a.Role=="admin"&&b.Status=="DRAFT",Rooms:[]existingRoom{},Plans:[]roomPlan{},Movies:[]draftMovie{},Showtimes:[]draftShowtime{}}
 if b.Status=="ACTIVE"{
  err:=tx.NewRaw("SELECT r.id,r.room_number,r.room_type,r.capacity,r.status,(SELECT count(*) FROM seats s WHERE s.room_id=r.id) AS actual_seats FROM rooms r JOIN cinema_room_branches m ON m.room_id=r.id WHERE m.branch_id=? ORDER BY r.room_number",b.ID).Scan(ctx,&d.Rooms)
  return d,err
 }
 var promoted bool
 if err:=tx.NewRaw("SELECT EXISTS(SELECT 1 FROM cinema_branch_promotions WHERE branch_id=? AND completed_at IS NOT NULL)",b.ID).Scan(ctx,&promoted);err!=nil{return nil,err}
 if promoted{
  d.Operational=true
  if err:=tx.NewRaw("SELECT id,title,duration,status FROM movies WHERE status IN ('SHOWING','UPCOMING') AND duration BETWEEN 1 AND 600 ORDER BY title,id").Scan(ctx,&d.Movies);err!=nil{return nil,err}
  if err:=tx.NewRaw("SELECT r.id,r.room_number,r.room_type,r.capacity,r.status,(SELECT count(*) FROM seats s WHERE s.room_id=r.id) AS actual_seats FROM rooms r WHERE r.branch_id=? ORDER BY r.room_number",b.ID).Scan(ctx,&d.Rooms);err!=nil{return nil,err}
  if err:=tx.NewRaw("SELECT st.id,st.room_id,r.room_number,st.movie_id,m.title AS movie_title,st.start_time,st.end_time,st.format,st.base_price::bigint AS base_price,st.status FROM showtimes st JOIN rooms r ON r.id=st.room_id JOIN movies m ON m.id=st.movie_id WHERE r.branch_id=? ORDER BY st.start_time,st.id",b.ID).Scan(ctx,&d.Showtimes);err!=nil{return nil,err}
  return d,nil
 }
 if err:=tx.NewRaw("SELECT r.id,r.room_number,r.room_type,r.capacity,'READY' AS status,(SELECT count(*) FROM cinema_setup_seats s WHERE s.branch_id=r.branch_id AND s.room_id=r.id) AS actual_seats FROM cinema_setup_rooms r WHERE r.branch_id=? ORDER BY r.room_number",b.ID).Scan(ctx,&d.Rooms);err!=nil{return nil,err}
 if err:=tx.NewRaw("SELECT room_number,room_type,capacity FROM cinema_room_plans WHERE branch_id=? ORDER BY room_number",b.ID).Scan(ctx,&d.Plans);err!=nil{return nil,err}
 if err:=tx.NewRaw("SELECT id,title,duration,status FROM movies WHERE status IN ('SHOWING','UPCOMING') AND duration BETWEEN 1 AND 600 ORDER BY title,id").Scan(ctx,&d.Movies);err!=nil{return nil,err}
 if err:=tx.NewRaw("SELECT st.id,st.room_id,r.room_number,st.movie_id,m.title AS movie_title,st.start_time,st.end_time,st.format,st.base_price FROM cinema_setup_showtimes st JOIN cinema_setup_rooms r ON r.id=st.room_id AND r.branch_id=st.branch_id JOIN movies m ON m.id=st.movie_id WHERE st.branch_id=? ORDER BY st.start_time,st.id",b.ID).Scan(ctx,&d.Showtimes);err!=nil{return nil,err}
 return d,nil
}
func createSetupRoom(ctx context.Context,tx bun.Tx,b branchRecord,_ workspaceAccess,w http.ResponseWriter,r *http.Request)(any,error){
 var p roomPlan
 if err:=decode(w,r,&p);err!=nil{return nil,err};if err:=validatePlan(p);err!=nil{return nil,err}
 var existing existingRoom
 err:=tx.NewRaw("SELECT r.id,r.room_number,r.room_type,r.capacity,'READY' AS status,(SELECT count(*) FROM cinema_setup_seats s WHERE s.room_id=r.id AND s.branch_id=r.branch_id) AS actual_seats FROM cinema_setup_rooms r WHERE r.branch_id=? AND r.room_number=?",b.ID,p.RoomNumber).Scan(ctx,&existing)
 if err==nil{
  if existing.RoomType==p.RoomType&&existing.Capacity==p.Capacity&&existing.ActualSeats==p.Capacity{return existing,nil}
  return nil,fail(409,"Số phòng đã tồn tại với cấu hình khác")
 }
 if !errors.Is(err,sql.ErrNoRows){return nil,err}
 var plan roomPlan
 err=tx.NewRaw("SELECT room_number,room_type,capacity FROM cinema_room_plans WHERE branch_id=? AND room_number=?",b.ID,p.RoomNumber).Scan(ctx,&plan)
 if err!=nil&&!errors.Is(err,sql.ErrNoRows){return nil,err}
 if err==nil&&(p.RoomType!=plan.RoomType||p.Capacity!=plan.Capacity){return nil,fail(409,"Phòng có kế hoạch khác; hãy cập nhật kế hoạch trước")}
 positions,err:=BuildSeatLayout(p.RoomType,p.Capacity);if err!=nil{return nil,err}
 id:=uuid.NewString()
 if _,err:=tx.ExecContext(ctx,"INSERT INTO cinema_setup_rooms(id,branch_id,room_number,room_type,capacity) VALUES(?,?,?,?,?)",id,b.ID,p.RoomNumber,p.RoomType,p.Capacity);err!=nil{return nil,err}
 seats:=make([]setupSeat,0,len(positions))
 for _,pos:=range positions{seats=append(seats,setupSeat{ID:uuid.NewString(),BranchID:b.ID,RoomID:id,RowNumber:pos.Row,SeatNumber:pos.Number,SeatType:pos.Type,Status:"AVAILABLE"})}
 if _,err:=tx.NewInsert().Model(&seats).Exec(ctx);err!=nil{return nil,err}
 var count int
 if err:=tx.NewRaw("SELECT count(*) FROM cinema_setup_seats WHERE branch_id=? AND room_id=?",b.ID,id).Scan(ctx,&count);err!=nil{return nil,err}
 if count!=p.Capacity{return nil,fail(500,"Số ghế không khớp sức chứa")}
 if _,err:=tx.ExecContext(ctx,"DELETE FROM cinema_room_plans WHERE branch_id=? AND room_number=?",b.ID,p.RoomNumber);err!=nil{return nil,err}
 return existingRoom{ID:id,RoomNumber:p.RoomNumber,RoomType:p.RoomType,Capacity:p.Capacity,ActualSeats:count,Status:"READY"},nil
}
func workspaceSeats(ctx context.Context,tx bun.Tx,b branchRecord,a workspaceAccess,_ http.ResponseWriter,r *http.Request)(any,error){
 if !a.ManageSeats||b.Status=="DRAFT"&&!a.Setup{return nil,fail(403,"Không có quyền quản lý ghế")}
 id:=r.PathValue("room");if !validID(id){return nil,fail(400,"Mã phòng không hợp lệ")}
 var exists bool
 var err error
 seats:=[]setupSeat{}
 var promoted bool
 if b.ID!=legacyID{
  if err:=tx.NewRaw("SELECT EXISTS(SELECT 1 FROM cinema_branch_promotions WHERE branch_id=? AND completed_at IS NOT NULL)",b.ID).Scan(ctx,&promoted);err!=nil{return nil,err}
 }
 if b.ID==legacyID||promoted{
  err=tx.NewRaw("SELECT EXISTS(SELECT 1 FROM cinema_room_branches WHERE branch_id=? AND room_id=?)",b.ID,id).Scan(ctx,&exists)
  if err!=nil{return nil,err};if !exists{return nil,fail(404,"Không tìm thấy phòng trong chi nhánh")}
  err=tx.NewRaw("SELECT id,room_id,row_number,seat_number,seat_type,status FROM seats WHERE room_id=? ORDER BY length(row_number),row_number,seat_number",id).Scan(ctx,&seats)
 }else{
  err=tx.NewRaw("SELECT EXISTS(SELECT 1 FROM cinema_setup_rooms WHERE branch_id=? AND id=?)",b.ID,id).Scan(ctx,&exists)
  if err!=nil{return nil,err};if !exists{return nil,fail(404,"Không tìm thấy phòng trong chi nhánh")}
  err=tx.NewRaw("SELECT id,room_id,row_number,seat_number,seat_type,status FROM cinema_setup_seats WHERE branch_id=? AND room_id=? ORDER BY length(row_number),row_number,seat_number",b.ID,id).Scan(ctx,&seats)
 }
 return seats,err
}
func updateSetupSeat(ctx context.Context,tx bun.Tx,b branchRecord,_ workspaceAccess,w http.ResponseWriter,r *http.Request)(any,error){
 id,room:=r.PathValue("seat"),r.PathValue("room")
 if !validID(id)||!validID(room){return nil,fail(400,"Mã phòng hoặc ghế không hợp lệ")}
 var in struct{Status string `json:"status"`}
 if err:=decode(w,r,&in);err!=nil{return nil,err}
 switch in.Status{case "AVAILABLE","MAINTENANCE","BLOCKED":default:return nil,fail(400,"Trạng thái ghế không hợp lệ")}
 res,err:=tx.ExecContext(ctx,"UPDATE cinema_setup_seats SET status=? WHERE branch_id=? AND room_id=? AND id=?",in.Status,b.ID,room,id)
 if err!=nil{return nil,err};n,err:=res.RowsAffected();if err!=nil{return nil,err};if n!=1{return nil,fail(404,"Không tìm thấy ghế trong phòng của chi nhánh")}
 return true,nil
}
type scheduleInput struct{
 RoomID string `json:"room_id"`
 MovieID string `json:"movie_id"`
 StartTime time.Time `json:"start_time"`
 Format string `json:"format"`
 BasePrice int64 `json:"base_price"`
}
func validateSchedule(in scheduleInput,now time.Time)error{
 if !validID(in.RoomID)||!validID(in.MovieID)||!in.StartTime.After(now)||in.StartTime.Second()!=0||in.StartTime.Nanosecond()!=0||in.BasePrice<1||in.BasePrice>10000000{return fail(400,"Phòng, phim, giờ chiếu hoặc giá vé không hợp lệ")}
 switch in.Format{case "2D","3D","IMAX":return nil}
 return fail(400,"Định dạng chiếu không hợp lệ")
}
func createDraftShowtime(ctx context.Context,tx bun.Tx,b branchRecord,_ workspaceAccess,w http.ResponseWriter,r *http.Request)(any,error){
 var in scheduleInput
 if err:=decode(w,r,&in);err!=nil{return nil,err};if err:=validateSchedule(in,time.Now());err!=nil{return nil,err}
 var room existingRoom
 if err:=tx.NewRaw("SELECT id,room_number,room_type,capacity,(SELECT count(*) FROM cinema_setup_seats s WHERE s.room_id=r.id AND s.branch_id=r.branch_id) AS actual_seats FROM cinema_setup_rooms r WHERE branch_id=? AND id=?",b.ID,in.RoomID).Scan(ctx,&room);err!=nil{return nil,err}
 if room.ActualSeats!=room.Capacity{return nil,fail(409,"Phòng chưa đủ ghế")}
 var available bool
 if err:=tx.NewRaw("SELECT EXISTS(SELECT 1 FROM cinema_setup_seats WHERE branch_id=? AND room_id=? AND status='AVAILABLE')",b.ID,room.ID).Scan(ctx,&available);err!=nil{return nil,err}
 if !available{return nil,fail(409,"Phòng không còn ghế khả dụng")}
 if (room.RoomType=="IMAX")!=(in.Format=="IMAX"){return nil,fail(400,"Định dạng IMAX phải khớp loại phòng")}
 var movie draftMovie
 if err:=tx.NewRaw("SELECT id,title,duration,status FROM movies WHERE id=? AND status IN ('SHOWING','UPCOMING') AND duration BETWEEN 1 AND 600",in.MovieID).Scan(ctx,&movie);err!=nil{return nil,err}
 end:=in.StartTime.Add(time.Duration(movie.Duration)*time.Minute)
 var overlap bool
 if err:=tx.NewRaw("SELECT EXISTS(SELECT 1 FROM cinema_setup_showtimes WHERE branch_id=? AND room_id=? AND start_time < ? AND end_time + interval '15 minutes' > ?)",b.ID,in.RoomID,end.Add(15*time.Minute),in.StartTime).Scan(ctx,&overlap);err!=nil{return nil,err}
 if overlap{return nil,fail(409,"Trùng giờ chiếu hoặc chưa đủ 15 phút chuyển suất")}
 st:=draftShowtime{ID:uuid.NewString(),RoomID:room.ID,RoomNumber:room.RoomNumber,MovieID:movie.ID,MovieTitle:movie.Title,StartTime:in.StartTime,EndTime:end,Format:in.Format,BasePrice:in.BasePrice}
 _,err:=tx.ExecContext(ctx,"INSERT INTO cinema_setup_showtimes(id,branch_id,room_id,movie_id,start_time,end_time,format,base_price) VALUES(?,?,?,?,?,?,?,?)",st.ID,b.ID,st.RoomID,st.MovieID,st.StartTime,st.EndTime,st.Format,st.BasePrice)
 return st,err
}
func removeDraftShowtime(ctx context.Context,tx bun.Tx,b branchRecord,_ workspaceAccess,_ http.ResponseWriter,r *http.Request)(any,error){
 id:=r.PathValue("showtime");if !validID(id){return nil,fail(400,"Mã lịch chiếu không hợp lệ")}
 res,err:=tx.ExecContext(ctx,"DELETE FROM cinema_setup_showtimes WHERE branch_id=? AND id=?",b.ID,id)
 if err!=nil{return nil,err};n,err:=res.RowsAffected();if err!=nil{return nil,err};if n!=1{return nil,fail(404,"Không tìm thấy lịch nháp trong chi nhánh")}
 return true,nil
}
