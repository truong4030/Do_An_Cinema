package main

import (
 "context"
 "database/sql"
 "errors"
 "fmt"
 "net/http"
 "strings"
 "time"
 "unicode/utf8"

 "github.com/uptrace/bun"
)

type inventoryProduct struct {
 ID string `json:"id"`
 Name string `json:"name"`
 Category string `json:"category"`
 Price int64 `json:"price"`
 Stock int `json:"stock"`
 Enabled bool `json:"enabled"`
 Revision int64 `json:"revision"`
 Configured bool `json:"configured"`
}
type inventoryEntry struct {
 Price int64 `json:"price"`
 Stock int `json:"stock"`
 Enabled bool `json:"enabled"`
 Revision int64 `json:"revision"`
 Reason string `json:"reason"`
}
type inventoryLog struct {
 ID int64 `json:"id"`
 ProductID string `json:"product_id"`
 ProductName string `json:"product_name"`
 ActorName string `json:"actor_name"`
 OldStock int `json:"old_stock"`
 NewStock int `json:"new_stock"`
 OldPrice *int64 `json:"old_price"`
 NewPrice int64 `json:"new_price"`
 OldEnabled *bool `json:"old_enabled"`
 NewEnabled bool `json:"new_enabled"`
 Reason string `json:"reason"`
 CreatedAt time.Time `json:"created_at"`
}
type inventoryResponse struct {
 Products []inventoryProduct `json:"products"`
 Movements []map[string]any `json:"movements"`
 Logs []inventoryLog `json:"logs"`
}
func validateInventory(in *inventoryEntry)error{
 in.Reason=strings.TrimSpace(in.Reason)
 if in.Price<1||in.Price>10000000||in.Stock<0||in.Stock>1000000||in.Revision<0||in.Revision>=9223372036854775806||in.Reason==""||utf8.RuneCountInString(in.Reason)>250{return fail(400,"Giá, tồn kho, phiên bản hoặc lý do điều chỉnh không hợp lệ")}
 return nil
}
func inventoryDetail(ctx context.Context,tx bun.Tx,b branchRecord,a workspaceAccess,_ http.ResponseWriter,_ *http.Request)(any,error){
 if !a.ManageInventory||b.Status=="DRAFT"&&!a.Setup{return nil,fail(403,"Không có quyền quản lý bỏng nước")}
 result:=inventoryResponse{Products:[]inventoryProduct{},Logs:[]inventoryLog{}}
 history,err:=can(ctx,tx,a.UserID,"stock_history");if err!=nil{return nil,err}
 result.Movements=[]map[string]any{}
 if history{
  if err=tx.NewRaw("SELECT l.id,p.name,l.delta,l.reason,l.created_at,coalesce(u.name,'Hệ thống') AS actor_name FROM concession_stock_log l JOIN concession_products p ON p.id=l.product_id LEFT JOIN users u ON u.id=l.actor_id WHERE l.branch_id=? ORDER BY l.id DESC LIMIT 100",b.ID).Scan(ctx,&result.Movements);err!=nil{return nil,err}
 }
 if b.ID==legacyID{
  err:=tx.NewRaw("SELECT id,name,category,price,stock,active AS enabled,xmin::text::bigint AS revision,true AS configured FROM concession_products ORDER BY category,name,id").Scan(ctx,&result.Products)
  return result,err
 }
 // The global catalog is shared, but the legacy stock is deliberately never
 // used as a default for the new branch. Price is a suggested initial value.
 if err:=tx.NewRaw("SELECT p.id,p.name,p.category,coalesce(i.price,p.price) AS price,coalesce(i.stock,0) AS stock,coalesce(i.enabled,false) AS enabled,coalesce(i.revision,0) AS revision,(i.product_id IS NOT NULL) AS configured FROM concession_products p LEFT JOIN cinema_setup_inventory i ON i.product_id=p.id AND i.branch_id=? ORDER BY p.category,p.name,p.id",b.ID).Scan(ctx,&result.Products);err!=nil{return nil,err}
 if !history{return result,nil}
 err=tx.NewRaw("SELECT l.id,l.product_id,p.name AS product_name,l.actor_name,l.old_stock,l.new_stock,l.old_price,l.new_price,l.old_enabled,l.new_enabled,l.reason,l.created_at FROM cinema_setup_inventory_log l JOIN concession_products p ON p.id=l.product_id WHERE l.branch_id=? ORDER BY l.id DESC LIMIT 100",b.ID).Scan(ctx,&result.Logs)
 return result,err
}
func saveInventory(ctx context.Context,tx bun.Tx,b branchRecord,a workspaceAccess,w http.ResponseWriter,r *http.Request)(any,error){
 if !a.ManageInventory||b.Status=="DRAFT"&&!a.Setup{return nil,fail(403,"Không có quyền quản lý bỏng nước")}
 productID:=r.PathValue("product")
 if productID==""||len(productID)>100{return nil,fail(400,"Mã sản phẩm không hợp lệ")}
 var in inventoryEntry
 if err:=decode(w,r,&in);err!=nil{return nil,err};if err:=validateInventory(&in);err!=nil{return nil,err}
 var name,category string
 var suggested int64
 if err:=tx.NewRaw("SELECT name,category,price FROM concession_products WHERE id=? FOR UPDATE",productID).Scan(ctx,&name,&category,&suggested);err!=nil{return nil,err}
 var old inventoryEntry
 var err error
 if b.ID==legacyID{
  err=tx.NewRaw("SELECT price,stock,active AS enabled,xmin::text::bigint AS revision FROM concession_products WHERE id=?",productID).Scan(ctx,&old)
 }else{
 err=tx.NewRaw("SELECT price,stock,enabled,revision FROM cinema_setup_inventory WHERE branch_id=? AND product_id=? FOR UPDATE",b.ID,productID).Scan(ctx,&old)
 }
 if err!=nil&&!errors.Is(err,sql.ErrNoRows){return nil,err}
 exists:=err==nil
 if !exists{old.Price=suggested}
 if in.Price!=old.Price{if err:=needed(ctx,tx,a.UserID,"stock_price");err!=nil{return nil,err}}
 if in.Stock!=old.Stock||in.Enabled!=old.Enabled||(!exists&&in.Price==old.Price){if err:=needed(ctx,tx,a.UserID,"stock_manage");err!=nil{return nil,err}}
 if old.Revision!=in.Revision{return nil,fail(409,"Dữ liệu đã thay đổi. Tải lại kho trước khi điều chỉnh.")}
 // Preserve room for stock that can be released from reserved orders.
 if b.Status=="ACTIVE"{
  var held int64
  if err:=tx.NewRaw("SELECT coalesce(sum(i.quantity),0)::bigint FROM concession_order_items i JOIN concession_orders o ON o.booking_id=i.booking_id JOIN cinema_booking_branches x ON x.booking_id=o.booking_id WHERE x.branch_id=? AND i.product_id=? AND o.status IN ('RESERVED','PAID')",b.ID,productID).Scan(ctx,&held);err!=nil{return nil,err}
  if int64(in.Stock)+held>1000000{return nil,fail(409,"Tồn kho cộng hàng đang giữ vượt giới hạn")}
 }
 if exists&&old.Price==in.Price&&old.Stock==in.Stock&&old.Enabled==in.Enabled{
  return inventoryProduct{ID:productID,Name:name,Category:category,Price:old.Price,Stock:old.Stock,Enabled:old.Enabled,Revision:old.Revision,Configured:true},nil
 }
 revision:=old.Revision+1
 if b.ID==legacyID{
  if err=tx.NewRaw("UPDATE concession_products SET price=?,stock=?,active=?,updated_at=now() WHERE id=? RETURNING xmin::text::bigint",in.Price,in.Stock,in.Enabled,productID).Scan(ctx,&revision);err!=nil{return nil,err}
  reason:=fmt.Sprintf("%s · Giá %d → %d · Bán %t → %t",in.Reason,old.Price,in.Price,old.Enabled,in.Enabled)
  if _,err=tx.ExecContext(ctx,"INSERT INTO concession_stock_log(product_id,branch_id,actor_id,delta,reason) VALUES(?,?,?,?,?)",productID,b.ID,a.UserID,in.Stock-old.Stock,reason);err!=nil{return nil,err}
  return inventoryProduct{ID:productID,Name:name,Category:category,Price:in.Price,Stock:in.Stock,Enabled:in.Enabled,Revision:revision,Configured:true},nil
 }
 var oldPrice *int64
 var oldEnabled *bool
 if exists{
  oldPrice=&old.Price;oldEnabled=&old.Enabled
  res,err:=tx.ExecContext(ctx,"UPDATE cinema_setup_inventory SET price=?,stock=?,enabled=?,revision=?,updated_at=now() WHERE branch_id=? AND product_id=? AND revision=?",in.Price,in.Stock,in.Enabled,revision,b.ID,productID,old.Revision)
  if err!=nil{return nil,err};n,err:=res.RowsAffected();if err!=nil{return nil,err};if n!=1{return nil,fail(409,"Dữ liệu kho đã thay đổi")}
 }else{
  if _,err:=tx.ExecContext(ctx,"INSERT INTO cinema_setup_inventory(branch_id,product_id,price,stock,enabled,revision) VALUES(?,?,?,?,?,?)",b.ID,productID,in.Price,in.Stock,in.Enabled,revision);err!=nil{return nil,err}
 }
 var actorName string
 if err:=tx.NewRaw("SELECT name FROM users WHERE id=?",a.UserID).Scan(ctx,&actorName);err!=nil{return nil,err}
 if _,err:=tx.ExecContext(ctx,"INSERT INTO cinema_setup_inventory_log(branch_id,product_id,actor_id,actor_name,old_stock,new_stock,old_price,new_price,old_enabled,new_enabled,reason) VALUES(?,?,?,?,?,?,?,?,?,?,?)",b.ID,productID,a.UserID,actorName,old.Stock,in.Stock,oldPrice,in.Price,oldEnabled,in.Enabled,in.Reason);err!=nil{return nil,err}
 return inventoryProduct{ID:productID,Name:name,Category:category,Price:in.Price,Stock:in.Stock,Enabled:in.Enabled,Revision:revision,Configured:true},nil
}
