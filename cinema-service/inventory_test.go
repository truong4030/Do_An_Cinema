package main

import "testing"

func TestValidateInventory(t *testing.T) {
 valid:=inventoryEntry{Price:25000,Stock:0,Enabled:true,Revision:0,Reason:" initial "}
 if err:=validateInventory(&valid);err!=nil||valid.Reason!="initial"{t.Fatalf("valid input rejected: %v",err)}
 cases:=[]inventoryEntry{
  {Price:0,Stock:10,Reason:"initial"},
  {Price:10000001,Stock:10,Reason:"initial"},
  {Price:25000,Stock:-1,Reason:"initial"},
  {Price:25000,Stock:1000001,Reason:"initial"},
  {Price:25000,Stock:10,Revision:-1,Reason:"initial"},
  {Price:25000,Stock:10,Reason:"   "},
 }
 for _,in:=range cases{if validateInventory(&in)==nil{t.Fatalf("invalid input accepted: %+v",in)}}
}
