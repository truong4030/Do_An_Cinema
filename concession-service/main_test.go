package main

import "testing"

func TestValidateProduct(t *testing.T) {
 base:=product{Name:"Combo Couple",Category:"COMBO",Price:79000}
 if err:=validateProduct(base);err!=nil{t.Fatal(err)}
 for _,p:=range []product{
 {Name:"",Category:"COMBO",Price:79000},
 {Name:"Bỏng",Category:"INVALID",Price:79000},
 {Name:"Nước",Category:"DRINK",Price:-1},
 {Name:"Combo",Category:"COMBO",Price:10000001},
 {Name:"Combo",Category:"COMBO",Price:79000,ImageURL:"javascript:alert(1)"},
 }{if validateProduct(p)==nil{t.Errorf("unexpected valid product: %+v",p)}}
}
