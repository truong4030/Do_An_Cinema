package rest

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestHasValidSePayAuthorization(t *testing.T) {
	tests := []struct {
		name   string
		header string
		token  string
		want   bool
	}{
		{
			name:   "matching bearer token",
			header: "Bearer secret-token",
			token:  "secret-token",
			want:   true,
		},
		{
			name:   "matching SePay API key",
			header: "Apikey secret-token",
			token:  "secret-token",
			want:   true,
		},
		{
			name:   "case-insensitive SePay API key scheme",
			header: "apikey secret-token",
			token:  "secret-token",
			want:   true,
		},
		{
			name:   "missing authorization",
			header: "",
			token:  "secret-token",
			want:   false,
		},
		{
			name:   "incorrect token",
			header: "Bearer wrong-token",
			token:  "secret-token",
			want:   false,
		},
		{
			name:   "missing configured token",
			header: "Bearer secret-token",
			token:  "",
			want:   false,
		},
		{
			name:   "incorrect scheme",
			header: "Basic secret-token",
			token:  "secret-token",
			want:   false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := hasValidSePayAuthorization(test.header, test.token); got != test.want {
				t.Fatalf("hasValidSePayAuthorization() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestSePayWebhookRejectsMissingOrInvalidAuthorization(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name          string
		configured    string
		authorization string
		wantStatus    int
	}{
		{
			name:       "missing configured token",
			wantStatus: http.StatusServiceUnavailable,
		},
		{
			name:          "invalid token",
			configured:    "expected-secret",
			authorization: "Bearer wrong-secret",
			wantStatus:    http.StatusUnauthorized,
		},
		{
			name:          "accepts SePay API key scheme",
			configured:    "expected-secret",
			authorization: "Apikey expected-secret",
			wantStatus:    http.StatusBadRequest,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("SEPAY_WEBHOOK_TOKEN", test.configured)
			recorder := httptest.NewRecorder()
			context, _ := gin.CreateTestContext(recorder)
			context.Request = httptest.NewRequest(http.MethodPost, "/webhooks/sepay", nil)
			context.Request.Header.Set("Authorization", test.authorization)

			(&handler{}).SePayWebhook(context)

			if recorder.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d", recorder.Code, test.wantStatus)
			}
		})
	}
}
