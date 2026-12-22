package services
import("errors";"testing")
func TestExpectedPOSBranch(t *testing.T){
 for _,tc:=range []struct{offline bool;expected,actual string;want error}{
 {true,"","HQ001",ErrInvalidBookingData},
 {true,"HQ001","HQ001",nil},
 {true,"HQ002","HQ001",ErrBranchAccess},
 {false,"","HQ001",nil},
 {false,"HQ002","HQ001",ErrBranchAccess},
 }{if err:=checkExpectedBookingBranch(tc.offline,tc.expected,tc.actual);!errors.Is(err,tc.want){t.Fatalf("%+v got %v",tc,err)}}
}
