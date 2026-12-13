package datastore

import "fmt"

// Capacity is the number of independently bookable positions (including COUPLE).
type seedSeatPosition struct {
 Row, Number, Type string
}

func buildSeedSeatLayout(kind string, capacity int) ([]seedSeatPosition,error) {
 if capacity<1||capacity>500 { return nil,fmt.Errorf("sức chứa phải từ 1 đến 500") }
 width:=10
 switch kind {
 case "STANDARD":
 case "VIP": width=8
 case "IMAX": width=14
 default:return nil,fmt.Errorf("loại phòng không hợp lệ")
 }
 counts:=[]int{}
 // Default IMAX: twelve rows of 14 plus three rows of 10,10,12.
 if kind=="IMAX"&&capacity==200 {
  for i:=0;i<12;i++ {counts=append(counts,14)}
  counts=append(counts,10,10,12)
 }else{
  for left:=capacity;left>0; {n:=width;if left<n{n=left};counts=append(counts,n);left-=n}
 }
 result:=make([]seedSeatPosition,0,capacity)
 for i,n:=range counts {
  row:=""
  for x:=i+1;x>0;x=(x-1)/26 {row=string(rune('A'+(x-1)%26))+row}
  typ:="REGULAR"
  switch kind {
  case "STANDARD": if i>=len(counts)*2/3 {typ="VIP"}
  case "VIP": if i>=len(counts)*8/10 {typ="COUPLE"} else if i>=len(counts)*3/10 {typ="VIP"}
  case "IMAX": if i>=len(counts)*12/15 {typ="COUPLE"} else if i>=len(counts)*6/15 {typ="VIP"}
  }
  for j:=1;j<=n;j++ {result=append(result,seedSeatPosition{row,fmt.Sprintf("%02d",j),typ})}
 }
 return result,nil
}
