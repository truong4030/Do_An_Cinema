package main

import (
 "context"
 "database/sql"
 "os"
 "strings"
 "testing"

 "github.com/google/uuid"
 "github.com/uptrace/bun"
 "github.com/uptrace/bun/dialect/pgdialect"
 "github.com/uptrace/bun/driver/pgdriver"
)

// Opt-in only: a disposable migrated and seeded database.
// One transaction is rolled back, including physically promoted fixtures.
func TestPromotionWithDB(t *testing.T){
 dsn:=os.Getenv("CINEMA_TEST_DSN");if dsn==""{t.Skip("CINEMA_TEST_DSN not set; use disposable DB")}
 db:=bun.NewDB(sql.OpenDB(pgdriver.NewConnector(pgdriver.WithDSN(dsn))),pgdialect.New());defer db.Close()
 ctx:=context.Background()
 tx,err:=db.BeginTx(ctx,nil);if err!=nil{t.Fatal(err)};defer tx.Rollback()
 exec:=func(q string,args ...any){t.Helper();if _,err:=tx.ExecContext(ctx,q,args...);err!=nil{t.Fatal(err)}}
 bid,rid,sid,stid:=uuid.NewString(),uuid.NewString(),uuid.NewString(),uuid.NewString()
 var movie string
 var duration,roomNumber int
 if err:=tx.NewRaw("SELECT id,duration FROM movies WHERE status IN ('SHOWING','UPCOMING') AND duration BETWEEN 1 AND 600 LIMIT 1").Scan(ctx,&movie,&duration);err!=nil{t.Fatal("seed movie: ",err)}
 if err:=tx.NewRaw("SELECT room_number FROM rooms WHERE branch_id=? ORDER BY room_number LIMIT 1",legacyID).Scan(ctx,&roomNumber);err!=nil{t.Fatal("seed room: ",err)}
 exec("INSERT INTO cinema_branches(id,code,name,status) VALUES(?,?,?,'DRAFT')",bid,"T6B_"+strings.ToUpper(bid[:8]),"Promotion test")
 exec("INSERT INTO cinema_setup_rooms(id,branch_id,room_number,room_type,capacity) VALUES(?,?,?,'STANDARD',1)",rid,bid,roomNumber)
 exec("INSERT INTO cinema_setup_seats(id,branch_id,room_id,row_number,seat_number,seat_type,status) VALUES(?,?,?,'A','1','REGULAR','AVAILABLE')",sid,bid,rid)
 exec("INSERT INTO cinema_setup_showtimes(id,branch_id,room_id,movie_id,start_time,end_time,format,base_price) VALUES(?,?,?,?,now()+interval '1 day',now()+interval '1 day'+?*interval '1 minute','2D',65000)",stid,bid,rid,movie,duration)
 b:=branchRecord{ID:bid,Status:"DRAFT"}
 admin:=workspaceAccess{Role:"admin",UserID:"promotion-test",ManageRooms:true,ManageShowtimes:true}
 manager:=workspaceAccess{Role:"manager_staff",ManageRooms:true,ManageShowtimes:true}
 checkStatus:=func(err error,want int){t.Helper();p,ok:=err.(problem);if !ok||p.status!=want{t.Fatalf("want %d, got %v",want,err)}}
 _,err=promoteWorkspace(ctx,tx,b,manager,nil,nil);checkStatus(err,403)
 _,err=promoteWorkspace(ctx,tx,b,admin,nil,nil);checkStatus(err,409)
 if _,err:=prepareWorkspace(ctx,tx,b,admin,nil,nil);err!=nil{t.Fatal(err)}
 for i:=0;i<2;i++{
  value,err:=promoteWorkspace(ctx,tx,b,admin,nil,nil);if err!=nil{t.Fatal(err)}
  status,ok:=value.(preparationStatus);if !ok||!status.Promoted||!status.Prepared||status.CanPromote{t.Fatalf("wrong promotion status: %+v",value)}
 }
 detail,err:=workspaceDetail(ctx,tx,b,admin,nil,nil);if err!=nil{t.Fatal(err)}
 d:=detail.(workspaceData)
 if len(d.Rooms)!=1||d.Rooms[0].ID!=rid||d.Rooms[0].Status!="INACTIVE"||d.Rooms[0].ActualSeats!=1||len(d.Showtimes)!=1||d.Showtimes[0].ID!=stid{t.Fatalf("wrong physical workspace: %+v",d)}
 _,err=reopenWorkspace(ctx,tx,b,admin,nil,nil);checkStatus(err,409)
}
