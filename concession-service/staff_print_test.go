package main

import (
 "context"
 "errors"
 "net/http/httptest"
 "testing"
)

func TestClaimableStatus(t *testing.T) {
 for _,s:=range []string{"PAID","PREPARING","READY"} {
  if !claimable(s){t.Fatalf("expected claimable: %s",s)}
 }
 for _,s:=range []string{"","RESERVED","COLLECTED","CANCELLED"} {
  if claimable(s){t.Fatalf("unexpected claimable: %s",s)}
 }
}
func TestValidPrintID(t *testing.T) {
 if !validID("12345678-1234-4234-8234-123456789abc"){t.Fatal("UUID rejected")}
 for _,s:=range []string{"","abc","not-a-uuid","12345678-1234-4234-8234-123456789abz","urn:uuid:12345678-1234-4234-8234-123456789abc"} {
  if validID(s){t.Fatalf("unexpected ID: %s",s)}
 }
}

func TestPrintBranchRequiresExplicitID(t *testing.T){
 for _,query:=range []string{"","?branch_id=bad"}{
  r:=httptest.NewRequest("GET","/admin/concessions/bookings/test"+query,nil)
  _,err:=printBranch(context.Background(),nil,r,actor{},false)
  var p problem
  if !errors.As(err,&p)||p.code!=400{t.Fatalf("expected 400 for %q, got %v",query,err)}
 }
}
