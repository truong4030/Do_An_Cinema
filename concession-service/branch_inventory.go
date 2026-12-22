package main

import (
 "context"
 "database/sql"
 "errors"
 "net/http"
 "strings"

 "github.com/uptrace/bun"
)

const legacyBranchID = "00000000-0000-4000-8000-000000000001"

// Omitted branch retains the legacy HQ001 API contract. Explicit IDs are
// validated; DRAFT branches cannot supply public catalogs or new orders.
func requestedBranch(r *http.Request)(string,error){
 id:=strings.TrimSpace(r.URL.Query().Get("branch_id"))
 if id==""{return legacyBranchID,nil}
 if !validID(id){return "",fail(400,"Mã chi nhánh không hợp lệ")}
 return strings.ToLower(id),nil
}
func activeBranch(ctx context.Context,db bun.IDB,id string)error{
 var yes bool
 if err:=db.NewRaw("SELECT EXISTS(SELECT 1 FROM cinema_branches WHERE id=? AND status='ACTIVE')",id).Scan(ctx,&yes);err!=nil{return err}
 if !yes{return fail(404,"Chi nhánh chưa mở bán")};return nil
}
func requireStaffBranch(ctx context.Context,db bun.IDB,a actor,id string)error{
 if a.Role=="admin"{return nil}
 if a.Role!="manager_staff"&&a.Role!="ticket_staff"{return fail(403,"Không có quyền tại chi nhánh")}
 var userID string
 err:=db.NewRaw("SELECT user_id FROM cinema_staff_scope WHERE user_id=? AND branch_id=? FOR SHARE",a.ID,id).Scan(ctx,&userID)
 if errors.Is(err,sql.ErrNoRows){return fail(403,"Bạn không được phân công tại chi nhánh này")}
 return err
}
func staffBranch(ctx context.Context,db bun.IDB,r *http.Request,a actor)(string,error){
 id,err:=requestedBranch(r);if err!=nil{return "",err}
 if err=requireStaffBranch(ctx,db,a,id);err!=nil{return "",err}
 return id,activeBranch(ctx,db,id)
}
func branchCatalog(ctx context.Context,db bun.IDB,id string,sellable bool)([]product,error){
 rows:=[]product{}
 q:="SELECT "+columns+" FROM cinema_concession_inventory WHERE branch_id=?"
 if sellable{q+=" AND active AND stock>0"}
 err:=db.NewRaw(q+" ORDER BY category,name,id",id).Scan(ctx,&rows)
 return rows,err
}

// Lock the authoritative physical row, never the UNION view. Booking mutations
// lock their booking first, then products in sorted order.
func lockBranchProduct(ctx context.Context,tx bun.Tx,branchID,productID string)(product,error){
 var p product
 var err error
 if branchID==legacyBranchID{
  err=tx.NewRaw("SELECT "+columns+" FROM concession_products WHERE id=? FOR UPDATE",productID).Scan(ctx,&p)
 }else{
  err=tx.NewRaw("SELECT p.id,p.name,p.category,p.description,p.image_url,i.price,i.stock,i.enabled AS active FROM cinema_setup_inventory i JOIN concession_products p ON p.id=i.product_id WHERE i.branch_id=? AND i.product_id=? FOR UPDATE OF i",branchID,productID).Scan(ctx,&p)
 }
 if errors.Is(err,sql.ErrNoRows){return p,fail(409,"Sản phẩm chưa được thiết lập tại chi nhánh")}
 return p,err
}
func changeBranchStock(ctx context.Context,tx bun.Tx,branchID,productID string,delta int)error{
 var res sql.Result
 var err error
 if branchID==legacyBranchID{
  res,err=tx.ExecContext(ctx,"UPDATE concession_products SET stock=stock+?,updated_at=now() WHERE id=? AND stock+?>=0",delta,productID,delta)
 }else{
  res,err=tx.ExecContext(ctx,"UPDATE cinema_setup_inventory SET stock=stock+?,revision=revision+1,updated_at=now() WHERE branch_id=? AND product_id=? AND stock+? BETWEEN 0 AND 1000000",delta,branchID,productID,delta)
 }
 if err!=nil{return err};n,err:=res.RowsAffected();if err!=nil{return err}
 if n!=1{return fail(409,"Tồn kho không hợp lệ hoặc chưa cấu hình sản phẩm")}
 return nil
}
func logBranchStock(ctx context.Context,tx bun.Tx,branchID,productID string,delta int,reason string,bookingID,actorID *string)error{
 _,err:=tx.ExecContext(ctx,"INSERT INTO concession_stock_log(branch_id,product_id,delta,reason,booking_id,actor_id) VALUES(?,?,?,?,?,?)",branchID,productID,delta,reason,bookingID,actorID)
 return err
}
func(s *server)bookingCatalog(_ http.ResponseWriter,r *http.Request,a actor)(any,error){
 ctx:=r.Context()
 b,err:=loadBooking(ctx,s.db,r.PathValue("id"),false);if err!=nil{return nil,err}
 if b.UserID!=a.ID{return nil,fail(403,"Đơn hàng không thuộc tài khoản")}
 if err=activeBranch(ctx,s.db,b.BranchID);err!=nil{return nil,err}
 if b.BookingType=="OFFLINE"{if !s.allowed(ctx,a,"concession_sell"){return nil,fail(403,"Thiếu quyền bán bỏng nước")};if err=requireStaffBranch(ctx,s.db,a,b.BranchID);err!=nil{return nil,err}}
 return branchCatalog(ctx,s.db,b.BranchID,true)
}
