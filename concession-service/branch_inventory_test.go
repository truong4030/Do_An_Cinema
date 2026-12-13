package main

import (
 "context"
 "database/sql"
 "net/http/httptest"
 "os"
 "testing"

 "github.com/google/uuid"
 "github.com/uptrace/bun"
 "github.com/uptrace/bun/dialect/pgdialect"
 "github.com/uptrace/bun/driver/pgdriver"
)

func TestRequestedBranch(t *testing.T){
 for _,tc:=range []struct{query,want string;invalid bool}{
  {"",legacyBranchID,false},
  {"?branch_id=00000000-0000-4000-8000-000000000002","00000000-0000-4000-8000-000000000002",false},
  {"?branch_id=bad","",true},
 }{
  got,err:=requestedBranch(httptest.NewRequest("GET","/catalog"+tc.query,nil))
  if (err!=nil)!=tc.invalid||got!=tc.want{t.Fatalf("query=%s got=%s err=%v",tc.query,got,err)}
 }
}

// Optional integration test, against an isolated, migrated development DB.
// All fixture writes are inside a rolled-back transaction.
func TestBranchStockIsolation(t *testing.T){
 dsn:=os.Getenv("CONCESSION_TEST_DSN");if dsn==""{t.Skip("set CONCESSION_TEST_DSN for PostgreSQL integration")}
 ctx:=context.Background()
 db:=bun.NewDB(sql.OpenDB(pgdriver.NewConnector(pgdriver.WithDSN(dsn))),pgdialect.New());defer db.Close()
 tx,err:=db.BeginTx(ctx,nil);if err!=nil{t.Fatal(err)};defer tx.Rollback()
 id:="test-"+uuid.NewString()
 hq2:="00000000-0000-4000-8000-000000000002"
 hq3:="00000000-0000-4000-8000-000000000003"
 if _,err=tx.ExecContext(ctx,"INSERT INTO concession_products(id,name,category,price,stock,active) VALUES(?,'Stock test','DRINK',25000,40,true)",id);err!=nil{t.Fatal(err)}
 if _,err=tx.ExecContext(ctx,"INSERT INTO cinema_setup_inventory(branch_id,product_id,price,stock,enabled) VALUES(?,?,27000,5,true),(?,?,30000,9,true)",hq2,id,hq3,id);err!=nil{t.Fatal(err)}
 p,err:=lockBranchProduct(ctx,tx,hq2,id);if err!=nil||p.Stock!=5||p.Price!=27000{t.Fatalf("branch product=%+v err=%v",p,err)}
 if err=changeBranchStock(ctx,tx,hq2,id,-3);err!=nil{t.Fatal(err)}
 if err=changeBranchStock(ctx,tx,hq2,id,-3);err==nil{t.Fatal("oversell accepted")}
 for _,tc:=range []struct{branch string;stock int;rev int64}{{legacyBranchID,40,0},{hq2,2,2},{hq3,9,1}}{
  var stock int;var rev int64
  if err=tx.NewRaw("SELECT stock,revision FROM cinema_concession_inventory WHERE branch_id=? AND id=?",tc.branch,id).Scan(ctx,&stock,&rev);err!=nil||stock!=tc.stock||rev!=tc.rev{t.Fatalf("branch %s stock=%d revision=%d err=%v",tc.branch,stock,rev,err)}
 }
 if err=changeBranchStock(ctx,tx,hq2,id,3);err!=nil{t.Fatal(err)}
 p,err=lockBranchProduct(ctx,tx,hq2,id);if err!=nil||p.Stock!=5{t.Fatalf("release stock=%d err=%v",p.Stock,err)}
 if err=logBranchStock(ctx,tx,hq2,id,3,"TEST_RELEASE",nil,nil);err!=nil{t.Fatal(err)}
}
