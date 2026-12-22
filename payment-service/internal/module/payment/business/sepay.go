package business

import (
	"os"
	"regexp"
	"strings"

	"payment-service/internal/module/payment/entity"
)

var receiverField = regexp.MustCompile("^[A-Za-z0-9]+$")

// Read one receiver for the entire chain. Never use a client-supplied branch,
// receiver or amount to select the destination.
func sePayReceiver() (bank, account string) {
	bank = strings.TrimSpace(os.Getenv("SEPAY_RECEIVER_BANK"))
	account = strings.TrimSpace(os.Getenv("SEPAY_RECEIVER_ACCOUNT"))
	return
}

func sameBank(a, b string) bool {
	normalize := func(s string) string {
		s = strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(s), " ", ""))
		if s == "MB" {
			return "MBBANK"
		}
		return s
	}
	return normalize(a) == normalize(b)
}

func checkReceiver(w *entity.SePayWebhook) error {
	bank, account := sePayReceiver()
	if !receiverField.MatchString(account) {
		return ErrPaymentConfig
	}
	if strings.TrimSpace(w.AccountNumber) != account {
		return ErrPaymentInvalid
	}
	// Existing installs can still reconcile earlier transfers while adding the
	// bank setting. Never issue a fresh QR without both fields.
	if bank != "" && !sameBank(bank, w.Gateway) {
		return ErrPaymentInvalid
	}
	return nil
}

func transferInstructions(p *entity.Payment, b checkoutBooking) *entity.BankTransfer {
	if p.Status != entity.PaymentStatusPending || b.Status != "PENDING" || !b.HoldValid ||
		b.ReviewRequired || !validAmount(p.Amount, b.TotalAmount) {
		return nil
	}
	bank, account := sePayReceiver()
	key := strings.TrimSpace(os.Getenv("SEPAY_WEBHOOK_TOKEN"))
	if key == "" || strings.ContainsAny(key, " \r\n\t") ||
		!receiverField.MatchString(account) || !receiverField.MatchString(bank) {
		return nil
	}
	code := strings.ToUpper(strings.ReplaceAll(p.BookingId, "-", ""))
	if !isValidUUIDNoHyphens(code) {
		return nil
	}
	return &entity.BankTransfer{Bank: bank, Account: account, Description: "QH" + code}
}
