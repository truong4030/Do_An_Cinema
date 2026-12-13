package main

import "testing"

func TestNormalizeBranchScope(t *testing.T){
 a:="00000000-0000-4000-8000-000000000001"
 b:="00000000-0000-4000-8000-000000000002"
 for _,v:=range []voucher{
  {},{BranchScope:"ALL"},{BranchScope:"SELECTED",BranchIDs:[]string{a}},
  {BranchScope:"SELECTED",BranchIDs:[]string{a,b}},
 }{if err:=normalizeScope(&v);err!=nil{t.Fatalf("valid scope rejected: %v",err)}}
 for _,v:=range []voucher{
  {BranchScope:"ALL",BranchIDs:[]string{a}},
  {BranchScope:"SELECTED"},
  {BranchScope:"SELECTED",BranchIDs:[]string{a,a}},
  {BranchScope:"SELECTED",BranchIDs:[]string{"bad"}},
  {BranchScope:"UNKNOWN"},
 }{if normalizeScope(&v)==nil{t.Fatalf("invalid scope accepted: %+v",v)}}
}
