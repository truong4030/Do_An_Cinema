package main

import (
 "context"
 "database/sql"
 "net/http"
 "strconv"
 "time"

 "github.com/uptrace/bun"
)

type preparationStatus struct {
 Prepared bool `json:"prepared"`
 Promoted bool `json:"promoted"`
 PromotedAt *time.Time `json:"promoted_at"`
 CanPromote bool `json:"can_promote"`
 PreparedAt *time.Time `json:"prepared_at"`
 PreparedBy string `json:"prepared_by"`
 CanPrepare bool `json:"can_prepare"`
 CanManage bool `json:"can_manage"`
 Rooms int `json:"rooms"`
 Seats int `json:"seats"`
 FutureShowtimes int `json:"future_showtimes"`
 Staff int `json:"staff"`
 EnabledProducts int `json:"enabled_products"`
 Blockers []string `json:"blockers"`
 Warnings []string `json:"warnings"`
}

func requireUnsealed(ctx context.Context,tx bun.Tx,id string)error{
 var sealed bool
 if err:=tx.NewRaw("SELECT EXISTS(SELECT 1 FROM cinema_branch_preparations WHERE branch_id=?)",id).Scan(ctx,&sealed);err!=nil{return err}
 if sealed{return fail(409,"Cấu hình đã được xác nhận. Quản trị viên cần mở lại trước khi chỉnh sửa.")}
 return nil
}

func readPreparation(ctx context.Context,tx bun.Tx,b branchRecord,a workspaceAccess)(preparationStatus,error){
 d:=preparationStatus{Blockers:[]string{},Warnings:[]string{},CanManage:a.Role=="admin"&&b.ID!=legacyID&&b.Status=="DRAFT"}
 if b.ID==legacyID||b.Status!="DRAFT"{return d,fail(409,"Chỉ kiểm tra chuẩn bị tại chi nhánh DRAFT")}
 err:=tx.NewRaw(`SELECT EXISTS(SELECT 1 FROM cinema_branch_preparations WHERE branch_id=?) AS prepared,
  (SELECT prepared_at FROM cinema_branch_preparations WHERE branch_id=?) AS prepared_at,
  coalesce((SELECT prepared_by FROM cinema_branch_preparations WHERE branch_id=?),'') AS prepared_by,
  (SELECT count(*) FROM cinema_setup_rooms WHERE branch_id=?) AS rooms,
  (SELECT count(*) FROM cinema_setup_seats WHERE branch_id=?) AS seats,
  (SELECT count(*) FROM cinema_setup_showtimes WHERE branch_id=? AND start_time>now()) AS future_showtimes,
  (SELECT count(*) FROM cinema_staff_scope sa JOIN users u ON u.id=sa.user_id JOIN roles r ON r.id=u.role_id WHERE sa.branch_id=? AND upper(u.status)='ACTIVE' AND r.name IN ('manager_staff','ticket_staff')) AS staff,
  (SELECT count(*) FROM cinema_setup_inventory WHERE branch_id=? AND enabled AND stock>0) AS enabled_products`,
  b.ID,b.ID,b.ID,b.ID,b.ID,b.ID,b.ID,b.ID).Scan(ctx,&d)
 if err!=nil{return d,err}
 var promoted struct{Promoted bool; PromotedAt *time.Time}
 if err:=tx.NewRaw("SELECT EXISTS(SELECT 1 FROM cinema_branch_promotions WHERE branch_id=? AND completed_at IS NOT NULL) AS promoted,(SELECT completed_at FROM cinema_branch_promotions WHERE branch_id=?) AS promoted_at",b.ID,b.ID).Scan(ctx,&promoted);err!=nil{return d,err}
 d.Promoted,d.PromotedAt=promoted.Promoted,promoted.PromotedAt
 if d.Promoted{
  if err:=tx.NewRaw("SELECT count(*) FROM showtimes st JOIN rooms r ON r.id=st.room_id WHERE r.branch_id=? AND st.status='PREPARED' AND st.start_time>now()",b.ID).Scan(ctx,&d.FutureShowtimes);err!=nil{return d,err}
  // The original setup remains historical; operational readiness now uses physical rows.
  if err:=tx.NewRaw("SELECT unnest(cinema_activation_blockers(?))",b.ID).Scan(ctx,&d.Blockers);err!=nil{return d,err}
  return d,nil
 }
 if d.Rooms==0{d.Blockers=append(d.Blockers,"Chưa khởi tạo phòng chiếu.")}
 if d.FutureShowtimes==0{d.Blockers=append(d.Blockers,"Chưa có suất chiếu tương lai.")}
 checks:=[]struct{sql,message string}{
  {"SELECT EXISTS(SELECT 1 FROM cinema_room_plans WHERE branch_id=?)","Còn kế hoạch phòng chưa khởi tạo."},
  {"SELECT EXISTS(SELECT 1 FROM cinema_setup_rooms r WHERE r.branch_id=? AND (r.capacity<>(SELECT count(*) FROM cinema_setup_seats s WHERE s.room_id=r.id AND s.branch_id=r.branch_id) OR NOT EXISTS(SELECT 1 FROM cinema_setup_seats s WHERE s.room_id=r.id AND s.branch_id=r.branch_id AND s.status='AVAILABLE')))","Có phòng thiếu ghế hoặc không còn ghế khả dụng."},
  {"SELECT EXISTS(SELECT 1 FROM cinema_setup_showtimes st JOIN movies m ON m.id=st.movie_id JOIN cinema_setup_rooms r ON r.id=st.room_id AND r.branch_id=st.branch_id WHERE st.branch_id=? AND (st.start_time<=now() OR m.status NOT IN ('SHOWING','UPCOMING') OR m.duration NOT BETWEEN 1 AND 600 OR st.end_time<>st.start_time+m.duration*interval '1 minute' OR (r.room_type='IMAX')<>(st.format='IMAX')))","Có suất đã qua giờ, phim không hợp lệ, sai thời lượng hoặc định dạng."},
  {"SELECT EXISTS(SELECT 1 FROM cinema_setup_showtimes a JOIN cinema_setup_showtimes b ON a.branch_id=b.branch_id AND a.room_id=b.room_id AND a.id<b.id WHERE a.branch_id=? AND a.start_time<b.end_time+interval '15 minutes' AND b.start_time<a.end_time+interval '15 minutes')","Có lịch trùng phòng hoặc không đủ 15 phút chuyển suất."},
  {"SELECT EXISTS(SELECT 1 FROM cinema_setup_rooms d JOIN rooms l ON l.id=d.id WHERE d.branch_id=?)","ID phòng xung đột dữ liệu vận hành."},
  {"SELECT EXISTS(SELECT 1 FROM cinema_setup_seats d JOIN seats l ON l.id=d.id WHERE d.branch_id=?)","ID ghế xung đột dữ liệu vận hành."},
  {"SELECT EXISTS(SELECT 1 FROM cinema_setup_showtimes d JOIN showtimes l ON l.id=d.id WHERE d.branch_id=?)","ID suất chiếu xung đột dữ liệu vận hành."},
 }
 if d.Promoted{checks=checks[:len(checks)-3]}
 for _,c:=range checks{var bad bool;if err:=tx.NewRaw(c.sql,b.ID).Scan(ctx,&bad);err!=nil{return d,err};if bad{d.Blockers=append(d.Blockers,c.message)}}
 if d.Staff==0{d.Warnings=append(d.Warnings,"Chưa phân công nhân viên đang hoạt động.")}
 if d.EnabledProducts==0{d.Warnings=append(d.Warnings,"Chưa có sản phẩm bỏng nước sẵn hàng.")}
 d.CanPrepare=d.CanManage&&!d.Prepared&&!d.Promoted&&len(d.Blockers)==0
 d.CanPromote=d.CanManage&&d.Prepared&&!d.Promoted&&len(d.Blockers)==0
 return d,nil
}
func preparationDetail(ctx context.Context,tx bun.Tx,b branchRecord,a workspaceAccess,_ http.ResponseWriter,_ *http.Request)(any,error){
 if !a.Setup||!a.ManageRooms&&!a.ManageSeats&&!a.ManageShowtimes{return nil,fail(403,"Không có quyền kiểm tra cấu hình phòng hoặc lịch chiếu")}
 return readPreparation(ctx,tx,b,a)
}
func prepareWorkspace(ctx context.Context,tx bun.Tx,b branchRecord,a workspaceAccess,_ http.ResponseWriter,_ *http.Request)(any,error){
 if a.Role!="admin"{return nil,fail(403,"Chỉ quản trị viên được xác nhận chuẩn bị")}
 d,err:=readPreparation(ctx,tx,b,a);if err!=nil{return nil,err}
 if len(d.Blockers)!=0{return nil,fail(409,d.Blockers[0])}
 if d.Prepared{return d,nil}
 if _,err=tx.ExecContext(ctx,"INSERT INTO cinema_branch_preparations(branch_id,prepared_by) VALUES(?,?)",b.ID,a.UserID);err!=nil{return nil,err}
 return readPreparation(ctx,tx,b,a)
}
func reopenWorkspace(ctx context.Context,tx bun.Tx,b branchRecord,a workspaceAccess,_ http.ResponseWriter,_ *http.Request)(any,error){
 if a.Role!="admin"{return nil,fail(403,"Chỉ quản trị viên được mở lại cấu hình")}
 d,err:=readPreparation(ctx,tx,b,a);if err!=nil{return nil,err}
 if d.Promoted{return nil,fail(409,"Đã chuyển dữ liệu vận hành; không thể mở lại cấu hình ở giai đoạn này")}
 if _,err:=tx.ExecContext(ctx,"DELETE FROM cinema_branch_preparations WHERE branch_id=?",b.ID);err!=nil{return nil,err}
 return readPreparation(ctx,tx,b,a)
}

func promoteWorkspace(ctx context.Context,tx bun.Tx,b branchRecord,a workspaceAccess,_ http.ResponseWriter,_ *http.Request)(any,error){
 if a.Role!="admin"{return nil,fail(403,"Chỉ quản trị viên được chuyển dữ liệu vận hành")}
 d,err:=readPreparation(ctx,tx,b,a);if err!=nil{return nil,err}
 if d.Promoted{return d,nil}
 if !d.Prepared{return nil,fail(409,"Cần xác nhận chuẩn bị trước khi chuyển dữ liệu")}
 if len(d.Blockers)>0{return nil,fail(409,d.Blockers[0])}
 if _,err:=tx.ExecContext(ctx,"SELECT cinema_promote_prepared_branch(?,?)",b.ID,a.UserID);err!=nil{return nil,err}
 return readPreparation(ctx,tx,b,a)
}

// Public listing reads LIVE data only, even if a prepared workspace exists.
type publicShowtime struct{
 ID string `json:"id"`
 BranchID string `json:"branch_id"`
 BranchCode string `json:"branch_code"`
 BranchName string `json:"branch_name"`
 RoomID string `json:"room_id"`
 RoomNumber int `json:"room_number"`
 MovieID string `json:"movie_id"`
 MovieTitle string `json:"movie_title"`
 PosterURL string `json:"poster_url" bun:"poster_url"`
 StartTime time.Time `json:"start_time"`
 EndTime time.Time `json:"end_time"`
 Format string `json:"format"`
 BasePrice float64 `json:"base_price"`
 Status string `json:"status"`
}
type publicSchedule struct{
 Showtimes []publicShowtime `json:"showtimes"`
 Total int `json:"total"`
 Page int `json:"page"`
 Size int `json:"size"`
}
func parseSchedulePage(raw string)(int,error){
 if raw==""{return 1,nil}
 n,err:=strconv.Atoi(raw);if err!=nil||n<1||n>10000{return 0,fail(400,"Trang không hợp lệ")}
 return n,nil
}
func(s *server)publicShowtimes(_ http.ResponseWriter,r *http.Request)(any,error){
 q:=r.URL.Query()
 branch:=q.Get("branch_id");if branch==""{branch=legacyID}
 if !validID(branch){return nil,fail(400,"Mã chi nhánh không hợp lệ")}
 loc:=time.FixedZone("ICT",7*3600)
 date:=q.Get("date");if date==""{date=time.Now().In(loc).Format("2006-01-02")}
 start,err:=time.ParseInLocation("2006-01-02",date,loc);if err!=nil{return nil,fail(400,"Ngày chiếu không hợp lệ")}
 page,err:=parseSchedulePage(q.Get("page"));if err!=nil{return nil,err}
 movie:=q.Get("movie_id");if movie!=""&&!validID(movie){return nil,fail(400,"Mã phim không hợp lệ")}
 format:=q.Get("format");if format!=""&&format!="2D"&&format!="3D"&&format!="IMAX"{return nil,fail(400,"Định dạng không hợp lệ")}
 search:=q.Get("search");if len(search)>200{return nil,fail(400,"Từ khóa quá dài")}
 d:=publicSchedule{Showtimes:[]publicShowtime{},Page:page,Size:12}
 err=s.db.RunInTx(r.Context(),&sql.TxOptions{ReadOnly:true,Isolation:sql.LevelRepeatableRead},func(ctx context.Context,tx bun.Tx)error{
  var active bool
  if err:=tx.NewRaw("SELECT EXISTS(SELECT 1 FROM cinema_branches WHERE id=? AND status='ACTIVE')",branch).Scan(ctx,&active);err!=nil{return err}
  if !active{return fail(404,"Chi nhánh chưa mở bán")}
  from:=saleShowtimeFrom+" AND b.id=? AND st.start_time>=? AND st.start_time<?"
  args:=[]any{branch,start,start.AddDate(0,0,1)}
  if movie!=""{from+=" AND st.movie_id=?";args=append(args,movie)}
  if format!=""{from+=" AND st.format=?";args=append(args,format)}
  if search!=""{from+=" AND strpos(lower(mv.title),lower(?))>0";args=append(args,search)}
  if err:=tx.NewRaw("SELECT count(*)"+from,args...).Scan(ctx,&d.Total);err!=nil{return err}
  args=append(args,d.Size,(page-1)*d.Size)
  return tx.NewRaw("SELECT st.id,b.id AS branch_id,b.code AS branch_code,b.name AS branch_name,st.room_id,r.room_number,st.movie_id,mv.title AS movie_title,coalesce(mv.poster_url,'') AS poster_url,st.start_time,st.end_time,st.format,st.base_price,st.status"+from+" ORDER BY st.start_time,st.id LIMIT ? OFFSET ?",args...).Scan(ctx,&d.Showtimes)
 })
 return d,err
}
