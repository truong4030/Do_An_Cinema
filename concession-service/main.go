package main

import (
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "fmt"
 "log"
 "net/http"
 "os"
 "sort"
 "strings"
 "time"

 "github.com/golang-jwt/jwt/v5"
 "github.com/google/uuid"
 "github.com/uptrace/bun"
 "github.com/uptrace/bun/dialect/pgdialect"
 "github.com/uptrace/bun/driver/pgdriver"
)

type server struct{ db *bun.DB; secret []byte }
type actor struct{ ID, Role string }
type product struct {
 ID string `json:"id"`
 Name string `json:"name"`
 Category string `json:"category"`
 Description string `json:"description"`
 ImageURL string `json:"image_url" bun:"image_url"`
 Price int64 `json:"price"`
 Stock int `json:"stock"`
 Active bool `json:"active"`
}
type item struct {
 ProductID string `json:"product_id"`
 Name string `json:"name"`
 UnitPrice int64 `json:"unit_price"`
 Quantity int `json:"quantity"`
}
type order struct {
 BookingID string `json:"booking_id"`
 PickupCode string `json:"pickup_code"`
 Status string `json:"status"`
 Total int64 `json:"total"`
 Items []item `json:"items" bun:"-"`
}
type problem struct{ code int; message string }
func (e problem) Error()string{return e.message}
func fail(code int,message string)error{return problem{code,message}}
func output(w http.ResponseWriter,status int,value any){
 w.Header().Set("Content-Type","application/json");w.Header().Set("Cache-Control","no-store");w.WriteHeader(status)
 _=json.NewEncoder(w).Encode(value)
}
func writeErr(w http.ResponseWriter,err error){
 var p problem
 if !errors.As(err,&p){if errors.Is(err,sql.ErrNoRows){p=problem{404,"Không tìm thấy dữ liệu"}}else{log.Printf("concession: %v",err);p=problem{500,"Không thể xử lý yêu cầu"}}}
 output(w,p.code,map[string]any{"code":p.code,"message":p.message})
}
func decode(w http.ResponseWriter,r *http.Request,dst any)error{
 d:=json.NewDecoder(http.MaxBytesReader(w,r.Body,65536));d.DisallowUnknownFields()
 if err:=d.Decode(dst);err!=nil{return fail(400,"Dữ liệu không hợp lệ")};return nil
}
func(s *server)auth(r *http.Request)(actor,error){
 var a actor
 raw,ok:=strings.CutPrefix(r.Header.Get("Authorization"),"Bearer ")
 if !ok||raw==""{return a,fail(401,"Vui lòng đăng nhập")}
 t,err:=jwt.Parse(raw,func(*jwt.Token)(any,error){return s.secret,nil},jwt.WithValidMethods([]string{"HS256"}),jwt.WithExpirationRequired())
 if err!=nil||!t.Valid{return a,fail(401,"Token không hợp lệ")}
 claims,ok:=t.Claims.(jwt.MapClaims);if !ok{return a,fail(401,"Token không hợp lệ")}
 a.ID,_=claims["userId"].(string);if a.ID==""{return a,fail(401,"Token không hợp lệ")}
 err=s.db.NewRaw("SELECT r.name FROM users u JOIN roles r ON r.id=u.role_id WHERE u.id=? AND upper(u.status)='ACTIVE'",a.ID).Scan(r.Context(),&a.Role)
 if err!=nil{return a,fail(403,"Tài khoản không hoạt động")};return a,nil
}
func(s *server)allowed(ctx context.Context,a actor,permission string)bool{
 var yes bool
 return s.db.NewRaw("SELECT cinema_can(?,?)",a.ID,permission).Scan(ctx,&yes)==nil&&yes
}
type endpoint func(http.ResponseWriter,*http.Request,actor)(any,error)
func(s *server)handle(permission string,h endpoint)http.HandlerFunc{
 return func(w http.ResponseWriter,r *http.Request){
 var a actor;var err error
 if permission!="public"{a,err=s.auth(r);if err!=nil{writeErr(w,err);return}}
 if permission!="public"&&permission!="auth"&&!s.allowed(r.Context(),a,permission){writeErr(w,fail(403,"Không có quyền thực hiện"));return}
 v,err:=h(w,r,a);if err!=nil{writeErr(w,err);return};output(w,200,map[string]any{"code":200,"data":v})
 }
}
const columns="id,name,category,description,image_url,price,stock,active"
func(s *server)catalog(_ http.ResponseWriter,r *http.Request,_ actor)(any,error){
 id,err:=requestedBranch(r);if err!=nil{return nil,err}
 if err=activeBranch(r.Context(),s.db,id);err!=nil{return nil,err}
 return branchCatalog(r.Context(),s.db,id,true)
}
func(s *server)adminCatalog(_ http.ResponseWriter,r *http.Request,a actor)(any,error){
 id,err:=staffBranch(r.Context(),s.db,r,a);if err!=nil{return nil,err}
 return branchCatalog(r.Context(),s.db,id,false)
}
func validateProduct(p product)error{
 if strings.TrimSpace(p.Name)==""||len(p.Name)>200||len(p.Description)>2000||len(p.ImageURL)>2000||p.Price<=0||p.Price>10000000{return fail(400,"Thông tin sản phẩm không hợp lệ")}
 switch p.Category{case "POPCORN","DRINK","COMBO","SNACK":default:return fail(400,"Danh mục không hợp lệ")}
 if p.ImageURL!=""&&!strings.HasPrefix(p.ImageURL,"https://")&&!strings.HasPrefix(p.ImageURL,"http://"){return fail(400,"URL ảnh không hợp lệ")};return nil
}
func(s *server)saveProduct(w http.ResponseWriter,r *http.Request,a actor)(any,error){
 var p product;if err:=decode(w,r,&p);err!=nil{return nil,err};if err:=validateProduct(p);err!=nil{return nil,err}
 id:=r.PathValue("id");ctx:=r.Context()
 err:=s.db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
 branchID,err:=staffBranch(ctx,tx,r,a);if err!=nil{return err}
 if branchID!=legacyBranchID{return fail(409,"Quản lý danh mục chung tại HQ001; cấu hình giá theo chi nhánh tại kho")}
 if id!=""{
  var current int64
  var active bool
  if err=tx.NewRaw("SELECT price,active FROM concession_products WHERE id=? FOR UPDATE",id).Scan(ctx,&current,&active);err!=nil{return err}
  if active!=p.Active&&!s.allowed(ctx,a,"stock_manage"){return fail(403,"Thiếu quyền mở bán tại kho")}
  if current!=p.Price&&!s.allowed(ctx,a,"stock_price"){return fail(403,"Thiếu quyền điều chỉnh giá")}
 }
 if id==""{
 if !s.allowed(ctx,a,"stock_price")||(p.Stock!=0||p.Active)&&!s.allowed(ctx,a,"stock_manage"){return fail(403,"Thiếu quyền thiết lập giá hoặc tồn kho")}
 if p.Stock<0||p.Stock>1000000{return fail(400,"Tồn kho không hợp lệ")}
 p.ID=uuid.NewString()
 if _,err:=tx.ExecContext(ctx,"INSERT INTO concession_products(id,name,category,description,image_url,price,stock,active) VALUES(?,?,?,?,?,?,?,?)",p.ID,p.Name,p.Category,p.Description,p.ImageURL,p.Price,p.Stock,p.Active);err!=nil{return err}
 if p.Stock>0{_,err:=tx.ExecContext(ctx,"INSERT INTO concession_stock_log(product_id,delta,reason,actor_id) VALUES(?,?,'INITIAL',?)",p.ID,p.Stock,a.ID);return err};return nil
 }
 p.ID=id
 res,err:=tx.ExecContext(ctx,"UPDATE concession_products SET name=?,category=?,description=?,image_url=?,price=?,active=?,updated_at=now() WHERE id=?",p.Name,p.Category,p.Description,p.ImageURL,p.Price,p.Active,id);if err!=nil{return err}
 n,_:=res.RowsAffected();if n!=1{return fail(404,"Sản phẩm không tồn tại")}
 return tx.NewRaw("SELECT stock FROM concession_products WHERE id=?",id).Scan(ctx,&p.Stock)
 });return p,err
}
func(s *server)adjust(w http.ResponseWriter,r *http.Request,a actor)(any,error){
 var req struct{Delta int `json:"delta"`;Reason string `json:"reason"`}
 if err:=decode(w,r,&req);err!=nil{return nil,err}
 if req.Delta==0||req.Delta < -1000000||req.Delta>1000000||strings.TrimSpace(req.Reason)==""||len(req.Reason)>200{return nil,fail(400,"Nhập số lượng và lý do điều chỉnh")}
 id:=r.PathValue("id");ctx:=r.Context()
 err:=s.db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
 branchID,err:=staffBranch(ctx,tx,r,a);if err!=nil{return err}
 p,err:=lockBranchProduct(ctx,tx,branchID,id);if err!=nil{return err}
 // Reserve headroom for items that may still be returned after cancellation.
 var held int64
 if err=tx.NewRaw("SELECT coalesce(sum(i.quantity),0)::bigint FROM concession_order_items i JOIN concession_orders o ON o.booking_id=i.booking_id JOIN cinema_booking_branches b ON b.booking_id=i.booking_id WHERE b.branch_id=? AND i.product_id=? AND o.status IN ('RESERVED','PAID')",branchID,id).Scan(ctx,&held);err!=nil{return err}
 next:=int64(p.Stock)+int64(req.Delta)
 if next<0||next+held>1000000{return fail(409,"Tồn kho không hợp lệ hoặc vượt giới hạn sau khi tính hàng đang giữ")}
 if err=changeBranchStock(ctx,tx,branchID,id,req.Delta);err!=nil{return err}
 return logBranchStock(ctx,tx,branchID,id,req.Delta,req.Reason,nil,&a.ID)
 });return true,err
}
func getOrder(ctx context.Context,db bun.IDB,id string)(order,error){
 o:=order{BookingID:id,Items:[]item{}}
 err:=db.NewRaw("SELECT booking_id,pickup_code,status,total FROM concession_orders WHERE booking_id=?",id).Scan(ctx,&o)
 if errors.Is(err,sql.ErrNoRows){return o,nil};if err!=nil{return o,err}
 err=db.NewRaw("SELECT product_id,name,unit_price,quantity FROM concession_order_items WHERE booking_id=? ORDER BY product_id",id).Scan(ctx,&o.Items)
 return o,err
}
type booking struct{ UserID,Status,BookingType,CheckoutStatus,BranchID string; CreatedAt time.Time; TicketAmount int64; ConcessionAmount int64 }
func loadBooking(ctx context.Context,db bun.IDB,id string,lock bool)(booking,error){
 var b booking
 q:="SELECT b.user_id,b.status,b.booking_type,b.checkout_status,b.created_at,round(coalesce(b.original_amount,b.total_amount))::bigint AS ticket_amount,round(b.concession_amount)::bigint AS concession_amount,cb.branch_id FROM bookings b JOIN cinema_booking_branches cb ON cb.booking_id=b.id WHERE b.id=?"
 if lock{q+=" FOR UPDATE OF b"}
 err:=db.NewRaw(q,id).Scan(ctx,&b);return b,err
}
func(s *server)readOrder(_ http.ResponseWriter,r *http.Request,a actor)(any,error){
 b,err:=loadBooking(r.Context(),s.db,r.PathValue("id"),false);if err!=nil{return nil,err};if b.UserID!=a.ID{return nil,fail(403,"Đơn hàng không thuộc tài khoản")}
 if b.BookingType=="OFFLINE"{if !s.allowed(r.Context(),a,"ticket_view"){return nil,fail(403,"Thiếu quyền tra cứu vé")};if err=requireStaffBranch(r.Context(),s.db,a,b.BranchID);err!=nil{return nil,err}}
 o,err:=getOrder(r.Context(),s.db,r.PathValue("id"));if err!=nil{return nil,err}
 var paid bool
 if claimable(o.Status)&&b.Status=="CONFIRMED"{
  if err=s.db.NewRaw("SELECT EXISTS(SELECT 1 FROM payments p JOIN bookings b ON b.id=p.booking_id WHERE p.booking_id=? AND p.status='COMPLETED' AND p.amount=b.total_amount)",r.PathValue("id")).Scan(r.Context(),&paid);err!=nil{return nil,err}
 }
 if !paid{o.PickupCode=""};return o,nil
}
func(s *server)cart(w http.ResponseWriter,r *http.Request,a actor)(any,error){
 var req struct{Items []struct{ProductID string `json:"product_id"`;Quantity int `json:"quantity"`} `json:"items"`}
 if err:=decode(w,r,&req);err!=nil{return nil,err}
 if len(req.Items)>30{return nil,fail(400,"Quá nhiều sản phẩm")}
 wanted:=map[string]int{};for _,v:=range req.Items{if v.ProductID==""||v.Quantity<1||v.Quantity>20||wanted[v.ProductID]!=0{return nil,fail(400,"Số lượng không hợp lệ")};wanted[v.ProductID]=v.Quantity}
 id:=r.PathValue("id");ctx:=r.Context()
 var result order
 err:=s.db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
 b,err:=loadBooking(ctx,tx,id,true);if err!=nil{return err}
 if b.UserID!=a.ID{return fail(403,"Đơn hàng không thuộc tài khoản")}
 if err=activeBranch(ctx,tx,b.BranchID);err!=nil{return err}
 if b.BookingType=="OFFLINE"{if err=requireStaffBranch(ctx,tx,a,b.BranchID);err!=nil{return err}}
 if b.Status!="PENDING"||time.Since(b.CreatedAt)>=5*time.Minute{return fail(409,"Đơn đặt vé đã hết hạn")}
 if b.BookingType=="ONLINE"&&b.CheckoutStatus!="PENDING"{return fail(409,"Đơn đã xác nhận")}
 if b.BookingType=="OFFLINE"&&(!s.allowed(ctx,a,"pos_sell")||len(wanted)>0&&!s.allowed(ctx,a,"concession_sell")){return fail(403,"Không có quyền bán tại quầy")}
 var paid bool
 if err=tx.NewRaw("SELECT EXISTS(SELECT 1 FROM payments WHERE booking_id=?)",id).Scan(ctx,&paid);err!=nil{return err};if paid{return fail(409,"Đơn đã tạo thanh toán")}
 old,err:=getOrder(ctx,tx,id);if err!=nil{return err}
 if old.Status!=""&&old.Status!="RESERVED"{return fail(409,"Đơn đồ ăn đã chốt")}
 previous:=map[string]item{};ids:=map[string]bool{}
 for _,v:=range old.Items{previous[v.ProductID]=v;ids[v.ProductID]=true};for k:=range wanted{ids[k]=true}
 keys:=[]string{};for k:=range ids{keys=append(keys,k)};sort.Strings(keys)
 result=order{BookingID:id,PickupCode:old.PickupCode,Status:"RESERVED",Items:[]item{}}
 if result.PickupCode==""{result.PickupCode=uuid.NewString()}
 for _,k:=range keys{
 p,err:=lockBranchProduct(ctx,tx,b.BranchID,k);if err!=nil{return err}
 qty:=wanted[k];oldQty:=previous[k].Quantity;delta:=oldQty-qty
 if qty>0&&!p.Active{return fail(409,"Sản phẩm đã ngừng bán: "+p.Name)}
 if p.Stock+delta<0{return fail(409,"Không đủ hàng: "+p.Name)}
 if delta!=0{
 if err=changeBranchStock(ctx,tx,b.BranchID,k,delta);err!=nil{return err}
 if err=logBranchStock(ctx,tx,b.BranchID,k,delta,"RESERVE_ADJUST",&id,&a.ID);err!=nil{return err}
 }
 if qty>0{result.Items=append(result.Items,item{k,p.Name,p.Price,qty});result.Total+=p.Price*int64(qty)}
 }
 if result.Total+b.TicketAmount>99999999{return fail(400,"Đơn hàng vượt giới hạn")}
 if _,err=tx.ExecContext(ctx,"INSERT INTO concession_orders(booking_id,pickup_code,status,total) VALUES(?,?,'RESERVED',?) ON CONFLICT(booking_id) DO UPDATE SET total=EXCLUDED.total,updated_at=now()",id,result.PickupCode,result.Total);err!=nil{return err}
 if _,err=tx.ExecContext(ctx,"DELETE FROM concession_order_items WHERE booking_id=?",id);err!=nil{return err}
 for _,v:=range result.Items{if _,err=tx.ExecContext(ctx,"INSERT INTO concession_order_items(booking_id,product_id,name,unit_price,quantity) VALUES(?,?,?,?,?)",id,v.ProductID,v.Name,v.UnitPrice,v.Quantity);err!=nil{return err}}
 _,err=tx.ExecContext(ctx,"UPDATE bookings SET concession_amount=?,total_amount=coalesce(original_amount,total_amount)+?-discount_amount,updated_at=now() WHERE id=?",result.Total,result.Total,id);return err
 })
 result.PickupCode="";return result,err
}
func(s *server)reconcile(ctx context.Context)error{
 return s.db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
 // All reservation mutations lock booking first, then order, then products.
 var ids []string
 if err:=tx.NewRaw("SELECT b.id FROM bookings b JOIN concession_orders o ON o.booking_id=b.id JOIN cinema_booking_branches cb ON cb.booking_id=b.id WHERE ((o.status='RESERVED' AND b.status<>'CANCELLED' AND EXISTS(SELECT 1 FROM payments p WHERE p.booking_id=b.id AND p.status='COMPLETED' AND p.amount>=b.total_amount)) OR (o.status IN ('RESERVED','PAID') AND b.status='CANCELLED' AND NOT EXISTS(SELECT 1 FROM payments p WHERE p.booking_id=b.id AND p.status='COMPLETED')) OR (o.status='PAID' AND b.status<>'CANCELLED' AND NOT EXISTS(SELECT 1 FROM payments p WHERE p.booking_id=b.id AND p.status='COMPLETED' AND p.amount>=b.total_amount))) ORDER BY b.id FOR UPDATE OF b SKIP LOCKED LIMIT 100").Scan(ctx,&ids);err!=nil{return err}
 for _,id:=range ids{
 var completed bool;if err:=tx.NewRaw("SELECT EXISTS(SELECT 1 FROM payments p JOIN bookings b ON b.id=p.booking_id WHERE p.booking_id=? AND p.status='COMPLETED' AND p.amount>=b.total_amount)",id).Scan(ctx,&completed);err!=nil{return err}
 var bookingStatus,branchID string;if err:=tx.NewRaw("SELECT b.status,cb.branch_id FROM bookings b JOIN cinema_booking_branches cb ON cb.booking_id=b.id WHERE b.id=?",id).Scan(ctx,&bookingStatus,&branchID);err!=nil{return err}
 if completed&&bookingStatus!="CANCELLED"{if _,err:=tx.ExecContext(ctx,"UPDATE concession_orders SET status='PAID',updated_at=now() WHERE booking_id=? AND status='RESERVED' AND total>0",id);err!=nil{return err};if _,err:=tx.ExecContext(ctx,"UPDATE concession_orders SET status='CANCELLED',updated_at=now() WHERE booking_id=? AND status='RESERVED' AND total=0",id);err!=nil{return err};continue}
 o,err:=getOrder(ctx,tx,id);if err!=nil{return err}
 if bookingStatus=="CANCELLED"{
  var anyCompleted bool
  if err:=tx.NewRaw("SELECT EXISTS(SELECT 1 FROM payments WHERE booking_id=? AND status='COMPLETED')",id).Scan(ctx,&anyCompleted);err!=nil{return err}
  if anyCompleted{continue} // Paid cancellations require a separate refund/reconciliation process.
 }
 if bookingStatus!="CANCELLED"{
  if o.Status=="PAID"{if _,err=tx.ExecContext(ctx,"UPDATE concession_orders SET status='RESERVED',updated_at=now() WHERE booking_id=? AND status='PAID'",id);err!=nil{return err}}
  continue
 }
 if o.Status!="RESERVED"&&o.Status!="PAID"{continue}
 for _,v:=range o.Items{
 if err=changeBranchStock(ctx,tx,branchID,v.ProductID,v.Quantity);err!=nil{return err}
 if err=logBranchStock(ctx,tx,branchID,v.ProductID,v.Quantity,"RELEASE",&id,nil);err!=nil{return err}
 }
 if _,err=tx.ExecContext(ctx,"UPDATE concession_orders SET status='CANCELLED',updated_at=now() WHERE booking_id=?",id);err!=nil{return err}
 };return nil
 })
}
func(s *server)orders(_ http.ResponseWriter,r *http.Request,a actor)(any,error){
 branchID,err:=explicitFulfillmentBranch(r.Context(),s.db,r,a);if err!=nil{return nil,err}
 rows:=[]order{};err=s.db.NewRaw("SELECT o.booking_id,o.pickup_code,o.status,o.total FROM concession_orders o JOIN cinema_booking_branches cb ON cb.booking_id=o.booking_id WHERE o.total>0 AND cb.branch_id=? AND EXISTS(SELECT 1 FROM bookings b JOIN payments p ON p.booking_id=b.id WHERE b.id=o.booking_id AND b.status='CONFIRMED' AND p.status='COMPLETED' AND p.amount=b.total_amount) ORDER BY o.created_at DESC LIMIT 200",branchID).Scan(r.Context(),&rows)
 if err!=nil{return nil,err};for i:=range rows{v,err:=getOrder(r.Context(),s.db,rows[i].BookingID);if err!=nil{return nil,err};rows[i]=v};return rows,nil
}
func(s *server)fulfill(w http.ResponseWriter,r *http.Request,a actor)(any,error){
 var req struct{Code string `json:"code"`;Status string `json:"status"`}
 if err:=decode(w,r,&req);err!=nil{return nil,err}
 prev:=map[string]string{"PREPARING":"PAID","READY":"PREPARING","COLLECTED":"READY"}[req.Status]
 req.Code=strings.ToLower(strings.TrimSpace(req.Code))
 if prev==""||!validID(req.Code){return nil,fail(400,"Trạng thái hoặc mã không hợp lệ")}
 err:=s.db.RunInTx(r.Context(),nil,func(ctx context.Context,tx bun.Tx)error{
  branchID,err:=explicitFulfillmentBranch(ctx,tx,r,a);if err!=nil{return err}
  var id string
  if err:=tx.NewRaw("SELECT b.id FROM bookings b JOIN concession_orders o ON o.booking_id=b.id JOIN cinema_booking_branches cb ON cb.booking_id=b.id WHERE o.pickup_code=? AND cb.branch_id=? FOR UPDATE OF b",req.Code,branchID).Scan(ctx,&id);err!=nil{return err}
  res,err:=tx.ExecContext(ctx,"UPDATE concession_orders o SET status=?,updated_at=now() WHERE o.booking_id=? AND o.status=? AND o.total>0 AND EXISTS(SELECT 1 FROM bookings b JOIN payments p ON p.booking_id=b.id WHERE b.id=o.booking_id AND b.status='CONFIRMED' AND p.status='COMPLETED' AND p.amount>=b.total_amount)",req.Status,id,prev)
  if err!=nil{return err};n,err:=res.RowsAffected();if err!=nil{return err}
  if n!=1{return fail(409,"Đơn chưa thanh toán, không đúng trạng thái hoặc đã được giao")}
  return nil
 })
 return true,err
}
func(s *server)report(_ http.ResponseWriter,r *http.Request,a actor)(any,error){
 branchID,err:=staffBranch(r.Context(),s.db,r,a);if err!=nil{return nil,err}
 type summary struct{Orders int64 `json:"orders"`;Revenue int64 `json:"revenue"`}
 var v summary;err=s.db.NewRaw("SELECT count(*) AS orders,coalesce(sum(o.total),0)::bigint AS revenue FROM concession_orders o JOIN cinema_booking_branches cb ON cb.booking_id=o.booking_id WHERE o.total>0 AND cb.branch_id=? AND EXISTS(SELECT 1 FROM payments p WHERE p.booking_id=o.booking_id AND p.status='COMPLETED')",branchID).Scan(r.Context(),&v);return v,err
}
func main(){
 dsn,secret:=os.Getenv("DB_DSN"),os.Getenv("JWT_SECRET");if dsn==""||secret==""{log.Fatal("DB_DSN and JWT_SECRET required")}
 db:=bun.NewDB(sql.OpenDB(pgdriver.NewConnector(pgdriver.WithDSN(dsn))),pgdialect.New());defer db.Close();s:=&server{db,[]byte(secret)}
 mux:=http.NewServeMux()
 mux.HandleFunc("GET /health",func(w http.ResponseWriter,r *http.Request){if err:=db.PingContext(r.Context());err!=nil{writeErr(w,err);return};output(w,200,map[string]string{"status":"ok"})})
 mux.HandleFunc("GET /api/v1/concessions/catalog",s.handle("public",s.catalog))
 mux.HandleFunc("GET /api/v1/concessions/bookings/{id}",s.handle("auth",s.readOrder))
 mux.HandleFunc("GET /api/v1/concessions/bookings/{id}/catalog",s.handle("auth",s.bookingCatalog))
 mux.HandleFunc("PUT /api/v1/concessions/bookings/{id}",s.handle("auth",s.cart))
 mux.HandleFunc("POST /api/v1/admin/concessions/bookings/batch",s.handle("auth",s.staffBatch))
 mux.HandleFunc("GET /api/v1/admin/concessions/bookings/{id}",s.handle("auth",s.staffBooking))
 mux.HandleFunc("POST /api/v1/admin/concessions/lookup",s.handle("auth",s.lookupPickup))
 mux.HandleFunc("POST /api/v1/admin/concessions/print-log",s.handle("auth",s.logPrint))
 mux.HandleFunc("GET /api/v1/admin/concessions/products",s.handle("concession_manage",s.adminCatalog))
 mux.HandleFunc("POST /api/v1/admin/concessions/products",s.handle("concession_manage",s.saveProduct))
 mux.HandleFunc("PUT /api/v1/admin/concessions/products/{id}",s.handle("concession_manage",s.saveProduct))
 mux.HandleFunc("POST /api/v1/admin/concessions/products/{id}/stock",s.handle("stock_manage",s.adjust))
 mux.HandleFunc("GET /api/v1/admin/concessions/fulfillment/branches",s.handle("concession_fulfill",s.fulfillmentBranches))
 mux.HandleFunc("GET /api/v1/admin/concessions/orders",s.handle("concession_fulfill",s.orders))
 mux.HandleFunc("POST /api/v1/admin/concessions/fulfill",s.handle("concession_fulfill",s.fulfill))
 mux.HandleFunc("GET /api/v1/admin/concessions/report",s.handle("report_food",s.report))
 go func(){t:=time.NewTicker(3*time.Second);defer t.Stop();for range t.C{ctx,cancel:=context.WithTimeout(context.Background(),8*time.Second);if err:=s.reconcile(ctx);err!=nil{log.Print(fmt.Errorf("reconcile: %w",err))};cancel()}}()
 log.Fatal((&http.Server{Addr:":8091",Handler:mux,ReadHeaderTimeout:5*time.Second,ReadTimeout:15*time.Second,WriteTimeout:20*time.Second,IdleTimeout:30*time.Second}).ListenAndServe())
}
