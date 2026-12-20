package rest

import (
	"crypto/subtle"
 "errors"
	"github.com/golang-jwt/jwt/v5"
	"net/http"
	"os"
	"strings"

	"payment-service/internal/module/payment/business"
	"payment-service/internal/module/payment/entity"

	"github.com/gin-gonic/gin"
	"github.com/samber/do"
)

type handler struct {
	paymentBiz business.PaymentBiz
}

func hasValidSePayAuthorization(header, token string) bool {
	token = strings.TrimSpace(token)
	if token == "" {
		return false
	}

	parts := strings.SplitN(strings.TrimSpace(header), " ", 2)
	if len(parts) != 2 || (!strings.EqualFold(parts[0], "Bearer") && !strings.EqualFold(parts[0], "Apikey")) {
		return false
	}

	return subtle.ConstantTimeCompare([]byte(strings.TrimSpace(parts[1])), []byte(token)) == 1
}

func NewAPI(i *do.Injector) (*handler, error) {
	paymentBiz, err := do.Invoke[business.PaymentBiz](i)
	if err != nil {
		return nil, err
	}

	return &handler{
		paymentBiz: paymentBiz,
	}, nil
}

// RequirePaymentActor validates signed user identity at the service boundary.
func RequirePaymentActor(c *gin.Context) {
	secret := os.Getenv("JWT_SECRET")
	raw := strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer ")
	if secret == "" || raw == "" || raw == c.GetHeader("Authorization") {
		c.AbortWithStatusJSON(401, gin.H{"message": "Authentication required"})
		return
	}
	token, err := jwt.Parse(raw, func(*jwt.Token) (interface{}, error) { return []byte(secret), nil }, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
	if err != nil || !token.Valid {
		c.AbortWithStatusJSON(401, gin.H{"message": "Invalid token"})
		return
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		c.AbortWithStatus(401)
		return
	}
	uid, _ := claims["userId"].(string)
	role, _ := claims["role"].(string)
	if uid == "" {
		c.AbortWithStatus(401)
		return
	}
	c.Request = c.Request.WithContext(business.WithActor(c.Request.Context(), uid, role))
	c.Next()
}

func paymentFailure(c *gin.Context, err error, fallback string) {
 status:=http.StatusInternalServerError
 message:=fallback
 switch {
 case errors.Is(err,business.ErrPaymentAccess):status=http.StatusForbidden;message=err.Error()
 case errors.Is(err,business.ErrPaymentInvalid):status=http.StatusConflict;message="Đơn hết hạn hoặc thông tin thanh toán không hợp lệ"
 case errors.Is(err,business.ErrCryptoDisabled):status=http.StatusServiceUnavailable;message=err.Error()
 }
 c.JSON(status,gin.H{"success":false,"message":message})
}

func (h *handler) CreatePayment(c *gin.Context) {
	var req struct {
		BookingId string  `json:"booking_id" binding:"required"`
		Amount    float64 `json:"amount" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Invalid request payload",
		})
		return
	}

	payment, err := h.paymentBiz.CreatePayment(c.Request.Context(), req.BookingId, req.Amount)
	if err != nil {
		paymentFailure(c,err,"Failed to create payment")
		return
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    payment,
	})
}

func (h *handler) GetPaymentByBookingId(c *gin.Context) {
	bookingId := c.Param("bookingId")
	if bookingId == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Booking ID is required",
		})
		return
	}

	payment, err := h.paymentBiz.GetPaymentByBookingId(c.Request.Context(), bookingId)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"success": false,
			"message": "Payment not found",
		})
		return
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    payment,
	})
}

func (h *handler) SePayWebhook(c *gin.Context) {
	webhookToken := os.Getenv("SEPAY_WEBHOOK_TOKEN")
	if strings.TrimSpace(webhookToken) == "" {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": "Webhook authentication is not configured",
		})
		return
	}
	if !hasValidSePayAuthorization(c.GetHeader("Authorization"), webhookToken) {
		c.Header("WWW-Authenticate", "Bearer")
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "Unauthorized",
		})
		return
	}

	webhook := new(entity.SePayWebhook)
	if err := c.ShouldBindJSON(webhook); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid webhook payload",
		})
		return
	}

	if webhook.Id == 0 || webhook.Gateway == "" || webhook.TransferAmount == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Missing required fields",
		})
		return
	}

	err := h.paymentBiz.ProcessSePayWebhook(c.Request.Context(), webhook)
	// Acknowledge delivery only after settlement or a durable review record.
	// Receipt by SePay does not mean the booking was confirmed.
	if errors.Is(err, business.ErrPaymentReview) {
		c.JSON(http.StatusOK, gin.H{"success": true})
		return
	}
    if errors.Is(err,business.ErrPaymentConfig){
        c.JSON(http.StatusServiceUnavailable,gin.H{"error":"Receiving account is not configured"})
        return
    }
    if errors.Is(err,business.ErrPaymentInvalid){
        c.JSON(http.StatusBadRequest,gin.H{"error":"Invalid incoming transfer"})
        return
    }
    if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to process webhook",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true})
}

func (h *handler) VerifyCryptoPayment(c *gin.Context) {
	var req entity.CryptoVerificationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Invalid request payload",
			"error":   err.Error(),
		})
		return
	}

	err := h.paymentBiz.VerifyCryptoPayment(c.Request.Context(), &req)
	if err != nil {
		paymentFailure(c,err,"Failed to verify crypto payment")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Crypto payment verified successfully",
	})
}

func (h *handler) ConfirmPayment(c *gin.Context) {
	paymentId := c.Param("paymentId")
	if paymentId == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Payment ID is required",
		})
		return
	}

	var req struct {
		PaymentMethod string `json:"payment_method" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Invalid request payload",
		})
		return
	}

	paymentMethod := entity.PaymentMethod(req.PaymentMethod)
	if paymentMethod != entity.PaymentMethodCash &&
		paymentMethod != entity.PaymentMethodBankTransfer &&
		paymentMethod != entity.PaymentMethodCryptoCurrency {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Invalid payment method",
		})
		return
	}

	err := h.paymentBiz.ConfirmPayment(c.Request.Context(), paymentId, paymentMethod)
	if err != nil {
		paymentFailure(c,err,"Failed to confirm payment")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Payment confirmed successfully",
	})
}
