package middleware

import (
 "database/sql"
 "errors"
 "os"
 "strings"

 "github.com/gin-gonic/gin"
 "github.com/golang-jwt/jwt/v5"
 "github.com/uptrace/bun"
)

// Protect mutations even when the gateway or a direct service port is used.
func RequireCinemaPermission(db *bun.DB,permission string) gin.HandlerFunc {
 return func(c *gin.Context){
  abort:=func(status int,message string){c.AbortWithStatusJSON(status,gin.H{"success":false,"message":message})}
  raw,ok:=strings.CutPrefix(c.GetHeader("Authorization"),"Bearer ")
  secret:=os.Getenv("JWT_SECRET")
  if secret==""{abort(503,"Chưa cấu hình xác thực Movie Service");return}
  if !ok||raw==""{abort(401,"Vui lòng đăng nhập");return}
  token,err:=jwt.Parse(raw,func(*jwt.Token)(any,error){return []byte(secret),nil},jwt.WithValidMethods([]string{"HS256"}),jwt.WithExpirationRequired())
  if err!=nil||!token.Valid{abort(401,"Phiên đăng nhập không hợp lệ");return}
  claims,ok:=token.Claims.(jwt.MapClaims)
  if !ok{abort(401,"Token không hợp lệ");return}
  id,_:=claims["userId"].(string)
  if id==""{abort(401,"Token không hợp lệ");return}
  var role string
  err=db.NewRaw("SELECT r.name FROM users u JOIN roles r ON r.id=u.role_id WHERE u.id=? AND upper(u.status)='ACTIVE'",id).Scan(c.Request.Context(),&role)
  if errors.Is(err,sql.ErrNoRows){abort(403,"Tài khoản không hoạt động");return}
  if err!=nil{abort(503,"Không thể kiểm tra quyền");return}
  if role!="admin"{
   if role!="manager_staff"&&role!="ticket_staff"{abort(403,"Không có quyền quản lý rạp");return}
   var allowed bool
   err=db.NewRaw("SELECT EXISTS(SELECT 1 FROM users u JOIN role_permissions rp ON rp.role_id=u.role_id JOIN permissions p ON p.id=rp.permission_id WHERE u.id=? AND p.code=?)",id,permission).Scan(c.Request.Context(),&allowed)
   if err!=nil{abort(503,"Không thể kiểm tra quyền");return}
   if !allowed{abort(403,"Không có quyền thực hiện");return}
   // Legacy mutation APIs exclusively manage HQ001 physical assets.
   // An employee assigned only to a new cinema must not modify HQ001.
   err=db.NewRaw("SELECT EXISTS(SELECT 1 FROM staff_branch_assignments WHERE user_id=? AND branch_id='00000000-0000-4000-8000-000000000001')",id).Scan(c.Request.Context(),&allowed)
   if err!=nil{abort(503,"Không thể kiểm tra phân công");return}
   if !allowed{abort(403,"Bạn không được phân công tại HQ001");return}
  }
  c.Next()
 }
}
