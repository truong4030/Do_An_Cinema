package main

import (
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "log"
 "net/http"
 "net/url"
 "os"
 "regexp"
 "strconv"
 "strings"
 "time"
 "unicode/utf8"

 "github.com/golang-jwt/jwt/v5"
 "github.com/google/uuid"
 "github.com/uptrace/bun"
 "github.com/uptrace/bun/dialect/pgdialect"
 "github.com/uptrace/bun/driver/pgdriver"
)

const legacyID = "00000000-0000-4000-8000-000000000001"
const branchColumns = "id,code,name,city,address,phone,image_url,status"
type branchRecord struct {
 ID string `json:"id"`
 Code string `json:"code"`
 Name string `json:"name"`
 City string `json:"city"`
 Address string `json:"address"`
 Phone string `json:"phone"`
 ImageURL string `json:"image_url" bun:"image_url"`
 Status string `json:"status"`
}
type branchInput struct {
 Code string `json:"code"`
 Name string `json:"name"`
 City string `json:"city"`
 Address string `json:"address"`
 Phone string `json:"phone"`
 ImageURL string `json:"image_url"`
}
type roomPlan struct {
 RoomNumber int `json:"room_number"`
 RoomType string `json:"room_type"`
 Capacity int `json:"capacity"`
}
type existingRoom struct {
 ID string `json:"id"`
 RoomNumber int `json:"room_number"`
 RoomType string `json:"room_type"`
 Capacity int `json:"capacity"`
 ActualSeats int `json:"actual_seats"`
 Status string `json:"status"`
}
type staff struct {
 ID string `json:"id"`
 Name string `json:"name"`
 Role string `json:"role"`
 Status string `json:"status"`
 Assigned bool `json:"assigned"`
}
type branchDetail struct {
 Branch branchRecord `json:"branch"`
 Rooms []existingRoom `json:"rooms"`
 Plans []roomPlan `json:"room_plans"`
 Staff []staff `json:"staff"`
}
type problem struct { status int; message string }
func(p problem)Error()string{return p.message}
func fail(status int,message string)error{return problem{status,message}}
type server struct {db *bun.DB; secret []byte}
type handler func(http.ResponseWriter,*http.Request)(any,error)

func write(w http.ResponseWriter,status int,data any){
 w.Header().Set("Content-Type","application/json; charset=utf-8")
 w.Header().Set("Cache-Control","no-store")
 w.WriteHeader(status);_ = json.NewEncoder(w).Encode(data)
}
func replyError(w http.ResponseWriter,err error){
 var p problem
 if !errors.As(err,&p){
  if errors.Is(err,sql.ErrNoRows){p=problem{404,"Không tìm thấy dữ liệu"}} else{log.Printf("cinema: %v",err);p=problem{500,"Không thể xử lý yêu cầu"}}
 }
 write(w,p.status,map[string]any{"code":p.status,"message":p.message})
}
func decode(w http.ResponseWriter,r *http.Request,out any)error{
 d:=json.NewDecoder(http.MaxBytesReader(w,r.Body,32768));d.DisallowUnknownFields()
 if err:=d.Decode(out);err!=nil{return fail(400,"Dữ liệu không hợp lệ")}
 if err:=d.Decode(new(any));err!=io.EOF{return fail(400,"Dữ liệu không hợp lệ")}
 return nil
}
func validID(id string)bool{u,err:=uuid.Parse(id);return err==nil&&u.String()==id}
func(s *server)userID(r *http.Request)(string,error){
 raw,ok:=strings.CutPrefix(r.Header.Get("Authorization"),"Bearer ")
 if !ok||raw==""{return "",fail(401,"Vui lòng đăng nhập")}
 t,err:=jwt.Parse(raw,func(*jwt.Token)(any,error){return s.secret,nil},jwt.WithValidMethods([]string{"HS256"}),jwt.WithExpirationRequired())
 if err!=nil||!t.Valid{return "",fail(401,"Phiên đăng nhập không hợp lệ")}
 claims,ok:=t.Claims.(jwt.MapClaims);if !ok{return "",fail(401,"Token không hợp lệ")}
 id,_:=claims["userId"].(string);if id==""{return "",fail(401,"Token không hợp lệ")}
 return id,nil
}
func(s *server)admin(r *http.Request)error{
 id,err:=s.userID(r);if err!=nil{return err}
 var allowed bool
 err=s.db.NewRaw("SELECT EXISTS(SELECT 1 FROM users u JOIN roles r ON r.id=u.role_id WHERE u.id=? AND upper(u.status)='ACTIVE' AND r.name='admin')",id).Scan(r.Context(),&allowed)
 if err!=nil{return err};if !allowed{return fail(403,"Chỉ quản trị viên toàn hệ thống được quản lý chi nhánh")}
 return nil
}
func(s *server)wrap(admin bool,h handler)http.HandlerFunc{
 return func(w http.ResponseWriter,r *http.Request){
  if admin{if err:=s.admin(r);err!=nil{replyError(w,err);return}}
  data,err:=h(w,r);if err!=nil{replyError(w,err);return}
  write(w,200,map[string]any{"code":200,"data":data})
 }
}
var codePattern=regexp.MustCompile("^[A-Z0-9_-]{3,20}$")
func normalize(in *branchInput,creating bool)error{
 in.Code=strings.ToUpper(strings.TrimSpace(in.Code));in.Name=strings.TrimSpace(in.Name)
 in.City=strings.TrimSpace(in.City);in.Address=strings.TrimSpace(in.Address);in.Phone=strings.TrimSpace(in.Phone);in.ImageURL=strings.TrimSpace(in.ImageURL)
 if creating&&(!codePattern.MatchString(in.Code)||in.Code=="HQ001"){return fail(400,"Mã chi nhánh phải có 3–20 ký tự A-Z, số, gạch ngang hoặc gạch dưới; HQ001 dành cho rạp hiện tại")}
 if in.Name==""||utf8.RuneCountInString(in.Name)>150||utf8.RuneCountInString(in.City)>100||utf8.RuneCountInString(in.Address)>500||utf8.RuneCountInString(in.Phone)>40||len(in.ImageURL)>2000{return fail(400,"Tên hoặc thông tin chi nhánh không hợp lệ")}
 if in.ImageURL!=""{u,err:=url.Parse(in.ImageURL);if err!=nil||u.Scheme!="https"||u.Hostname()==""||u.User!=nil{return fail(400,"URL ảnh phải là HTTPS hợp lệ")}}
 return nil
}
func validatePlan(p roomPlan)error{
 if p.RoomNumber<1||p.RoomNumber>9999||p.Capacity<1||p.Capacity>500{return fail(400,"Số phòng phải từ 1–9999, sức chứa từ 1–500")}
 switch p.RoomType{case "STANDARD","VIP","IMAX":return nil}
 return fail(400,"Loại phòng không hợp lệ")
}
func(s *server)list(public bool)handler{return func(_ http.ResponseWriter,r *http.Request)(any,error){
 q:="SELECT "+branchColumns+" FROM cinema_branches"
 if public{q+=" WHERE status='ACTIVE'"}
 rows:=[]branchRecord{};err:=s.db.NewRaw(q+" ORDER BY code").Scan(r.Context(),&rows);return rows,err
}}
func(s *server)create(w http.ResponseWriter,r *http.Request)(any,error){
 var in branchInput
 if err:=decode(w,r,&in);err!=nil{return nil,err};if err:=normalize(&in,true);err!=nil{return nil,err}
 b:=branchRecord{ID:uuid.NewString(),Code:in.Code,Name:in.Name,City:in.City,Address:in.Address,Phone:in.Phone,ImageURL:in.ImageURL,Status:"DRAFT"}
 res,err:=s.db.ExecContext(r.Context(),"INSERT INTO cinema_branches(id,code,name,city,address,phone,image_url,status) VALUES(?,?,?,?,?,?,?,'DRAFT') ON CONFLICT(code) DO NOTHING",b.ID,b.Code,b.Name,b.City,b.Address,b.Phone,b.ImageURL)
 if err!=nil{return nil,err};n,err:=res.RowsAffected();if err!=nil{return nil,err};if n!=1{return nil,fail(409,"Mã chi nhánh đã tồn tại")}
 return b,nil
}
func(s *server)update(w http.ResponseWriter,r *http.Request)(any,error){
 id:=r.PathValue("id");if !validID(id){return nil,fail(400,"Mã định danh không hợp lệ")}
 var in branchInput
 if err:=decode(w,r,&in);err!=nil{return nil,err};if err:=normalize(&in,false);err!=nil{return nil,err}
 var b branchRecord
 err:=s.db.RunInTx(r.Context(),nil,func(ctx context.Context,tx bun.Tx)error{
  if err:=tx.NewRaw("SELECT "+branchColumns+" FROM cinema_branches WHERE id=? FOR UPDATE",id).Scan(ctx,&b);err!=nil{return err}
  if in.Code!=""&&in.Code!=b.Code{return fail(400,"Không thể đổi mã chi nhánh")}
  _,err:=tx.ExecContext(ctx,"UPDATE cinema_branches SET name=?,city=?,address=?,phone=?,image_url=?,updated_at=now() WHERE id=?",in.Name,in.City,in.Address,in.Phone,in.ImageURL,id)
  return err
 })
 if err!=nil{return nil,err}
 b.Name=in.Name;b.City=in.City;b.Address=in.Address;b.Phone=in.Phone;b.ImageURL=in.ImageURL
 return b,nil
}
func(s *server)detail(_ http.ResponseWriter,r *http.Request)(any,error){
 id:=r.PathValue("id");if !validID(id){return nil,fail(400,"Mã định danh không hợp lệ")}
 ctx:=r.Context();d:=branchDetail{Rooms:[]existingRoom{},Plans:[]roomPlan{},Staff:[]staff{}}
 err:=s.db.RunInTx(ctx,&sql.TxOptions{ReadOnly:true,Isolation:sql.LevelRepeatableRead},func(ctx context.Context,tx bun.Tx)error{
  if err:=tx.NewRaw("SELECT "+branchColumns+" FROM cinema_branches WHERE id=?",id).Scan(ctx,&d.Branch);err!=nil{return err}
  if err:=tx.NewRaw("SELECT r.id,r.room_number,r.room_type,r.capacity,r.status,(SELECT count(*) FROM seats s WHERE s.room_id=r.id) AS actual_seats FROM rooms r JOIN cinema_room_branches m ON m.room_id=r.id WHERE m.branch_id=? ORDER BY r.room_number",id).Scan(ctx,&d.Rooms);err!=nil{return err}
  if id!=legacyID&&len(d.Rooms)==0{
   if err:=tx.NewRaw("SELECT r.id,r.room_number,r.room_type,r.capacity,'READY' AS status,(SELECT count(*) FROM cinema_setup_seats s WHERE s.branch_id=r.branch_id AND s.room_id=r.id) AS actual_seats FROM cinema_setup_rooms r WHERE r.branch_id=? ORDER BY r.room_number",id).Scan(ctx,&d.Rooms);err!=nil{return err}
  }
  if err:=tx.NewRaw("SELECT room_number,room_type,capacity FROM cinema_room_plans WHERE branch_id=? ORDER BY room_number",id).Scan(ctx,&d.Plans);err!=nil{return err}
  // Display actual assignments, including HQ001; do not infer from role.
  return tx.NewRaw("SELECT u.id,u.name,r.name AS role,u.status,EXISTS(SELECT 1 FROM staff_branch_assignments a WHERE a.user_id=u.id AND a.branch_id=?) AS assigned FROM users u JOIN roles r ON r.id=u.role_id WHERE r.name IN ('manager_staff','ticket_staff') ORDER BY u.name,u.id",id).Scan(ctx,&d.Staff)
 })
 return d,err
}
func lockDraft(ctx context.Context,tx bun.Tx,id string)error{
 if !validID(id){return fail(400,"Mã định danh không hợp lệ")}
 var status string
 if err:=tx.NewRaw("SELECT status FROM cinema_branches WHERE id=? FOR UPDATE",id).Scan(ctx,&status);err!=nil{return err}
 if id==legacyID||status!="DRAFT"{return fail(409,"Chỉ được cấu hình kế hoạch tại chi nhánh đang chuẩn bị")}
 return nil
}
func(s *server)savePlan(w http.ResponseWriter,r *http.Request)(any,error){
 id:=r.PathValue("id");var p roomPlan
 if err:=decode(w,r,&p);err!=nil{return nil,err};if err:=validatePlan(p);err!=nil{return nil,err}
 err:=s.db.RunInTx(r.Context(),nil,func(ctx context.Context,tx bun.Tx)error{
  if err:=lockDraft(ctx,tx,id);err!=nil{return err}
  if err:=requireUnsealed(ctx,tx,id);err!=nil{return err}
  var exists bool
  if err:=tx.NewRaw("SELECT EXISTS(SELECT 1 FROM cinema_setup_rooms WHERE branch_id=? AND room_number=?)",id,p.RoomNumber).Scan(ctx,&exists);err!=nil{return err}
  if exists{return fail(409,"Phòng đã được khởi tạo; không tạo lại kế hoạch")}
  _,err:=tx.ExecContext(ctx,"INSERT INTO cinema_room_plans(branch_id,room_number,room_type,capacity) VALUES(?,?,?,?) ON CONFLICT(branch_id,room_number) DO UPDATE SET room_type=EXCLUDED.room_type,capacity=EXCLUDED.capacity",id,p.RoomNumber,p.RoomType,p.Capacity)
  return err
 });return p,err
}
func(s *server)deletePlan(_ http.ResponseWriter,r *http.Request)(any,error){
 id:=r.PathValue("id");n,err:=strconv.Atoi(r.PathValue("number"));if err!=nil||n<1||n>9999{return nil,fail(400,"Số phòng không hợp lệ")}
 err=s.db.RunInTx(r.Context(),nil,func(ctx context.Context,tx bun.Tx)error{
  if err:=lockDraft(ctx,tx,id);err!=nil{return err}
  if err:=requireUnsealed(ctx,tx,id);err!=nil{return err}
  _,err:=tx.ExecContext(ctx,"DELETE FROM cinema_room_plans WHERE branch_id=? AND room_number=?",id,n);return err
 });return true,err
}
func(s *server)assign(add bool)handler{return func(_ http.ResponseWriter,r *http.Request)(any,error){
 id,userID:=r.PathValue("id"),r.PathValue("user")
 if !validID(userID)||!validID(id){return nil,fail(400,"Mã nhân viên hoặc chi nhánh không hợp lệ")}
 err:=s.db.RunInTx(r.Context(),nil,func(ctx context.Context,tx bun.Tx)error{
  var status string
  if err:=tx.NewRaw("SELECT status FROM cinema_branches WHERE id=? FOR UPDATE",id).Scan(ctx,&status);err!=nil{return err}
  if status!="ACTIVE"&&status!="DRAFT"{return fail(409,"Chi nhánh không hợp lệ")}
  if !add{_,err:=tx.ExecContext(ctx,"DELETE FROM staff_branch_assignments WHERE branch_id=? AND user_id=?",id,userID);return err}
  var allowed bool
  if err:=tx.NewRaw("SELECT EXISTS(SELECT 1 FROM users u JOIN roles r ON r.id=u.role_id WHERE u.id=? AND upper(u.status)='ACTIVE' AND r.name IN ('manager_staff','ticket_staff'))",userID).Scan(ctx,&allowed);err!=nil{return err}
  if !allowed{return fail(400,"Chỉ phân công nhân viên đang hoạt động")}
  _,err:=tx.ExecContext(ctx,"INSERT INTO staff_branch_assignments(branch_id,user_id) VALUES(?,?) ON CONFLICT DO NOTHING",id,userID);return err
 });return true,err
}}
func(s *server)routes()http.Handler{
 mux:=http.NewServeMux()
 mux.HandleFunc("GET /health",s.wrap(false,func(_ http.ResponseWriter,r *http.Request)(any,error){
  var n int
  if err:=s.db.NewRaw("SELECT count(*) FROM cinema_branches WHERE id=? AND status='ACTIVE'",legacyID).Scan(r.Context(),&n);err!=nil{return nil,err}
  if n!=1{return nil,fail(503,"Chưa hoàn tất migration chi nhánh")};return map[string]bool{"ready":true},nil
 }))
 mux.HandleFunc("GET /api/v1/cinemas",s.wrap(false,s.list(true)))
 mux.HandleFunc("GET /api/v1/cinemas/showtimes",s.wrap(false,s.publicShowtimes))
 mux.HandleFunc("GET /api/v1/cinemas/showtimes/{showtime}/booking",s.wrap(false,s.saleShowtime))
 mux.HandleFunc("GET /api/v1/cinemas/showtimes/{showtime}/availability",s.wrap(false,s.saleSeatAvailability))
 mux.HandleFunc("GET /api/v1/admin/cinemas/tickets/branches",s.wrap(false,s.ticketBranches))
 mux.HandleFunc("GET /api/v1/admin/cinemas/tickets/{branch}/showtimes",s.wrap(false,s.ticketShowtimes))
 mux.HandleFunc("GET /api/v1/admin/cinemas/pos/branches",s.wrap(false,s.posBranches))
 mux.HandleFunc("GET /api/v1/admin/cinemas/pos/{branch}/showtimes",s.wrap(false,s.withPOSBranch(posShowtimes)))
 mux.HandleFunc("GET /api/v1/admin/cinemas/pos/{branch}/showtimes/{showtime}/booking",s.wrap(false,s.withPOSBranch(posBookingDetail)))
 mux.HandleFunc("GET /api/v1/admin/cinemas/pos/{branch}/showtimes/{showtime}/availability",s.wrap(false,s.withPOSBranch(posAvailability)))
 mux.HandleFunc("GET /api/v1/admin/cinemas",s.wrap(true,s.list(false)))
 mux.HandleFunc("POST /api/v1/admin/cinemas",s.wrap(true,s.create))
 s.registerOperations(mux)
 mux.HandleFunc("GET /api/v1/admin/cinemas/workspaces",s.wrap(false,s.workspaces))
 mux.HandleFunc("GET /api/v1/admin/cinemas/workspaces/{branch}",s.wrap(false,s.workspace("",workspaceDetail)))
 mux.HandleFunc("GET /api/v1/admin/cinemas/workspaces/{branch}/activation",s.wrap(false,s.workspace("",activationDetail)))
 mux.HandleFunc("POST /api/v1/admin/cinemas/workspaces/{branch}/activation",s.wrap(false,s.workspace("activate",activateBranch)))
 mux.HandleFunc("POST /api/v1/admin/cinemas/workspaces/{branch}/operational/showtimes",s.wrap(false,s.workspace("live_showtimes",createOperationalShowtime)))
 mux.HandleFunc("DELETE /api/v1/admin/cinemas/workspaces/{branch}/operational/showtimes/{showtime}",s.wrap(false,s.workspace("live_showtimes",cancelOperationalShowtime)))
 mux.HandleFunc("PATCH /api/v1/admin/cinemas/workspaces/{branch}/operational/rooms/{room}/seats/{seat}",s.wrap(false,s.workspace("live_rooms",operationalSeatStatus)))
 mux.HandleFunc("GET /api/v1/admin/cinemas/workspaces/{branch}/preparation",s.wrap(false,s.workspace("",preparationDetail)))
 mux.HandleFunc("POST /api/v1/admin/cinemas/workspaces/{branch}/preparation",s.wrap(false,s.workspace("prepare",prepareWorkspace)))
 mux.HandleFunc("POST /api/v1/admin/cinemas/workspaces/{branch}/preparation/reopen",s.wrap(false,s.workspace("prepare",reopenWorkspace)))
 mux.HandleFunc("POST /api/v1/admin/cinemas/workspaces/{branch}/preparation/promote",s.wrap(false,s.workspace("prepare",promoteWorkspace)))
 mux.HandleFunc("POST /api/v1/admin/cinemas/workspaces/{branch}/rooms",s.wrap(false,s.workspace("rooms",createSetupRoom)))
 mux.HandleFunc("GET /api/v1/admin/cinemas/workspaces/{branch}/rooms/{room}/seats",s.wrap(false,s.workspace("",workspaceSeats)))
 mux.HandleFunc("PATCH /api/v1/admin/cinemas/workspaces/{branch}/rooms/{room}/seats/{seat}",s.wrap(false,s.workspace("rooms",updateSetupSeat)))
 mux.HandleFunc("POST /api/v1/admin/cinemas/workspaces/{branch}/showtimes",s.wrap(false,s.workspace("showtimes",createDraftShowtime)))
 mux.HandleFunc("DELETE /api/v1/admin/cinemas/workspaces/{branch}/showtimes/{showtime}",s.wrap(false,s.workspace("showtimes",removeDraftShowtime)))
 mux.HandleFunc("GET /api/v1/admin/cinemas/workspaces/{branch}/inventory",s.wrap(false,s.workspace("",inventoryDetail)))
 mux.HandleFunc("PUT /api/v1/admin/cinemas/workspaces/{branch}/inventory/{product}",s.wrap(false,s.workspace("inventory",saveInventory)))
 mux.HandleFunc("GET /api/v1/admin/cinemas/{id}",s.wrap(true,s.detail))
 mux.HandleFunc("PUT /api/v1/admin/cinemas/{id}",s.wrap(true,s.update))
 mux.HandleFunc("PUT /api/v1/admin/cinemas/{id}/room-plans",s.wrap(true,s.savePlan))
 mux.HandleFunc("DELETE /api/v1/admin/cinemas/{id}/room-plans/{number}",s.wrap(true,s.deletePlan))
 mux.HandleFunc("PUT /api/v1/admin/cinemas/{id}/staff/{user}",s.wrap(true,s.assign(true)))
 mux.HandleFunc("DELETE /api/v1/admin/cinemas/{id}/staff/{user}",s.wrap(true,s.assign(false)))
 return mux
}
func main(){
 secret,dsn:=os.Getenv("JWT_SECRET"),os.Getenv("DB_DSN")
 if secret==""||dsn==""{log.Fatal("JWT_SECRET and DB_DSN are required")}
 db:=bun.NewDB(sql.OpenDB(pgdriver.NewConnector(pgdriver.WithDSN(dsn))),pgdialect.New());defer db.Close()
 db.SetMaxOpenConns(10);db.SetMaxIdleConns(5);db.SetConnMaxLifetime(5*time.Minute)
 s:=&server{db:db,secret:[]byte(secret)}
 srv:=&http.Server{Addr:":8092",Handler:s.routes(),ReadHeaderTimeout:5*time.Second,ReadTimeout:15*time.Second,WriteTimeout:20*time.Second,IdleTimeout:60*time.Second}
 log.Print("cinema-service listening on :8092 (scoped setup workspace)")
 if err:=srv.ListenAndServe();err!=nil&&!errors.Is(err,http.ErrServerClosed){log.Fatal(fmt.Errorf("cinema service: %w",err))}
}
