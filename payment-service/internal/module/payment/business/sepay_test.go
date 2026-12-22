package business

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"payment-service/internal/module/payment/entity"
)

func TestSePaySingleReceiver(t *testing.T) {
	t.Setenv("SEPAY_WEBHOOK_TOKEN", "test-key-no-disclosure")
	t.Setenv("SEPAY_RECEIVER_BANK", "MBBank")
	t.Setenv("SEPAY_RECEIVER_ACCOUNT", "000123")
	bk := checkoutBooking{Status: "PENDING", HoldValid: true, TotalAmount: 57000}
	p := &entity.Payment{Status: entity.PaymentStatusPending, Amount: 57000, BookingId: "12345678-0000-4000-8000-0000000000af"}
	for _, branch := range []string{"HQ001", "HQ002", "HQ003", "HQ004"} {
		bk.BranchCode = branch
		setBranch(p, bk)
		if p.BankTransfer == nil || p.BankTransfer.Account != "000123" || p.BankTransfer.Description != "QH123456780000400080000000000000AF" || p.BranchCode != branch {
			t.Fatal(branch)
		}
		data, err := json.Marshal(p)
		if err != nil || strings.Contains(string(data), "test-key-no-disclosure") {
			t.Fatal("unsafe response")
		}
	}
	for _, key := range []string{"SEPAY_WEBHOOK_TOKEN", "SEPAY_RECEIVER_ACCOUNT", "SEPAY_RECEIVER_BANK"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, " ")
			if transferInstructions(p, bk) != nil {
				t.Fatal("incomplete config displayed QR")
			}
		})
	}
	bk.HoldValid = false
	if transferInstructions(p, bk) != nil {
		t.Fatal("expired hold displayed QR")
	}
}

func TestSePayReceiverValidation(t *testing.T) {
	w := &entity.SePayWebhook{AccountNumber: "00123", Gateway: "MBBank"}
	t.Setenv("SEPAY_RECEIVER_ACCOUNT", "")
	t.Setenv("SEPAY_RECEIVER_BANK", "MBBANK")
	if !errors.Is(checkReceiver(w), ErrPaymentConfig) {
		t.Fatal("missing receiver must fail closed")
	}
	t.Setenv("SEPAY_RECEIVER_ACCOUNT", "00123")
	if err := checkReceiver(w); err != nil {
		t.Fatal(err)
	}
	w.Gateway = "BIDV"
	if !errors.Is(checkReceiver(w), ErrPaymentInvalid) {
		t.Fatal("wrong bank")
	}
	w.Gateway = "MB"
	w.AccountNumber = "123"
	if !errors.Is(checkReceiver(w), ErrPaymentInvalid) {
		t.Fatal("wrong account")
	}
}
