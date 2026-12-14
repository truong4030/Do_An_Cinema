package main

import (
 "context"
 "database/sql"
 "errors"
 "net/http"

 "github.com/uptrace/bun"
)

type posActor struct {
 Role string
 CanIssue bool
 CanPay bool
}

// Re-read live permissions and assignments from the primary DB on every POS
// request. Unlike the legacy workspace policy, HQ001 is not an exception.
func loadPOSActor(ctx context.Context,db bun.IDB,uid string)(posActor,error){
 var a posActor
 err:=db.NewRaw(`SELECT r.name AS role,
 EXISTS(SELECT 1 FROM role_permissions rp JOIN permissions p ON p.id=rp.permission_id WHERE rp.role_id=r.id AND p.code='ticket_issue') AS can_issue,
 EXISTS(SELECT 1 FROM role_permissions rp JOIN permissions p ON p.id=rp.permission_id WHERE rp.role_id=r.id AND p.code='payment_process') AS can_pay
 FROM users u JOIN roles r ON r.id=u.role_id WHERE u.id=? AND upper(u.status)='ACTIVE'`,uid).Scan(ctx,&a)
 if errors.Is(err,sql.ErrNoRows){return a,fail(403,"Tài khoản không hoạt động")}
 if err!=nil{return a,err}
 if a.Role=="admin"{return a,nil}
 if (a.Role!="ticket_staff"&&a.Role!="manager_staff")||!a.CanIssue||!a.CanPay{return a,fail(403,"Cần quyền bán vé và xử lý thanh toán tại quầy")}
 return a,nil
}
func requirePOSBranch(ctx context.Context,db bun.IDB,uid,branch string,a posActor)error{
 var allowed bool
 if a.Role!="admin"{
  if err:=db.NewRaw("SELECT EXISTS(SELECT 1 FROM staff_branch_assignments WHERE user_id=? AND branch_id=?)",uid,branch).Scan(ctx,&allowed);err!=nil{return err}
  if !allowed{return fail(403,"Bạn không được phân công tại chi nhánh này")}
 }
 if err:=db.NewRaw("SELECT EXISTS(SELECT 1 FROM cinema_branches WHERE id=? AND status='ACTIVE')",branch).Scan(ctx,&allowed);err!=nil{return err}
 if !allowed{return fail(404,"Chi nhánh chưa mở bán")}
 return nil
}
func(s *server)posBranches(_ http.ResponseWriter,r *http.Request)(any,error){
 uid,err:=s.userID(r);if err!=nil{return nil,err}
 rows:=[]branchRecord{}
 err=s.db.RunInTx(r.Context(),&sql.TxOptions{ReadOnly:true,Isolation:sql.LevelRepeatableRead},func(ctx context.Context,tx bun.Tx)error{
  a,err:=loadPOSActor(ctx,tx,uid);if err!=nil{return err}
  q:="SELECT "+branchColumns+" FROM cinema_branches WHERE status='ACTIVE'"
  args:=[]any{}
  if a.Role!="admin"{q+=" AND id IN (SELECT branch_id FROM staff_branch_assignments WHERE user_id=?)";args=append(args,uid)}
  return tx.NewRaw(q+" ORDER BY code",args...).Scan(ctx,&rows)
 })
 return rows,err
}
type posRead func(context.Context,bun.Tx,string,*http.Request)(any,error)
func(s *server)withPOSBranch(h posRead)handler{
 return func(_ http.ResponseWriter,r *http.Request)(any,error){
  uid,err:=s.userID(r);if err!=nil{return nil,err}
  branch:=r.PathValue("branch")
  if !validID(branch){return nil,fail(400,"Mã chi nhánh không hợp lệ")}
  var out any
  err=s.db.RunInTx(r.Context(),&sql.TxOptions{ReadOnly:true,Isolation:sql.LevelRepeatableRead},func(ctx context.Context,tx bun.Tx)error{
   a,err:=loadPOSActor(ctx,tx,uid);if err!=nil{return err}
   if err=requirePOSBranch(ctx,tx,uid,branch,a);err!=nil{return err}
   out,err=h(ctx,tx,branch,r);return err
  })
  return out,err
 }
}
func posShowtimes(ctx context.Context,tx bun.Tx,branch string,r *http.Request)(any,error){
 page,err:=parseSchedulePage(r.URL.Query().Get("page"));if err!=nil{return nil,err}
 d:=publicSchedule{Showtimes:[]publicShowtime{},Page:page,Size:30}
 from:=saleShowtimeFrom+" AND b.id=?"
 if err=tx.NewRaw("SELECT count(*)"+from,branch).Scan(ctx,&d.Total);err!=nil{return nil,err}
 err=tx.NewRaw("SELECT st.id,b.id AS branch_id,b.code AS branch_code,b.name AS branch_name,st.room_id,r.room_number,st.movie_id,mv.title AS movie_title,coalesce(mv.poster_url,'') AS poster_url,st.start_time,st.end_time,st.format,st.base_price,st.status"+from+" ORDER BY st.start_time,st.id LIMIT ? OFFSET ?",branch,d.Size,(page-1)*d.Size).Scan(ctx,&d.Showtimes)
 return d,err
}
func posBookingDetail(ctx context.Context,tx bun.Tx,branch string,r *http.Request)(any,error){
 id:=r.PathValue("showtime");if !validID(id){return nil,fail(400,"Mã suất chiếu không hợp lệ")}
 return loadSaleDetail(ctx,tx,id,branch)
}
func posAvailability(ctx context.Context,tx bun.Tx,branch string,r *http.Request)(any,error){
 id:=r.PathValue("showtime");if !validID(id){return nil,fail(400,"Mã suất chiếu không hợp lệ")}
 scope,err:=loadSaleScope(ctx,tx,id,branch);if err!=nil{return nil,err}
 return loadSaleAvailability(ctx,tx,scope)
}
