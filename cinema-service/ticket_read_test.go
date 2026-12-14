package main

import (
 "net/http/httptest"
 "testing"
)

func TestTicketWorkspaceRequiresAuthentication(t *testing.T){
 s:=&server{secret:[]byte("ticket-test")}
 for _,path:=range []string{"/api/v1/admin/cinemas/tickets/branches","/api/v1/admin/cinemas/tickets/"+legacyID+"/showtimes"}{
  w:=httptest.NewRecorder()
  s.routes().ServeHTTP(w,httptest.NewRequest("GET",path,nil))
  if w.Code!=401{t.Fatalf("%s: got %d, want 401",path,w.Code)}
 }
}
