package entity

import (
	"time"

	"github.com/uptrace/bun"
)

type PaymentStatus string

const (
	PaymentStatusPending   PaymentStatus = "PENDING"
	PaymentStatusCompleted PaymentStatus = "COMPLETED"
	PaymentStatusFailed    PaymentStatus = "FAILED"
)

type PaymentMethod string

const (
	PaymentMethodBankTransfer   PaymentMethod = "BANK_TRANSFER"
	PaymentMethodCryptoCurrency PaymentMethod = "CRYPTOCURRENCY"
	PaymentMethodCash           PaymentMethod = "CASH"
)

// BankTransfer contains public instructions only, never webhook credentials.
type BankTransfer struct {
	Bank        string `json:"bank"`
	Account     string `json:"account"`
	Description string `json:"description"`
}

type Payment struct {
	bun.BaseModel `bun:"table:payments"`

	BankTransfer   *BankTransfer `bun:"-" json:"bank_transfer,omitempty"`
	ReviewRequired bool          `bun:"-" json:"review_required,omitempty"`
	BranchID string `bun:"-" json:"branch_id,omitempty"`
	BranchName string `bun:"-" json:"branch_name,omitempty"`
	BranchCode string `bun:"-" json:"branch_code,omitempty"`
	Id            string        `bun:"id,pk" json:"id"`
	BookingId     string        `bun:"booking_id,notnull" json:"booking_id"`
	Amount        float64       `bun:"amount,notnull,type:decimal(10,2)" json:"amount"`
	PaymentDate   time.Time     `bun:"payment_date,notnull" json:"payment_date"`
	PaymentMethod PaymentMethod `bun:"payment_method" json:"payment_method"`
	TransactionId *string       `bun:"transaction_id" json:"transaction_id,omitempty"`
	Status        PaymentStatus `bun:"status,notnull,default:'PENDING'" json:"status"`
	Payload       *string       `bun:"payload" json:"payload,omitempty"`

	CreatedAt time.Time  `bun:"created_at,nullzero,default:current_timestamp" json:"created_at"`
	UpdatedAt *time.Time `bun:"updated_at" json:"updated_at,omitempty"`
}
