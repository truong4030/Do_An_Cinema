package main

import (
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
)

func TestNormalize(t *testing.T){
 in:=branchInput{Code:" hq005 ",Name:" Rạp thử ",City:" Hà Nội ",ImageURL:"https://example.com/photo.png"}
 if err:=normalize(&in,true);err!=nil{t.Fatal(err)}
 if in.Code!="HQ005"||in.Name!="Rạp thử"||in.City!="Hà Nội"{t.Fatalf("not normalized: %+v",in)}
 for _,x:=range []branchInput{
  {Code:"HQ001",Name:"test"},{Code:"a/b",Name:"test"},{Code:"HQ006",Name:" "},
  {Code:"HQ006",Name:"test",ImageURL:"javascript:alert(1)"},
  {Code:"HQ006",Name:"test",ImageURL:"https://user:pass@example.com"},
 }{if normalize(&x,true)==nil{t.Fatalf("accepted invalid input: %+v",x)}}
}
func TestValidatePlan(t *testing.T){
 for _,p:=range []roomPlan{{1,"STANDARD",150},{1,"VIP",80},{1,"IMAX",200},{9999,"VIP",500}}{
  if err:=validatePlan(p);err!=nil{t.Fatalf("%+v: %v",p,err)}
 }
 for _,p:=range []roomPlan{{0,"VIP",80},{1,"VIP",0},{1,"VIP",501},{1,"INVALID",80},{10000,"VIP",80}}{
  if validatePlan(p)==nil{t.Fatalf("accepted invalid plan: %+v",p)}
 }
}
func TestAdminRoutesRejectAnonymous(t *testing.T){
 s:=&server{secret:[]byte("test-only")}
 id:="00000000-0000-4000-8000-000000000002"
 for _,test:=range []struct{method,path string}{
  {"GET","/api/v1/admin/cinemas"},{"POST","/api/v1/admin/cinemas"},
  {"GET","/api/v1/admin/cinemas/"+id},{"PUT","/api/v1/admin/cinemas/"+id},
  {"PUT","/api/v1/admin/cinemas/"+id+"/room-plans"},
  {"DELETE","/api/v1/admin/cinemas/"+id+"/room-plans/1"},
  {"PUT","/api/v1/admin/cinemas/"+id+"/staff/"+id},
  {"DELETE","/api/v1/admin/cinemas/"+id+"/staff/"+id},
 }{
  r:=httptest.NewRequest(test.method,test.path,nil);w:=httptest.NewRecorder()
  s.routes().ServeHTTP(w,r)
  if w.Code!=http.StatusUnauthorized{t.Fatalf("%s %s: %d",test.method,test.path,w.Code)}
 }
}
func TestDecodeRejectsStatusAndTrailingJSON(t *testing.T){
 for _,body:=range []string{
  `{"code":"HQ005","name":"test","status":"ACTIVE"}`,
  `{"code":"HQ005","name":"test"} {}`,
 }{
  r:=httptest.NewRequest("POST","/",strings.NewReader(body));w:=httptest.NewRecorder()
  var in branchInput
  if decode(w,r,&in)==nil{t.Fatalf("accepted invalid JSON: %s",body)}
 }
}
