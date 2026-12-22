package main
import("net/http/httptest";"testing")
func TestActivationRoutesRequireAuth(t *testing.T){
 s:=&server{secret:[]byte("activation-test")}
 root:="/api/v1/admin/cinemas/workspaces/00000000-0000-4000-8000-000000000002"
 for _,tc:=range []struct{method,path string}{{"GET","/activation"},{"POST","/activation"},{"POST","/operational/showtimes"},{"DELETE","/operational/showtimes/test"},{"PATCH","/operational/rooms/test/seats/test"}}{
  w:=httptest.NewRecorder();s.routes().ServeHTTP(w,httptest.NewRequest(tc.method,root+tc.path,nil))
  if w.Code!=401{t.Fatalf("%s %s: got %d",tc.method,tc.path,w.Code)}
 }
}
