package rest

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"payment-service/internal/module/payment/business"
	"payment-service/internal/module/payment/entity"

	"github.com/gin-gonic/gin"
)

type webhookStub struct {
	business.PaymentBiz
	err error
}

func (s webhookStub) ProcessSePayWebhook(context.Context, *entity.SePayWebhook) error { return s.err }

func TestSePayAcknowledgement(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("SEPAY_WEBHOOK_TOKEN", "local-fixture")
	for _, tc := range []struct {
		name   string
		err    error
		status int
	}{
		{"settled", nil, 200},
		{"durable review", business.ErrPaymentReview, 200},
		{"missing receiver", business.ErrPaymentConfig, 503},
		{"invalid transfer", business.ErrPaymentInvalid, 400},
		{"database error", errors.New("database unavailable"), 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(out)
			c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/payments/webhooks/sepay", strings.NewReader(`{"id":7,"gateway":"MBBank","transferAmount":57000,"transferType":"in","accountNumber":"00123"}`))
			c.Request.Header.Set("Authorization", "Apikey local-fixture")
			(&handler{paymentBiz: webhookStub{err: tc.err}}).SePayWebhook(c)
			ack := out.Body.String() == `{"success":true}`
			if out.Code != tc.status || ack != (tc.status == 200) {
				t.Fatalf("status=%d body=%s", out.Code, out.Body.String())
			}
		})
	}
}
