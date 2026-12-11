package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"booking-service/internal/pkg/caching"

	"github.com/labstack/echo/v4"
)

type validationAuthStub struct {
	status int
}

func (s validationAuthStub) Validate(context.Context, string) (int, string, []string, error) {
	return s.status, "", nil, nil
}

type validationCacheStub struct{}

func (validationCacheStub) Get(context.Context, string, any) error {
	return errors.New("cache miss")
}

func (validationCacheStub) Set(context.Context, string, any, time.Duration) error {
	return nil
}

func (validationCacheStub) Delete(context.Context, string) error {
	return nil
}

var _ caching.Cache = validationCacheStub{}

func TestRequireAuthMapsValidationStatus(t *testing.T) {
	tests := []struct {
		name           string
		authStatus     int
		expectedStatus int
	}{
		{name: "invalid token", authStatus: http.StatusUnauthorized, expectedStatus: http.StatusUnauthorized},
		{name: "forbidden account", authStatus: http.StatusForbidden, expectedStatus: http.StatusForbidden},
		{name: "validation service failure", authStatus: http.StatusInternalServerError, expectedStatus: http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set(echo.HeaderAuthorization, "Bearer test-token")
			rec := httptest.NewRecorder()
			c := e.NewContext(req, rec)

			handler := RequireAuth(validationAuthStub{status: tt.authStatus}, validationCacheStub{})(func(c echo.Context) error {
				return c.NoContent(http.StatusOK)
			})

			if err := handler(c); err != nil {
				t.Fatalf("middleware returned an error: %v", err)
			}
			if rec.Code != tt.expectedStatus {
				t.Errorf("response status = %d, want %d", rec.Code, tt.expectedStatus)
			}
		})
	}
}
