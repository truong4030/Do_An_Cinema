package main

import (
	"testing"
	"time"
)

func TestDiscount(t *testing.T) {
	now := time.Now()
	v := voucher{Status: "ACTIVE", StartAt: now.Add(-time.Hour), EndAt: now.Add(time.Hour), DiscountType: "PERCENTAGE", DiscountValue: 20, MaxDiscount: 50000, MinOrderAmount: 50000, MinTicketQuantity: 2, TargetType: "ALL"}
	tests := []struct {
		name    string
		amount  int64
		tickets int
		want    int64
		reason  bool
	}{
		{"eligible", 60000, 2, 12000, false},
		{"cap", 500000, 2, 50000, false},
		{"minimum amount", 30000, 2, 0, true},
		{"minimum seats", 60000, 1, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, reason := discount(v, tt.amount, tt.tickets, true, now)
			if got != tt.want || (reason != "") != tt.reason {
				t.Fatalf("got %d %q", got, reason)
			}
		})
	}
	v.TargetType = "NEW_CUSTOMER"
	if _, why := discount(v, 60000, 2, false, now); why == "" {
		t.Fatal("returning customer qualified")
	}
	v.TargetType = "ALL"
	v.DiscountType = "FIXED"
	v.DiscountValue = 60000
	v.MaxDiscount = 0
	if _, why := discount(v, 60000, 2, true, now); why == "" {
		t.Fatal("zero-payment voucher qualified")
	}
	v.EndAt = now
	if _, why := discount(v, 100000, 2, true, now); why == "" {
		t.Fatal("expired voucher qualified")
	}
}

func TestValidateVoucher(t *testing.T) {
	now := time.Date(2026, 12, 12, 4, 0, 0, 0, time.UTC)
	valid := voucher{Code: "SALE1212", Name: "Siêu ưu đãi 12/12", DiscountType: "PERCENTAGE", DiscountValue: 50, MaxDiscount: 50000, MinTicketQuantity: 1, TotalQuantity: 100, TargetType: "ALL", StartAt: now, EndAt: now.Add(time.Hour), Status: "DRAFT"}
	if err := validateVoucher(valid); err != nil {
		t.Fatalf("valid voucher rejected: %v", err)
	}
	tests := []struct {
		name string
		change func(*voucher)
		want string
	}{
		{"reversed range", func(v *voucher) { v.EndAt = now.Add(-time.Hour) }, "Thời gian kết thúc phải sau thời gian bắt đầu"},
		{"equal range", func(v *voucher) { v.EndAt = now }, "Thời gian kết thúc phải sau thời gian bắt đầu"},
		{"missing start", func(v *voucher) { v.StartAt = time.Time{} }, "Vui lòng nhập thời gian bắt đầu và kết thúc"},
		{"invalid code", func(v *voucher) { v.Code = "SALE 12/12" }, "Mã voucher phải có 3–32 ký tự A–Z, 0–9, dấu gạch ngang hoặc gạch dưới"},
		{"percentage too large", func(v *voucher) { v.DiscountValue = 101 }, "Phần trăm giảm phải từ 1 đến 100"},
		{"negative cap", func(v *voucher) { v.MaxDiscount = -1 }, "Giảm tối đa và đơn tối thiểu không được âm"},
		{"invalid seats", func(v *voucher) { v.MinTicketQuantity = 11 }, "Số vé tối thiểu phải từ 1 đến 10"},
		{"invalid quantity", func(v *voucher) { v.TotalQuantity = 0 }, "Số lượng phát hành phải từ 1 đến 1.000.000"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := valid
			tt.change(&v)
			err := validateVoucher(v)
			if err == nil || err.Error() != tt.want {
				t.Fatalf("got %v, want %q", err, tt.want)
			}
		})
	}
}
