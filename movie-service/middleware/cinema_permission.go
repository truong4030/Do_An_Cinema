package middleware

import (
	"os"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/uptrace/bun"
)

// Protect mutations even when the gateway or a direct service port is used.
func RequireCinemaPermission(db *bun.DB, permission string) gin.HandlerFunc {
	return func(c *gin.Context) {
		abort := func(status int, message string) {
			c.AbortWithStatusJSON(status, gin.H{"success": false, "message": message})
		}
		raw, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		secret := os.Getenv("JWT_SECRET")
		if secret == "" {
			abort(503, "Chưa cấu hình xác thực Movie Service")
			return
		}
		if !ok || raw == "" {
			abort(401, "Vui lòng đăng nhập")
			return
		}
		token, err := jwt.Parse(raw, func(*jwt.Token) (any, error) { return []byte(secret), nil }, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
		if err != nil || !token.Valid {
			abort(401, "Phiên đăng nhập không hợp lệ")
			return
		}
		claims, ok := token.Claims.(jwt.MapClaims)
		if !ok {
			abort(401, "Token không hợp lệ")
			return
		}
		id, _ := claims["userId"].(string)
		if id == "" {
			abort(401, "Token không hợp lệ")
			return
		}
		var allowed bool
		err = db.NewRaw("SELECT cinema_can(?,?)", id, permission).Scan(c.Request.Context(), &allowed)
		if err != nil {
			abort(503, "Không thể kiểm tra quyền")
			return
		}
		if !allowed {
			abort(403, "Không có quyền thực hiện")
			return
		}
		c.Next()
	}
}
