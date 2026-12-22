package business

import (
 "context"
 "errors"
 "math"
 "testing"

 "payment-service/internal/module/payment/entity"
)

func TestValidAmount(t *testing.T){
 for _,tc:=range []struct{got,want float64;ok bool}{
  {60000,60000,true},{60001,60000,false},{0,0,false},{-1,-1,false},
  {math.NaN(),60000,false},{math.Inf(1),60000,false},{60000,math.NaN(),false},
 }{if validAmount(tc.got,tc.want)!=tc.ok{t.Fatalf("validAmount(%v,%v)",tc.got,tc.want)}}
}
func TestProviderReference(t *testing.T){
 ref:="ABCDEF0123456789ABCDEF0123456789"
 for _,tc:=range []struct{raw,want string}{
  {"QH"+ref,ref},{"payment QH"+ref+" end",ref},{ref,ref},
  {"unrelated "+ref+" text",""},{"QH"+ref+"A",""},{"QH123",""},
 }{if got:=extractUUIDFromText(tc.raw);got!=tc.want{t.Fatalf("reference %q got %q",tc.raw,got)}}
}
func TestCryptoDisabledBeforeAnyNetworkOrDatabaseAccess(t *testing.T){
 b:=&paymentBiz{}
 if err:=b.VerifyCryptoPayment(context.Background(),&entity.CryptoVerificationRequest{});!errors.Is(err,ErrCryptoDisabled){t.Fatalf("unexpected error: %v",err)}
}
func TestOutgoingTransferRejected(t *testing.T){
 b:=&paymentBiz{}
 if err:=b.ProcessSePayWebhook(context.Background(),&entity.SePayWebhook{Id:1,TransferType:"out",TransferAmount:1000});!errors.Is(err,ErrPaymentInvalid){t.Fatalf("unexpected error: %v",err)}
}
