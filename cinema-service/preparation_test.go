package main

import (
 "net/http/httptest"
 "testing"
)

func TestParseSchedulePage(t *testing.T){
 for _,tc:=range []struct{raw string;want int;bad bool}{
  {"",1,false},{"1",1,false},{"10000",10000,false},{"0",0,true},{"-1",0,true},{"10001",0,true},{"abc",0,true},
 }{
  got,err:=parseSchedulePage(tc.raw)
  if got!=tc.want||(err!=nil)!=tc.bad{t.Fatalf("page %q: got %d err=%v",tc.raw,got,err)}
 }
}
func TestPreparationRoutesRequireAuth(t *testing.T){
 s:=&server{secret:[]byte("test-secret")}
 path:="/api/v1/admin/cinemas/workspaces/00000000-0000-4000-8000-000000000002/preparation"
 for _,method:=range []string{"GET","POST"}{
  w:=httptest.NewRecorder();s.routes().ServeHTTP(w,httptest.NewRequest(method,path,nil))
  if w.Code!=401{t.Fatalf("%s got %d",method,w.Code)}
 }
 w:=httptest.NewRecorder();s.routes().ServeHTTP(w,httptest.NewRequest("POST",path+"/reopen",nil))
 if w.Code!=401{t.Fatalf("reopen got %d",w.Code)}
 w=httptest.NewRecorder();s.routes().ServeHTTP(w,httptest.NewRequest("POST",path+"/promote",nil))
 if w.Code!=401{t.Fatalf("promote got %d",w.Code)}
}
func TestPublicScheduleRejectsMalformedInput(t *testing.T){
 s:=&server{}
 for _,q:=range []string{"branch_id=bad","date=bad","page=0","format=4D","movie_id=bad"}{
  w:=httptest.NewRecorder();s.routes().ServeHTTP(w,httptest.NewRequest("GET","/api/v1/cinemas/showtimes?"+q,nil))
  if w.Code!=400{t.Fatalf("%s got %d",q,w.Code)}
 }
}
