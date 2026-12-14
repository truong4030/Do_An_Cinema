package main

import (
 "context"
 "database/sql"
 "errors"
 "net/http"

 "github.com/uptrace/bun"
)

type ticketActor struct {
 Role string
 CanView bool
 CanIssue bool
}
type ticketBranch struct{
 branchRecord
 CanIssue bool `json:"can_issue"`
}
func loadTicketActor(ctx context.Context,db bun.IDB,uid string)(ticketActor,error){
 var a ticketActor
 err:=db.NewRaw(`SELECT r.name AS role,
 EXISTS(SELECT 1 FROM role_permissions rp JOIN permissions p ON p.id=rp.permission_id WHERE rp.role_id=r.id AND p.code='ticket_view') AS can_view,
 EXISTS(SELECT 1 FROM role_permissions rp JOIN permissions p ON p.id=rp.permission_id WHERE rp.role_id=r.id AND p.code='ticket_issue') AS can_issue
 FROM users u JOIN roles r ON r.id=u.role_id WHERE u.id=? AND upper(u.status)='ACTIVE'`,uid).Scan(ctx,&a)
 if errors.Is(err,sql.ErrNoRows){return a,fail(403,"Tài khoản không hoạt động")}
 if err!=nil{return a,err}
 if a.Role=="admin"{a.CanView=true;a.CanIssue=true;return a,nil}
 if (a.Role!="ticket_staff"&&a.Role!="manager_staff")||(!a.CanView&&!a.CanIssue){return a,fail(403,"Không có quyền tra cứu vé")}
 return a,nil
}
func(s *server)ticketBranches(_ http.ResponseWriter,r *http.Request)(any,error){
 uid,err:=s.userID(r);if err!=nil{return nil,err}
 result:=[]ticketBranch{}
 err=s.db.RunInTx(r.Context(),&sql.TxOptions{ReadOnly:true,Isolation:sql.LevelRepeatableRead},func(ctx context.Context,tx bun.Tx)error{
  a,err:=loadTicketActor(ctx,tx,uid);if err!=nil{return err}
  rows:=[]branchRecord{}
  q:="SELECT "+branchColumns+" FROM cinema_branches WHERE status='ACTIVE'"
  args:=[]any{}
  if a.Role!="admin"{q+=" AND id IN (SELECT branch_id FROM staff_branch_assignments WHERE user_id=?)";args=append(args,uid)}
  if err=tx.NewRaw(q+" ORDER BY code",args...).Scan(ctx,&rows);err!=nil{return err}
  for _,b:=range rows{result=append(result,ticketBranch{branchRecord:b,CanIssue:a.CanIssue})}
  return nil
 })
 return result,err
}
func(s *server)ticketShowtimes(_ http.ResponseWriter,r *http.Request)(any,error){
 uid,err:=s.userID(r);if err!=nil{return nil,err}
 branch:=r.PathValue("branch");if !validID(branch){return nil,fail(400,"Mã chi nhánh không hợp lệ")}
 page,err:=parseSchedulePage(r.URL.Query().Get("page"));if err!=nil{return nil,err}
 d:=publicSchedule{Showtimes:[]publicShowtime{},Page:page,Size:30}
 err=s.db.RunInTx(r.Context(),&sql.TxOptions{ReadOnly:true,Isolation:sql.LevelRepeatableRead},func(ctx context.Context,tx bun.Tx)error{
  a,err:=loadTicketActor(ctx,tx,uid);if err!=nil{return err}
  if err=requirePOSBranch(ctx,tx,uid,branch,posActor{Role:a.Role});err!=nil{return err}
  // Historic sold showtimes remain searchable; no future-only filter.
  from:=` FROM showtimes st JOIN rooms r ON r.id=st.room_id
  JOIN cinema_branches b ON b.id=r.branch_id JOIN movies mv ON mv.id=st.movie_id
  WHERE b.id=? AND EXISTS(SELECT 1 FROM tickets t JOIN bookings bk ON bk.id=t.booking_id AND bk.showtime_id=t.showtime_id
  JOIN cinema_booking_branches cb ON cb.booking_id=bk.id WHERE t.showtime_id=st.id AND cb.branch_id=b.id AND bk.status='CONFIRMED')`
  if err=tx.NewRaw("SELECT count(*)"+from,branch).Scan(ctx,&d.Total);err!=nil{return err}
  return tx.NewRaw("SELECT st.id,b.id AS branch_id,b.code AS branch_code,b.name AS branch_name,st.room_id,r.room_number,st.movie_id,mv.title AS movie_title,coalesce(mv.poster_url,'') AS poster_url,st.start_time,st.end_time,st.format,st.base_price,st.status"+from+" ORDER BY st.start_time DESC,st.id LIMIT ? OFFSET ?",branch,d.Size,(page-1)*d.Size).Scan(ctx,&d.Showtimes)
 })
 return d,err
}
