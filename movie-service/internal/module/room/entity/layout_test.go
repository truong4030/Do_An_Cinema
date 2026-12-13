package entity

import "testing"

func TestDefaultLayouts(t *testing.T) {
 for _,tt:=range []struct{kind RoomType;capacity,regular,vip,couple int}{
  {RoomTypeStandard,150,100,50,0},
  {RoomTypeVIP,80,24,40,16},
  {RoomTypeIMAX,200,84,84,32},
 }{
  seats,err:=BuildSeatLayout(tt.kind,tt.capacity)
  if err!=nil||len(seats)!=tt.capacity{t.Fatalf("%s: got %d seats, err %v",tt.kind,len(seats),err)}
  counts:=map[string]int{}
  for _,s:=range seats{counts[s.Type]++}
  if counts["REGULAR"]!=tt.regular||counts["VIP"]!=tt.vip||counts["COUPLE"]!=tt.couple{t.Fatalf("%s: %v",tt.kind,counts)}
 }
}
func TestCustomLayouts(t *testing.T){
 for _,kind:=range []RoomType{RoomTypeStandard,RoomTypeVIP,RoomTypeIMAX}{
  for n:=1;n<=500;n++{
   seats,err:=BuildSeatLayout(kind,n)
   if err!=nil||len(seats)!=n{t.Fatalf("%s/%d: %v",kind,n,err)}
   seen:=map[string]bool{}
   for _,s:=range seats{key:=s.Row+":"+s.Number;if seen[key]{t.Fatalf("duplicate %s",key)};seen[key]=true}
  }
 }
 for _,n:=range []int{0,-1,501}{if _,err:=BuildSeatLayout(RoomTypeVIP,n);err==nil{t.Fatalf("accepted %d",n)}}
 if _,err:=BuildSeatLayout("UNKNOWN",80);err==nil{t.Fatal("accepted unknown room type")}
}
