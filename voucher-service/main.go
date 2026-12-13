package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
	"github.com/uptrace/bun/driver/pgdriver"
)

type server struct {
	db     *bun.DB
	secret []byte
}
type actor struct {
	ID   string
	Role string
}
type voucher struct {
 BranchScope string `json:"branch_scope"`
 BranchNames string `json:"branch_names"`
 BranchIDs []string `json:"branch_ids,omitempty" bun:"-"`
	ID                string    `json:"id"`
	Code              string    `json:"code"`
	Name              string    `json:"name"`
	Description       string    `json:"description"`
	DiscountType      string    `json:"discount_type"`
	DiscountValue     int64     `json:"discount_value"`
	MaxDiscount       int64     `json:"max_discount"`
	MinOrderAmount    int64     `json:"min_order_amount"`
	MinTicketQuantity int       `json:"min_ticket_quantity"`
	TotalQuantity     int       `json:"total_quantity"`
	ClaimedQuantity   int       `json:"claimed_quantity"`
	TargetType        string    `json:"target_type"`
	StartAt           time.Time `json:"start_at"`
	EndAt             time.Time `json:"end_at"`
	Status            string    `json:"status"`
	UserVoucherID     string    `json:"user_voucher_id,omitempty"`
	ClaimStatus       string    `json:"claim_status,omitempty"`
	Discount          int64     `json:"discount_amount"`
	Reason            string    `json:"reason,omitempty"`
	UsedQuantity      int       `json:"used_quantity"`
}

const columns = "v.id,v.code,v.name,v.description,v.discount_type,v.discount_value,v.max_discount,v.min_order_amount,v.min_ticket_quantity,v.total_quantity,v.claimed_quantity,v.target_type,v.start_at,v.end_at,v.status" + scopeColumns

type booking struct {
 BranchID string `json:"branch_id"`
 BranchName string `json:"branch_name"`
	ID             string    `json:"id"`
	UserID         string    `json:"-"`
	Status         string    `json:"status"`
	BookingType    string    `json:"booking_type"`
	CheckoutStatus string    `json:"checkout_status"`
	OriginalAmount int64     `json:"original_amount"`
	DiscountAmount int64     `json:"discount_amount"`
	TotalAmount    int64     `json:"total_amount"`
	ConcessionAmount int64 `json:"concession_amount"`
	VoucherCode    string    `json:"voucher_code"`
	ExpiresAt      time.Time `json:"expires_at"`
	MovieTitle     string    `json:"movie_title"`
	PosterURL      string    `json:"poster_url"`
	StartTime      time.Time `json:"start_time"`
	RoomNumber     int       `json:"room_number"`
	CustomerName   string    `json:"customer_name"`
	Email          string    `json:"email"`
	Seats          []seat    `json:"seats" bun:"-"`
}
type seat struct {
	SeatNumber string `json:"seat_number"`
	Price      int64  `json:"price"`
}
type checkout struct {
	Booking  booking   `json:"booking"`
	Vouchers []voucher `json:"vouchers"`
}
type apiError struct {
	code int
	msg  string
}

func (e apiError) Error() string      { return e.msg }
func fail(code int, msg string) error { return apiError{code, msg} }
func send(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"code": status, "data": data})
}
func sendErr(w http.ResponseWriter, err error) {
	var e apiError
	if !errors.As(err, &e) {
		if errors.Is(err, sql.ErrNoRows) {
			e = apiError{404, "Không tìm thấy dữ liệu"}
		} else {
			log.Printf("voucher request: %v", err)
			e = apiError{500, "Không thể xử lý yêu cầu"}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(e.code)
	_ = json.NewEncoder(w).Encode(map[string]any{"code": e.code, "message": e.msg, "error": e.msg})
}
func decode(w http.ResponseWriter, r *http.Request, dst any) error {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(dst); err != nil {
		return fail(400, "Dữ liệu không hợp lệ")
	}
	return nil
}
func (s *server) authenticate(r *http.Request) (actor, error) {
	var a actor
	raw := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if raw == "" || raw == r.Header.Get("Authorization") {
		return a, fail(401, "Vui lòng đăng nhập")
	}
	t, err := jwt.Parse(raw, func(*jwt.Token) (any, error) { return s.secret, nil }, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
	if err != nil || !t.Valid {
		return a, fail(401, "Phiên đăng nhập hết hạn")
	}
	claims, ok := t.Claims.(jwt.MapClaims)
	if !ok {
		return a, fail(401, "Token không hợp lệ")
	}
	a.ID, _ = claims["userId"].(string)
	if a.ID == "" {
		return a, fail(401, "Token không hợp lệ")
	}
	err = s.db.NewRaw("SELECT r.name FROM users u JOIN roles r ON r.id=u.role_id WHERE u.id=? AND upper(u.status)='ACTIVE'", a.ID).Scan(r.Context(), &a.Role)
	if err != nil {
		return a, fail(403, "Tài khoản không hoạt động")
	}
	return a, nil
}

type endpoint func(http.ResponseWriter, *http.Request, actor) (any, error)

func (s *server) handle(auth, admin bool, h endpoint) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var a actor
		var err error
		if auth {
			a, err = s.authenticate(r)
			if err != nil {
				sendErr(w, err)
				return
			}
		}
		if admin && a.Role != "admin" {
			var allowed bool
			err = s.db.NewRaw("SELECT EXISTS(SELECT 1 FROM users u JOIN role_permissions rp ON rp.role_id=u.role_id JOIN permissions p ON p.id=rp.permission_id WHERE u.id=? AND p.code='voucher_manage')", a.ID).Scan(r.Context(), &allowed)
			if err != nil || a.Role != "manager_staff" || !allowed {
				sendErr(w, fail(403, "Không có quyền quản lý voucher"))
				return
			}
		}
		data, err := h(w, r, a)
		if err != nil {
			sendErr(w, err)
			return
		}
		send(w, 200, data)
	}
}
func (s *server) public(_ http.ResponseWriter, r *http.Request, _ actor) (any, error) {
	result := []voucher{}
	err := s.db.NewRaw("SELECT "+columns+" FROM vouchers v WHERE v.status='ACTIVE' AND now() >= v.start_at AND now()<v.end_at"+publicScope+" ORDER BY v.end_at,v.code LIMIT 200").Scan(r.Context(), &result)
	return result, err
}
func (s *server) mine(ctx context.Context, db bun.IDB, uid string) ([]voucher, error) {
	result := []voucher{}
	err := db.NewRaw("SELECT "+columns+",uv.id AS user_voucher_id, CASE WHEN EXISTS(SELECT 1 FROM voucher_usages x WHERE x.user_voucher_id=uv.id AND x.status='USED') THEN 'USED' WHEN EXISTS(SELECT 1 FROM voucher_usages x WHERE x.user_voucher_id=uv.id AND x.status='RESERVED') THEN 'RESERVED' WHEN now()>=v.end_at THEN 'EXPIRED' WHEN v.status<>'ACTIVE' OR now()<v.start_at THEN 'UNAVAILABLE' ELSE 'AVAILABLE' END AS claim_status FROM user_vouchers uv JOIN vouchers v ON v.id=uv.voucher_id WHERE uv.user_id=? ORDER BY v.end_at,v.code", uid).Scan(ctx, &result)
	return result, err
}
func (s *server) wallet(_ http.ResponseWriter, r *http.Request, a actor) (any, error) {
	return s.mine(r.Context(), s.db, a.ID)
}
func (s *server) claim(_ http.ResponseWriter, r *http.Request, a actor) (any, error) {
	ctx := r.Context()
	id := r.PathValue("id")
	var result string
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var v voucher
		if err := tx.NewRaw("SELECT "+columns+" FROM vouchers v WHERE v.id=? FOR UPDATE", id).Scan(ctx, &v); err != nil {
			return err
		}
		err := tx.NewRaw("SELECT id FROM user_vouchers WHERE user_id=? AND voucher_id=?", a.ID, id).Scan(ctx, &result)
		if err == nil {
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		available,err:=scopeAvailable(ctx,tx,id)
 if err!=nil{return err}
 if !available{return fail(409,"Chi nhánh áp dụng voucher chưa mở bán")}
 if !active(v, time.Now()) || v.ClaimedQuantity >= v.TotalQuantity {
			return fail(409, "Voucher hết lượt hoặc không còn hiệu lực")
		}
		result = uuid.NewString()
		if _, err = tx.ExecContext(ctx, "INSERT INTO user_vouchers(id,user_id,voucher_id) VALUES(?,?,?)", result, a.ID, id); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE vouchers SET claimed_quantity=claimed_quantity+1 WHERE id=?", id)
		return err
	})
	return map[string]string{"user_voucher_id": result}, err
}
func active(v voucher, now time.Time) bool {
	return v.Status == "ACTIVE" && !now.Before(v.StartAt) && now.Before(v.EndAt)
}
func discount(v voucher, amount int64, tickets int, newCustomer bool, now time.Time) (int64, string) {
	if !active(v, now) {
		return 0, "Voucher không còn hiệu lực"
	}
	if v.TargetType == "NEW_CUSTOMER" && !newCustomer {
		return 0, "Chỉ dành cho đơn đầu tiên"
	}
	if amount < v.MinOrderAmount {
		return 0, fmt.Sprintf("Đơn tối thiểu %dđ", v.MinOrderAmount)
	}
	if tickets < v.MinTicketQuantity {
		return 0, fmt.Sprintf("Cần tối thiểu %d vé", v.MinTicketQuantity)
	}
	d := v.DiscountValue
	if v.DiscountType == "PERCENTAGE" {
		d = amount * v.DiscountValue / 100
	}
	if v.MaxDiscount > 0 && d > v.MaxDiscount {
		d = v.MaxDiscount
	}
	// SePay requires a positive transfer; no zero-amount order in v1.
	if d >= amount {
		return 0, "Voucher yêu cầu đơn còn số tiền thanh toán"
	}
	if d <= 0 {
		return 0, "Không có mức giảm phù hợp"
	}
	return d, ""
}
func (s *server) loadBooking(ctx context.Context, db bun.IDB, id, uid string, lock bool) (booking, error) {
	var b booking
	query := "SELECT cb.branch_id,c.name AS branch_name,b.id,b.user_id,b.status,b.booking_type,b.checkout_status,round(coalesce(b.original_amount,b.total_amount))::bigint AS original_amount,round(b.discount_amount)::bigint AS discount_amount,round(b.total_amount)::bigint AS total_amount,round(b.concession_amount)::bigint AS concession_amount,coalesce(b.voucher_code,'') AS voucher_code,b.created_at+interval '5 minutes' AS expires_at,m.title AS movie_title,coalesce(m.poster_url,'') AS poster_url,st.start_time,r.room_number,u.name AS customer_name,u.email FROM bookings b JOIN cinema_booking_branches cb ON cb.booking_id=b.id JOIN cinema_branches c ON c.id=cb.branch_id JOIN showtimes st ON st.id=b.showtime_id JOIN movies m ON m.id=st.movie_id JOIN rooms r ON r.id=st.room_id JOIN users u ON u.id=b.user_id WHERE b.id=? AND b.user_id=?"
	if lock {
		query += " FOR UPDATE OF b"
	}
	if err := db.NewRaw(query, id, uid).Scan(ctx, &b); err != nil {
		return b, err
	}
	b.Seats = []seat{}
	err := db.NewRaw("SELECT seat_number,round(price)::bigint AS price FROM booking_seats WHERE booking_id=? ORDER BY seat_number", id).Scan(ctx, &b.Seats)
	return b, err
}
func (s *server) eligible(ctx context.Context, db bun.IDB, b booking) ([]voucher, error) {
	vs, err := s.mine(ctx, db, b.UserID)
	if err != nil {
		return nil, err
	}
	var newCustomer bool
	err = db.NewRaw("SELECT NOT EXISTS(SELECT 1 FROM bookings WHERE user_id=? AND id<>? AND status='CONFIRMED') AND NOT EXISTS(SELECT 1 FROM bookings b JOIN payments p ON p.booking_id=b.id WHERE b.user_id=? AND b.id<>? AND p.status='COMPLETED')", b.UserID, b.ID, b.UserID, b.ID).Scan(ctx, &newCustomer)
	if err != nil {
		return nil, err
	}
	for i := range vs {
		v := &vs[i]
		if v.ClaimStatus != "AVAILABLE" {
			v.Reason = "Voucher " + v.ClaimStatus
			continue
		}
		if v.BranchScope=="SELECTED"{
 var allowed bool
 if err:=db.NewRaw("SELECT EXISTS(SELECT 1 FROM voucher_branches WHERE voucher_id=? AND branch_id=?)",v.ID,b.BranchID).Scan(ctx,&allowed);err!=nil{return nil,err}
 if !allowed{v.Reason="Voucher không áp dụng tại "+b.BranchName;continue}
 }
 v.Discount, v.Reason = discount(*v, b.OriginalAmount, len(b.Seats), newCustomer, time.Now())
	}
	return vs, nil
}
func (s *server) view(_ http.ResponseWriter, r *http.Request, a actor) (any, error) {
	b, err := s.loadBooking(r.Context(), s.db, r.PathValue("id"), a.ID, false)
	if err != nil {
		return nil, err
	}
	vs, err := s.eligible(r.Context(), s.db, b)
	return checkout{b, vs}, err
}
func (s *server) confirm(w http.ResponseWriter, r *http.Request, a actor) (any, error) {
	var body struct {
		UserVoucherID string `json:"user_voucher_id"`
	}
	if err := decode(w, r, &body); err != nil {
		return nil, err
	}
	ctx := r.Context()
	var b booking
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		// Serialize all checkout operations for the same customer, including first-order vouchers.
		var uid string
		if err := tx.NewRaw("SELECT id FROM users WHERE id=? FOR UPDATE", a.ID).Scan(ctx, &uid); err != nil {
			return err
		}
		var err error
		b, err = s.loadBooking(ctx, tx, r.PathValue("id"), a.ID, true)
		if err != nil {
			return err
		}
		if b.BookingType != "ONLINE" || b.Status != "PENDING" || !time.Now().Before(b.ExpiresAt) {
			return fail(409, "Đơn hàng đã hết hạn hoặc không thể xác nhận")
		}
		if b.CheckoutStatus == "CONFIRMED" {
			return nil
		}
		if b.CheckoutStatus != "PENDING" || len(b.Seats) == 0 {
			return fail(409, "Vui lòng đặt ghế lại")
		}
		var hasPayment bool
		if err = tx.NewRaw("SELECT EXISTS(SELECT 1 FROM payments WHERE booking_id=?)", b.ID).Scan(ctx, &hasPayment); err != nil {
			return err
		}
		if hasPayment {
			return fail(409, "Đơn đã tạo thanh toán")
		}
		if body.UserVoucherID != "" {
			var selected voucher
			if err = tx.NewRaw("SELECT "+columns+",uv.id AS user_voucher_id FROM user_vouchers uv JOIN vouchers v ON v.id=uv.voucher_id WHERE uv.id=? AND uv.user_id=? FOR UPDATE OF uv,v", body.UserVoucherID, a.ID).Scan(ctx, &selected); err != nil {
				return err
			}
			vs, err := s.eligible(ctx, tx, b)
			if err != nil {
				return err
			}
			for _, v := range vs {
				if v.UserVoucherID == selected.UserVoucherID {
					selected = v
					break
				}
			}
			if selected.Discount <= 0 || selected.Reason != "" {
				return fail(409, "Voucher không đủ điều kiện: "+selected.Reason)
			}
			if selected.TargetType == "NEW_CUSTOMER" {
				var pending bool
				if err = tx.NewRaw("SELECT EXISTS(SELECT 1 FROM voucher_usages x JOIN user_vouchers uv ON uv.id=x.user_voucher_id JOIN vouchers v ON v.id=uv.voucher_id WHERE uv.user_id=? AND v.target_type='NEW_CUSTOMER' AND x.status='RESERVED')", a.ID).Scan(ctx, &pending); err != nil {
					return err
				}
				if pending {
					return fail(409, "Một ưu đãi khách hàng mới đang được giữ")
				}
			}
			b.DiscountAmount = selected.Discount
			b.VoucherCode = selected.Code
			if _, err = tx.ExecContext(ctx, "INSERT INTO voucher_usages(id,user_voucher_id,booking_id,original_amount,discount_amount,final_amount,status,expires_at) VALUES(?,?,?,?,?,?,'RESERVED',?)", uuid.NewString(), selected.UserVoucherID, b.ID, b.OriginalAmount, b.DiscountAmount, b.OriginalAmount-b.DiscountAmount, b.ExpiresAt); err != nil {
				return err
			}
		}
		b.TotalAmount = b.OriginalAmount - b.DiscountAmount + b.ConcessionAmount
		b.CheckoutStatus = "CONFIRMED"
		_, err = tx.ExecContext(ctx, "UPDATE bookings SET original_amount=?,discount_amount=?,total_amount=?,voucher_code=?,checkout_status='CONFIRMED',updated_at=now() WHERE id=?", b.OriginalAmount, b.DiscountAmount, b.TotalAmount, b.VoucherCode, b.ID)
		return err
	})
	return b, err
}

var codePattern = regexp.MustCompile("^[A-Z0-9_-]{3,32}$")

func (s *server) adminList(_ http.ResponseWriter, r *http.Request, a actor) (any, error) {
	vs := []voucher{}
	q:="SELECT "+columns+",(SELECT count(*) FROM voucher_usages x JOIN user_vouchers uv ON uv.id=x.user_voucher_id WHERE uv.voucher_id=v.id AND x.status='USED')::int AS used_quantity FROM vouchers v WHERE true"
 var args []any
 if a.Role!="admin"{q+=managerScope;args=append(args,a.ID)}
 err:=s.db.NewRaw(q+" ORDER BY v.created_at DESC",args...).Scan(r.Context(),&vs)
	return vs, err
}
func validateVoucher(v voucher) error {
	switch {
	case !codePattern.MatchString(v.Code):
		return fail(400, "Mã voucher phải có 3–32 ký tự A–Z, 0–9, dấu gạch ngang hoặc gạch dưới")
	case strings.TrimSpace(v.Name) == "" || len(v.Name) > 150:
		return fail(400, "Tên chương trình không được để trống hoặc dài quá 150 byte")
	case len(v.Description) > 1000:
		return fail(400, "Mô tả không được dài quá 1000 byte")
	case v.StartAt.IsZero() || v.EndAt.IsZero():
		return fail(400, "Vui lòng nhập thời gian bắt đầu và kết thúc")
	case !v.EndAt.After(v.StartAt):
		return fail(400, "Thời gian kết thúc phải sau thời gian bắt đầu")
	case v.DiscountType != "FIXED" && v.DiscountType != "PERCENTAGE":
		return fail(400, "Loại giảm giá không hợp lệ")
	case v.DiscountValue <= 0 || v.DiscountValue > 100000000:
		return fail(400, "Giá trị giảm phải từ 1 đến 100.000.000")
	case v.DiscountType == "PERCENTAGE" && v.DiscountValue > 100:
		return fail(400, "Phần trăm giảm phải từ 1 đến 100")
	case v.MaxDiscount < 0 || v.MinOrderAmount < 0:
		return fail(400, "Giảm tối đa và đơn tối thiểu không được âm")
	case v.MinTicketQuantity < 1 || v.MinTicketQuantity > 10:
		return fail(400, "Số vé tối thiểu phải từ 1 đến 10")
	case v.TotalQuantity < 1 || v.TotalQuantity > 1000000:
		return fail(400, "Số lượng phát hành phải từ 1 đến 1.000.000")
	case v.TargetType != "ALL" && v.TargetType != "NEW_CUSTOMER":
		return fail(400, "Đối tượng áp dụng không hợp lệ")
	case v.Status != "DRAFT" && v.Status != "ACTIVE" && v.Status != "INACTIVE":
		return fail(400, "Trạng thái không hợp lệ")
	}
	return nil
}
func (s *server) adminCreate(w http.ResponseWriter, r *http.Request, a actor) (any, error) {
	var v voucher
	if err := decode(w, r, &v); err != nil {
		return nil, err
	}
	v.Code = strings.ToUpper(strings.TrimSpace(v.Code))
	if err := validateVoucher(v); err != nil {
		return nil, err
	}
 if err:=normalizeScope(&v);err!=nil{return nil,err}
 v.ID=uuid.NewString()
 err:=s.db.RunInTx(r.Context(),nil,func(ctx context.Context,tx bun.Tx)error{
 if err:=validateScopeAccess(ctx,tx,a,v);err!=nil{return err}
 result, err := tx.ExecContext(ctx, "INSERT INTO vouchers(id,code,name,description,discount_type,discount_value,max_discount,min_order_amount,min_ticket_quantity,total_quantity,target_type,start_at,end_at,status,created_by) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(code) DO NOTHING", v.ID, v.Code, v.Name, v.Description, v.DiscountType, v.DiscountValue, v.MaxDiscount, v.MinOrderAmount, v.MinTicketQuantity, v.TotalQuantity, v.TargetType, v.StartAt, v.EndAt, v.Status, a.ID)
 if err!=nil{return err}
 n,err:=result.RowsAffected();if err!=nil{return err};if n==0{return fail(409,"Mã voucher đã tồn tại")}
 for _,id:=range v.BranchIDs{
 if _,err:=tx.ExecContext(ctx,"INSERT INTO voucher_branches(voucher_id,branch_id) VALUES(?,?)",v.ID,id);err!=nil{return err}
 }
 return nil
 })
 if err!=nil{return nil,err}
	return v, nil
}
func (s *server) adminStatus(w http.ResponseWriter, r *http.Request, a actor) (any, error) {
	var body struct {
		Status string `json:"status"`
	}
	if err := decode(w, r, &body); err != nil {
		return nil, err
	}
	if body.Status != "ACTIVE" && body.Status != "INACTIVE" && body.Status != "DRAFT" {
		return nil, fail(400, "Trạng thái không hợp lệ")
	}
 err:=s.db.RunInTx(r.Context(),nil,func(ctx context.Context,tx bun.Tx)error{
 var v voucher
 v.ID=r.PathValue("id")
 v.BranchIDs=[]string{}
 if err:=tx.NewRaw("SELECT branch_id FROM voucher_branches WHERE voucher_id=? ORDER BY branch_id",v.ID).Scan(ctx,&v.BranchIDs);err!=nil{return err}
 v.BranchScope="ALL";if len(v.BranchIDs)>0{v.BranchScope="SELECTED"}
 if err:=validateScopeAccess(ctx,tx,a,v);err!=nil{return err}
 res,err:=tx.ExecContext(ctx,"UPDATE vouchers SET status=? WHERE id=?",body.Status,v.ID)
 if err!=nil{return err};n,err:=res.RowsAffected();if err!=nil{return err};if n==0{return fail(404,"Voucher không tồn tại")}
 return nil
 })
 if err!=nil{return nil,err}
	return body, nil
}

// Reconcile only terminal bookings, never release on a timer alone: payment and expiry
// already serialize on the booking row. Repeated transactions are idempotent.
func (s *server) reconcile(ctx context.Context) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE voucher_usages x SET status='USED',used_at=now() WHERE x.status='RESERVED' AND EXISTS(SELECT 1 FROM payments p WHERE p.booking_id=x.booking_id AND p.status='COMPLETED')")
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE voucher_usages x SET status='RELEASED' WHERE x.status='RESERVED' AND EXISTS(SELECT 1 FROM bookings b WHERE b.id=x.booking_id AND b.status='CANCELLED') AND NOT EXISTS(SELECT 1 FROM payments p WHERE p.booking_id=x.booking_id AND p.status='COMPLETED')")
		return err
	})
}
func main() {
	dsn, secret := os.Getenv("DB_DSN"), os.Getenv("JWT_SECRET")
	if dsn == "" || secret == "" {
		log.Fatal("DB_DSN and JWT_SECRET are required")
	}
	db := bun.NewDB(sql.OpenDB(pgdriver.NewConnector(pgdriver.WithDSN(dsn))), pgdialect.New())
	defer db.Close()
	s := &server{db, []byte(secret)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		if err := db.PingContext(r.Context()); err != nil {
			sendErr(w, err)
			return
		}
		send(w, 200, "ok")
	})
	mux.HandleFunc("GET /api/v1/vouchers", s.handle(false, false, s.public))
	mux.HandleFunc("GET /api/v1/vouchers/me", s.handle(true, false, s.wallet))
	mux.HandleFunc("POST /api/v1/vouchers/{id}/claim", s.handle(true, false, s.claim))
	mux.HandleFunc("GET /api/v1/bookings/{id}/checkout", s.handle(true, false, s.view))
	mux.HandleFunc("POST /api/v1/bookings/{id}/checkout", s.handle(true, false, s.confirm))
	mux.HandleFunc("GET /api/v1/admin/vouchers/branches",s.handle(true,true,s.adminBranches))
 mux.HandleFunc("GET /api/v1/admin/vouchers", s.handle(true, true, s.adminList))
	mux.HandleFunc("POST /api/v1/admin/vouchers", s.handle(true, true, s.adminCreate))
	mux.HandleFunc("PATCH /api/v1/admin/vouchers/{id}/status", s.handle(true, true, s.adminStatus))
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			if err := s.reconcile(ctx); err != nil {
				log.Printf("reconcile: %v", err)
			}
			cancel()
		}
	}()
	log.Fatal((&http.Server{Addr: ":8090", Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second}).ListenAndServe())
}
