package main

import (
 "context"
 "database/sql"
 "errors"
 "net/http/httptest"
 "os"
 "testing"
 "time"

 "github.com/golang-jwt/jwt/v5"
 "github.com/google/uuid"
 "github.com/uptrace/bun"
 "github.com/uptrace/bun/dialect/pgdialect"
 "github.com/uptrace/bun/driver/pgdriver"
)

func TestPOSRequiresAuthentication(t *testing.T){
 s:=&server{secret:[]byte("pos-test")}
 base:="/api/v1/admin/cinemas/pos/"
 for _,path:=range []string{"branches",legacyID+"/showtimes",legacyID+"/showtimes/"+uuid.NewString()+"/booking",legacyID+"/showtimes/"+uuid.NewString()+"/availability"}{
  w:=httptest.NewRecorder()
  s.routes().ServeHTTP(w,httptest.NewRequest("GET",base+path,nil))
  if w.Code!=401{t.Fatalf("%s got %d: %s",path,w.Code,w.Body.String())}
 }
 token,err:=jwt.NewWithClaims(jwt.SigningMethodHS256,jwt.MapClaims{"userId":"fixture","exp":time.Now().Add(time.Hour).Unix()}).SignedString(s.secret)
 if err!=nil{t.Fatal(err)}
 r:=httptest.NewRequest("GET",base+"bad/showtimes",nil);r.Header.Set("Authorization","Bearer "+token)
 w:=httptest.NewRecorder();s.routes().ServeHTTP(w,r)
 if w.Code!=400{t.Fatalf("malformed branch: %d",w.Code)}
}

// Opt-in, disposable seeded DB only. All assignment and user fixtures roll back.
func TestPOSAssignmentWithDB(t *testing.T){
 dsn:=os.Getenv("CINEMA_TEST_DSN");if dsn==""{t.Skip("CINEMA_TEST_DSN not set; use disposable DB")}
 db:=bun.NewDB(sql.OpenDB(pgdriver.NewConnector(pgdriver.WithDSN(dsn))),pgdialect.New());defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),20*time.Second);defer cancel()
 tx,err:=db.BeginTx(ctx,nil);if err!=nil{t.Fatal(err)};defer tx.Rollback()
 exec:=func(q string,args ...any){t.Helper();if _,err:=tx.ExecContext(ctx,q,args...);err!=nil{t.Fatal(err)}}
 user:=func(role,status string)string{
  t.Helper();var rid string
  if err:=tx.NewRaw("SELECT id FROM roles WHERE name=?",role).Scan(ctx,&rid);err!=nil{t.Fatal(err)}
  id:=uuid.NewString()
  exec("INSERT INTO users(id,name,email,password,status,role_id,created_at) VALUES(?,?,?,?,?,?,now())",id,"POS test",id+"@example.invalid","not-a-real-password",status,rid)
  return id
 }
 staff,admin,customer:=user("ticket_staff","ACTIVE"),user("admin","ACTIVE"),user("customer","ACTIVE")
 code:=func(err error,want int){t.Helper();var p problem;if !errors.As(err,&p)||p.status!=want{t.Fatalf("wanted %d, got %v",want,err)}}
 a,err:=loadPOSActor(ctx,tx,staff);if err!=nil{t.Fatal("seed ticket_staff with ticket_issue and payment_process: ",err)}
 code(requirePOSBranch(ctx,tx,staff,legacyID,a),403)
 exec("INSERT INTO staff_branch_assignments(user_id,branch_id) VALUES(?,?)",staff,legacyID)
 if err=requirePOSBranch(ctx,tx,staff,legacyID,a);err!=nil{t.Fatal(err)}
 draft:="00000000-0000-4000-8000-000000000002"
 code(requirePOSBranch(ctx,tx,staff,draft,a),403)
 exec("INSERT INTO staff_branch_assignments(user_id,branch_id) VALUES(?,?)",staff,draft)
 code(requirePOSBranch(ctx,tx,staff,draft,a),404)
 aa,err:=loadPOSActor(ctx,tx,admin);if err!=nil{t.Fatal(err)}
 if err=requirePOSBranch(ctx,tx,admin,legacyID,aa);err!=nil{t.Fatal(err)}
 code(requirePOSBranch(ctx,tx,admin,draft,aa),404)
 _,err=loadPOSActor(ctx,tx,customer);code(err,403)
 exec("DELETE FROM staff_branch_assignments WHERE user_id=? AND branch_id=?",staff,legacyID)
 code(requirePOSBranch(ctx,tx,staff,legacyID,a),403)
}
