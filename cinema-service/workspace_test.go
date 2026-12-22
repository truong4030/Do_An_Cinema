package main

import (
 "bytes"
 "context"
 "database/sql"
 "encoding/json"
  "net/http/httptest"
 "os"
 "strings"
 "testing"
 "time"

 "github.com/golang-jwt/jwt/v5"
 "github.com/google/uuid"
 "github.com/uptrace/bun"
 "github.com/uptrace/bun/dialect/pgdialect"
 "github.com/uptrace/bun/driver/pgdriver"
)

func TestWorkspaceLayouts(t *testing.T){
 for _,kind:=range []string{"STANDARD","VIP","IMAX"}{
  for n:=1;n<=500;n++{
   seats,err:=BuildSeatLayout(kind,n)
   if err!=nil||len(seats)!=n{t.Fatalf("%s/%d: %v",kind,n,err)}
   seen:=map[string]bool{}
   for _,s:=range seats{k:=s.Row+":"+s.Number;if seen[k]{t.Fatalf("duplicate %s",k)};seen[k]=true}
  }
 }
}
func TestWorkspaceAnonymous(t *testing.T){
 s:=&server{secret:[]byte("test-secret")}
 p:="/api/v1/admin/cinemas/workspaces"
 id:="00000000-0000-4000-8000-000000000002"
 for _,tc:=range []struct{method,path string}{
  {"GET",p},{"GET",p+"/"+id},{"POST",p+"/"+id+"/rooms"},
  {"GET",p+"/"+id+"/inventory"},{"PUT",p+"/"+id+"/inventory/"+id},
  {"GET",p+"/"+id+"/rooms/"+id+"/seats"},{"PATCH",p+"/"+id+"/rooms/"+id+"/seats/"+id},
  {"POST",p+"/"+id+"/showtimes"},{"DELETE",p+"/"+id+"/showtimes/"+id},
 }{
  w:=httptest.NewRecorder();s.routes().ServeHTTP(w,httptest.NewRequest(tc.method,tc.path,nil))
  if w.Code!=401{t.Fatalf("%s %s: %d",tc.method,tc.path,w.Code)}
 }
}
func TestScheduleInput(t *testing.T){
 now:=time.Date(2026,12,13,0,0,0,0,time.UTC)
 in:=scheduleInput{RoomID:uuid.NewString(),MovieID:uuid.NewString(),StartTime:now.Add(time.Hour),Format:"2D",BasePrice:65000}
 if err:=validateSchedule(in,now);err!=nil{t.Fatal(err)}
 for _,bad:=range []scheduleInput{
  {RoomID:in.RoomID,MovieID:in.MovieID,StartTime:now,Format:"2D",BasePrice:65000},
  {RoomID:in.RoomID,MovieID:in.MovieID,StartTime:in.StartTime,Format:"4D",BasePrice:65000},
  {RoomID:in.RoomID,MovieID:in.MovieID,StartTime:in.StartTime,Format:"2D",BasePrice:0},
 }{if validateSchedule(bad,now)==nil{t.Fatal("invalid schedule accepted")}}
}

// Opt-in only. Use a disposable migrated and seeded database, never live data.
// Fixtures are uniquely named and cleaned up after the test.
func TestWorkspaceAPIWithDB(t *testing.T){
 dsn:=os.Getenv("CINEMA_TEST_DSN");if dsn==""{t.Skip("CINEMA_TEST_DSN not set; use disposable DB")}
 db:=bun.NewDB(sql.OpenDB(pgdriver.NewConnector(pgdriver.WithDSN(dsn))),pgdialect.New())
 defer db.Close()
 ctx:=context.Background()
 exec:=func(q string,args ...any){t.Helper();if _,err:=db.ExecContext(ctx,q,args...);err!=nil{t.Fatal(err)}}
 // Clean up before db.Close even on a fatal assertion.
 ids:=[]string{uuid.NewString(),uuid.NewString(),uuid.NewString()}
 a,b,movie,product:=uuid.NewString(),uuid.NewString(),uuid.NewString(),uuid.NewString()
 defer func(){
  for _,q:=range []string{
   "DELETE FROM cinema_branch_preparations WHERE branch_id IN (?,?)",
   "DELETE FROM cinema_setup_inventory_log WHERE branch_id IN (?,?)",
   "DELETE FROM cinema_setup_inventory WHERE branch_id IN (?,?)",
   "DELETE FROM cinema_setup_showtimes WHERE branch_id IN (?,?)",
   "DELETE FROM cinema_setup_rooms WHERE branch_id IN (?,?)",
   "DELETE FROM cinema_room_plans WHERE branch_id IN (?,?)",
   "DELETE FROM staff_branch_assignments WHERE branch_id IN (?,?)",
   "DELETE FROM cinema_branches WHERE id IN (?,?)",
  }{if _,err:=db.ExecContext(ctx,q,a,b);err!=nil{t.Errorf("cleanup: %v",err)}}
  if _,err:=db.ExecContext(ctx,"DELETE FROM concession_products WHERE id=?",product);err!=nil{t.Errorf("cleanup product: %v",err)}
  if _,err:=db.ExecContext(ctx,"DELETE FROM movies WHERE id=?",movie);err!=nil{t.Errorf("cleanup movie: %v",err)}
  for _,id:=range ids{if _,err:=db.ExecContext(ctx,"DELETE FROM users WHERE id=?",id);err!=nil{t.Errorf("cleanup user: %v",err)}}
 }()
 for i,role:=range []string{"admin","manager_staff","customer"}{
  var rid string
  if err:=db.NewRaw("SELECT id FROM roles WHERE name=?",role).Scan(ctx,&rid);err!=nil{t.Fatal("seed roles first: ",err)}
  exec("INSERT INTO users(id,name,email,password,status,role_id,created_at) VALUES(?,?,?,?, 'ACTIVE',?,now())",ids[i],"Workspace test",ids[i]+"@example.invalid","not-a-real-password",rid)
 }
 var perms int
 if err:=db.NewRaw("SELECT count(DISTINCT p.code) FROM roles r JOIN role_permissions rp ON rp.role_id=r.id JOIN permissions p ON p.id=rp.permission_id WHERE r.name='manager_staff' AND p.code IN ('seat_manage','showtime_manage')").Scan(ctx,&perms);err!=nil{t.Fatal(err)}
 if perms!=2{t.Fatal("test DB manager_staff needs default seat_manage and showtime_manage")}
 for _,id:=range []string{a,b}{exec("INSERT INTO cinema_branches(id,code,name,status) VALUES(?,?,?,'DRAFT')",id,"T"+strings.ToUpper(id[:8]),"Workspace test")}
 exec("INSERT INTO staff_branch_assignments(user_id,branch_id) VALUES(?,?)",ids[1],a)
 exec("INSERT INTO movies(id,title,slug,duration,status,created_at) VALUES(?,?,?,120,'SHOWING',now())",movie,"Workspace test",movie)
 exec("INSERT INTO concession_products(id,name,category,price,stock,active) VALUES(?,?,'DRINK',25000,17,true)",product,"Workspace test drink")
 secret:=[]byte("workspace-test-secret")
 s:=&server{db:db,secret:secret};router:=s.routes()
 request:=func(method,path,user string,body any,want int)json.RawMessage{
  t.Helper();raw,_:=json.Marshal(body);r:=httptest.NewRequest(method,path,bytes.NewReader(raw))
  if user!=""{token,err:=jwt.NewWithClaims(jwt.SigningMethodHS256,jwt.MapClaims{"userId":user,"exp":time.Now().Add(time.Hour).Unix()}).SignedString(secret);if err!=nil{t.Fatal(err)};r.Header.Set("Authorization","Bearer "+token)}
  w:=httptest.NewRecorder();router.ServeHTTP(w,r)
  if w.Code!=want{t.Fatalf("%s %s got %d want %d: %s",method,path,w.Code,want,w.Body.String())}
  var out struct{Data json.RawMessage `json:"data"`}
  if err:=json.Unmarshal(w.Body.Bytes(),&out);err!=nil{t.Fatal(err)}
  return out.Data
 }
 base:="/api/v1/admin/cinemas/workspaces"
 admin,manager,customer:=ids[0],ids[1],ids[2]
 request("GET",base,customer,nil,403)
 request("GET",base+"/"+a,manager,nil,200)
 request("GET",base+"/"+b,manager,nil,403)
 request("GET",base+"/"+b,admin,nil,200)
 p:=roomPlan{1,"VIP",80}
 request("POST",base+"/"+b+"/rooms",manager,p,403)
 request("POST",base+"/"+legacyID+"/rooms",admin,p,409)
 var ra,rb,again existingRoom
 for _,tc:=range []struct{branch,user string;out *existingRoom}{{a,manager,&ra},{b,admin,&rb},{a,manager,&again}}{
  if err:=json.Unmarshal(request("POST",base+"/"+tc.branch+"/rooms",tc.user,p,200),tc.out);err!=nil{t.Fatal(err)}
  if tc.out.ActualSeats!=80{t.Fatalf("wrong seat count: %+v",tc.out)}
 }
 if ra.ID==rb.ID||ra.ID!=again.ID{t.Fatal("branch isolation or idempotency failed")}
 request("POST",base+"/"+a+"/rooms",manager,roomPlan{1,"IMAX",200},409)
 var seats []setupSeat
 if err:=json.Unmarshal(request("GET",base+"/"+a+"/rooms/"+ra.ID+"/seats",manager,nil,200),&seats);err!=nil{t.Fatal(err)}
 if len(seats)!=80{t.Fatal("seat count mismatch")}
 request("GET",base+"/"+a+"/rooms/"+rb.ID+"/seats",manager,nil,404)
 request("PATCH",base+"/"+b+"/rooms/"+ra.ID+"/seats/"+seats[0].ID,admin,map[string]string{"status":"BLOCKED"},404)
 request("PATCH",base+"/"+a+"/rooms/"+ra.ID+"/seats/"+seats[0].ID,manager,map[string]string{"status":"MAINTENANCE"},200)
 now:=time.Now().Add(24*time.Hour).Truncate(time.Minute)
 sched:=scheduleInput{RoomID:ra.ID,MovieID:movie,StartTime:now,Format:"2D",BasePrice:65000}
 request("POST",base+"/"+b+"/showtimes",admin,sched,404)
 var st draftShowtime
 if err:=json.Unmarshal(request("POST",base+"/"+a+"/showtimes",manager,sched,200),&st);err!=nil{t.Fatal(err)}
 if st.EndTime.Sub(st.StartTime)!=120*time.Minute{t.Fatal("duration mismatch")}
 sched.StartTime=now.Add(120*time.Minute)
 request("POST",base+"/"+a+"/showtimes",manager,sched,409)
 sched.StartTime=now.Add(135*time.Minute)
 request("POST",base+"/"+a+"/showtimes",manager,sched,200)
 request("DELETE",base+"/"+b+"/showtimes/"+st.ID,admin,nil,404)
 var leaked bool
 if err:=db.NewRaw("SELECT EXISTS(SELECT 1 FROM rooms WHERE id IN (?,?)) OR EXISTS(SELECT 1 FROM showtimes WHERE id=?)",ra.ID,rb.ID,st.ID).Scan(ctx,&leaked);err!=nil{t.Fatal(err)}
 if leaked{t.Fatal("setup data leaked into sales tables")}
 exec("DELETE FROM staff_branch_assignments WHERE user_id=? AND branch_id=?",manager,a)
 request("GET",base+"/"+a,manager,nil,403)
 request("POST",base+"/"+a+"/rooms",manager,p,403)
 // Admin can seal a valid workspace; a branch without showtimes is blocked.
 request("POST",base+"/"+b+"/preparation",admin,nil,409)
 var prep preparationStatus
 if err:=json.Unmarshal(request("GET",base+"/"+a+"/preparation",admin,nil,200),&prep);err!=nil{t.Fatal(err)}
 if !prep.CanPrepare||prep.Rooms!=1||prep.Seats!=80||prep.FutureShowtimes!=2{t.Fatalf("preparation: %+v",prep)}
 request("POST",base+"/"+a+"/preparation",admin,nil,200)
 request("POST",base+"/"+a+"/preparation",admin,nil,200)
 request("DELETE",base+"/"+a+"/showtimes/"+st.ID,admin,nil,409)
 request("GET","/api/v1/cinemas/showtimes?branch_id="+a,"",nil,404)
 var preparedCount int
 if err:=db.NewRaw("SELECT count(*) FROM cinema_branch_showtimes WHERE branch_id=? AND source='PREPARED'",a).Scan(ctx,&preparedCount);err!=nil||preparedCount!=2{t.Fatalf("prepared showtimes=%d err=%v",preparedCount,err)}
 request("POST",base+"/"+a+"/preparation/reopen",admin,nil,200)
 request("DELETE",base+"/"+a+"/showtimes/"+st.ID,admin,nil,200)
 // Inventory uses distinct branch balances and never writes live HQ001 stock.
 inv:=inventoryEntry{Price:27000,Stock:45,Enabled:true,Revision:0,Reason:"initial setup"}
 request("GET",base+"/"+a+"/inventory",customer,nil,403)
 request("PUT",base+"/"+a+"/inventory/"+product,manager,inv,403)
 request("PUT",base+"/"+legacyID+"/inventory/"+product,admin,inv,409)
 request("PUT",base+"/"+a+"/inventory/"+product,admin,inv,200)
 request("PUT",base+"/"+a+"/inventory/"+product,admin,inv,409)
 inv.Stock=22;inv.Price=30000
 request("PUT",base+"/"+b+"/inventory/"+product,admin,inv,200)
 var got int
 if err:=db.NewRaw("SELECT stock FROM concession_products WHERE id=?",product).Scan(ctx,&got);err!=nil||got!=17{t.Fatalf("legacy stock changed: %d %v",got,err)}
 for _,tc:=range []struct{branch string;stock int}{{a,45},{b,22}}{
  var data inventoryResponse
  if err:=json.Unmarshal(request("GET",base+"/"+tc.branch+"/inventory",admin,nil,200),&data);err!=nil{t.Fatal(err)}
  found:=false
  for _,p:=range data.Products{if p.ID==product{found=true;if p.Stock!=tc.stock||p.Revision!=1{t.Fatalf("wrong inventory: %+v",p)}}}
  if !found||len(data.Logs)!=1{t.Fatal("inventory or audit missing")}
 }
 inv.Revision=1;inv.Stock=-1
 request("PUT",base+"/"+b+"/inventory/"+product,admin,inv,400)

}
