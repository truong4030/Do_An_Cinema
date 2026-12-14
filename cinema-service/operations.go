package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/driver/pgdriver"
)

func authorizeOperation(ctx context.Context, tx bun.Tx, b branchRecord, a workspaceAccess, schedule, write bool) error {
	if a.Role != "admin" && a.Role != "manager_staff" || schedule && !a.ManageShowtimes || !schedule && !a.ManageRooms {
		return fail(403, "Không có quyền quản lý chức năng này")
	}
	if b.Status != "ACTIVE" {
		return fail(409, "Chi nhánh chưa mở bán. Hãy sử dụng Không gian chi nhánh.")
	}
	if !write {
		return nil
	}
	perm := "room_manage"
	if schedule {
		perm = "showtime_manage"
	}
	_, err := tx.ExecContext(ctx, "SELECT cinema_begin_operations(?,?,?)", b.ID, a.UserID, perm)
	return err
}

func operationError(err error) error {
	var pg pgdriver.Error
	if !errors.As(err, &pg) {
		return err
	}
	switch pg.Field('C') {
	case "42883":
		return fail(503, "Cần cập nhật cơ sở dữ liệu bằng branch-operations")
	case "42501":
		return fail(403, "Không được quản lý dữ liệu tại chi nhánh này")
	case "23505":
		return fail(409, "Số phòng hoặc vị trí ghế đã tồn tại")
	case "23503", "23514", "40001", "40P01":
		return fail(409, "Dữ liệu đã thay đổi hoặc có lịch chiếu, giao dịch liên quan. Hãy kiểm tra lại.")
	}
	return err
}

// workspace handles JWT, active account, current membership, and a common
// branch lock on writes. Room lookups for scheduling have a dedicated route.
func (s *server) registerOperations(mux *http.ServeMux) {
	bind := func(method, path string, h workspaceHandler) {
		schedule := strings.HasPrefix(path, "showtimes")
		access := ""
		if method != "GET" {
			access = "operate_rooms"
			if strings.HasPrefix(path, "seats") {
				access = "operate_seats"
			}
			if schedule {
				access = "operate_showtimes"
			}
		}
		next := s.workspace(access, func(ctx context.Context, tx bun.Tx, b branchRecord, a workspaceAccess, w http.ResponseWriter, r *http.Request) (any, error) {
			if method == "GET" {
				if strings.HasPrefix(path, "seats") {
					a.ManageRooms = a.ManageSeats
				} else if !schedule {
					a.ManageRooms = a.ViewRooms
				}
				if err := authorizeOperation(ctx, tx, b, a, schedule, false); err != nil {
					return nil, err
				}
			}
			if r.URL.Query().Has("branch_id") {
				return nil, fail(400, "Chi nhánh phải nằm trong đường dẫn")
			}
			for _, field := range []string{"room", "seat", "showtime"} {
				if id := r.PathValue(field); id != "" && !validID(id) {
					return nil, fail(400, "Mã dữ liệu không hợp lệ")
				}
			}
			return h(ctx, tx, b, a, w, r)
		})
		mux.HandleFunc(method+" /api/v1/admin/cinemas/operations/{branch}/"+path, s.wrap(false, func(w http.ResponseWriter, r *http.Request) (any, error) {
			data, err := next(w, r)
			return data, operationError(err)
		}))
	}
	bind("GET", "rooms", operationList("room"))
	bind("GET", "rooms/{room}", operationList("room"))
	bind("POST", "rooms", saveRoom)
	bind("PUT", "rooms/{room}", saveRoom)
	bind("DELETE", "rooms/{room}", deleteRoom)
	bind("POST", "rooms/{room}/initialize", repairRoom)
	bind("POST", "rooms/{room}/sync", repairRoom)
	bind("GET", "seats", operationList("seat"))
	bind("GET", "seats/{seat}", operationList("seat"))
	bind("POST", "seats", saveSeat)
	bind("PUT", "seats/{seat}", saveSeat)
	bind("PATCH", "seats/{seat}/status", saveSeat)
	bind("DELETE", "seats/{seat}", saveSeat)
	bind("GET", "showtimes/options", scheduleOptions)
	bind("GET", "showtimes", operationList("showtime"))
	bind("GET", "showtimes/{showtime}", operationList("showtime"))
	bind("POST", "showtimes", createOperationalShowtime)
	bind("PUT", "showtimes/{showtime}", createOperationalShowtime)
	bind("DELETE", "showtimes/{showtime}", cancelOperationalShowtime)
}

const roomFields = `r.id,r.room_number,r.room_type,r.status,r.capacity,r.created_at,
 (SELECT count(*) FROM seats s WHERE s.room_id=r.id) AS actual_seats,
 (SELECT count(*) FROM seats s WHERE s.room_id=r.id AND s.status='AVAILABLE') AS available_seats`

func scheduleOptions(ctx context.Context, tx bun.Tx, b branchRecord, _ workspaceAccess, _ http.ResponseWriter, _ *http.Request) (any, error) {
	rooms := []map[string]any{}
	movies := []draftMovie{}
	if err := tx.NewRaw("SELECT "+roomFields+" FROM rooms r WHERE r.branch_id=? ORDER BY r.room_number", b.ID).Scan(ctx, &rooms); err != nil {
		return nil, err
	}
	if err := tx.NewRaw("SELECT id,title,duration,status FROM movies WHERE status IN ('SHOWING','UPCOMING') AND duration BETWEEN 1 AND 600 ORDER BY title,id").Scan(ctx, &movies); err != nil {
		return nil, err
	}
	return map[string]any{"rooms": rooms, "movies": movies}, nil
}

// Identifiers and expressions below are constants. All user input is bound.
func operationList(kind string) workspaceHandler {
	return func(ctx context.Context, tx bun.Tx, b branchRecord, _ workspaceAccess, _ http.ResponseWriter, r *http.Request) (any, error) {
		q := r.URL.Query()
		where := " WHERE r.branch_id=?"
		args := []any{b.ID}
		add := func(cond string, arg any) { where += " AND " + cond; args = append(args, arg) }
		filter := func(name, col string) {
			if v := q.Get(name); v != "" {
				add(col+"=?", v)
			}
		}
		fields, from, order, alias, search := roomFields, " FROM rooms r", "r.room_number", "r", "r.room_number::text"
		switch kind {
		case "room":
			filter("room_type", "r.room_type")
		case "seat":
			fields = "s.id,s.room_id,s.row_number,s.seat_number,s.seat_type,s.status,s.created_at,r.room_number"
			from += " JOIN seats s ON s.room_id=r.id"
			order, alias, search = "r.room_number,length(s.row_number),s.row_number,length(s.seat_number),s.seat_number,s.id", "s", "(s.row_number||s.seat_number)"
			filter("room_id", "r.id")
			filter("seat_type", "s.seat_type")
			filter("row", "s.row_number")
		case "showtime":
			fields = `st.id,st.room_id,st.movie_id,st.format,st.status,st.start_time,st.end_time,st.base_price::bigint AS base_price,
      r.room_number,m.title AS movie_title,m.duration,
      (st.status='SCHEDULED' AND st.start_time>now() AND NOT EXISTS(SELECT 1 FROM bookings WHERE showtime_id=st.id)
        AND NOT EXISTS(SELECT 1 FROM tickets WHERE showtime_id=st.id)) AS editable`
			from += " JOIN showtimes st ON st.room_id=r.id JOIN movies m ON m.id=st.movie_id"
			order, alias, search = "st.start_time DESC,st.id", "st", "m.title"
			filter("movie_id", "st.movie_id")
			filter("room_id", "r.id")
			filter("format", "st.format")
			for _, key := range []string{"from", "to"} {
				if date := q.Get(key); date != "" {
					day, err := time.ParseInLocation(time.DateOnly, date, time.FixedZone("ICT", 7*3600))
					if err != nil {
						return nil, fail(400, "Ngày không hợp lệ")
					}
					if key == "from" {
						add("st.start_time>=?", day)
					} else {
						add("st.start_time<?", day.AddDate(0, 0, 1))
					}
				}
			}
		}
		if id := r.PathValue(kind); id != "" {
			add(alias+".id=?", id)
			data := map[string]any{}
			if err := tx.NewRaw("SELECT "+fields+from+where, args...).Scan(ctx, &data); err != nil {
				return nil, err
			}
			if len(data) == 0 {
				return nil, sql.ErrNoRows
			}
			return data, nil
		}
		filter("status", alias+".status")
		if term := strings.TrimSpace(q.Get("search")); term != "" {
			add("strpos(lower("+search+"),lower(?))>0", term)
		}
		page, size := 1, 10
		if q.Has("page") {
			page, _ = strconv.Atoi(q.Get("page"))
		}
		if q.Has("size") {
			size, _ = strconv.Atoi(q.Get("size"))
		}
		if page < 1 || page > 1000000 || size < 1 || size > 1000 {
			return nil, fail(400, "Trang không hợp lệ")
		}
		var count int
		if err := tx.NewRaw("SELECT count(*)"+from+where, args...).Scan(ctx, &count); err != nil {
			return nil, err
		}
		data := []map[string]any{}
		if err := tx.NewRaw("SELECT "+fields+from+where+" ORDER BY "+order+" LIMIT ? OFFSET ?", append(args, size, (page-1)*size)...).Scan(ctx, &data); err != nil {
			return nil, err
		}
		return map[string]any{"data": data, "paging": map[string]int{"total_pages": (count + size - 1) / size, "total": count}}, nil
	}
}
