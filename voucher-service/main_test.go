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
