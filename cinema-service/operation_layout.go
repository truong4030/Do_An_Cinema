package main

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
)

func lockRoom(ctx context.Context, tx bun.Tx, branch, id string) (existingRoom, error) {
	var room existingRoom
	err := tx.NewRaw(`SELECT r.id,r.room_number,r.room_type,r.capacity,r.status,
  (SELECT count(*) FROM seats s WHERE s.room_id=r.id) AS actual_seats
  FROM rooms r WHERE r.branch_id=? AND r.id=? FOR UPDATE`, branch, id).Scan(ctx, &room)
	return room, err
}

func requireFreeLayout(ctx context.Context, tx bun.Tx, id string, remove bool) error {
	var used bool
	if err := tx.NewRaw(`SELECT EXISTS(SELECT 1 FROM showtimes WHERE room_id=? AND (? OR status<>'CANCELED'))
  OR EXISTS(SELECT 1 FROM seats s WHERE s.room_id=? AND
   (EXISTS(SELECT 1 FROM booking_seats WHERE seat_id=s.id) OR EXISTS(SELECT 1 FROM tickets WHERE seat_id=s.id)))`, id, remove, id).Scan(ctx, &used); err != nil {
		return err
	}
	if used {
		return fail(409, "Phòng đã có lịch chiếu hoặc giao dịch. Giữ nguyên sơ đồ và lịch sử của phòng.")
	}
	return nil
}

type physicalSeat struct {
	bun.BaseModel `bun:"table:seats"`
	ID            string `bun:"id,pk"`
	RoomID        string
	RowNumber     string
	SeatNumber    string
	SeatType      string
	Status        string
}

func initializeLayout(ctx context.Context, tx bun.Tx, id, kind string, count int) error {
	layout, err := BuildSeatLayout(kind, count)
	if err != nil {
		return fail(400, err.Error())
	}
	seats := make([]physicalSeat, 0, len(layout))
	for _, p := range layout {
		seats = append(seats, physicalSeat{ID: uuid.NewString(), RoomID: id, RowNumber: p.Row, SeatNumber: p.Number, SeatType: p.Type, Status: "AVAILABLE"})
	}
	_, err = tx.NewInsert().Model(&seats).Exec(ctx)
	return err
}

func saveRoom(ctx context.Context, tx bun.Tx, b branchRecord, _ workspaceAccess, w http.ResponseWriter, r *http.Request) (any, error) {
	var in struct {
		roomPlan
		Status  string `json:"status"`
		Rebuild bool   `json:"rebuild"`
	}
	if err := decode(w, r, &in); err != nil {
		return nil, err
	}
	if err := validatePlan(in.roomPlan); err != nil {
		return nil, err
	}
	id := r.PathValue("room")
	if id == "" && in.Status == "" {
		in.Status = "ACTIVE"
	}
	switch in.Status {
	case "ACTIVE", "INACTIVE", "MAINTENANCE":
	default:
		return nil, fail(400, "Trạng thái phòng không hợp lệ")
	}
	if id == "" {
		id = uuid.NewString()
		if _, err := tx.ExecContext(ctx, "INSERT INTO rooms(id,branch_id,room_number,room_type,capacity,status) VALUES(?,?,?,?,?,?)", id, b.ID, in.RoomNumber, in.RoomType, in.Capacity, in.Status); err != nil {
			return nil, err
		}
		return map[string]string{"id": id}, initializeLayout(ctx, tx, id, in.RoomType, in.Capacity)
	}
	room, err := lockRoom(ctx, tx, b.ID, id)
	if err != nil {
		return nil, err
	}
	rebuild := room.RoomType != in.RoomType || room.Capacity != in.Capacity
	if rebuild && !in.Rebuild {
		return nil, fail(409, "Cần xác nhận tạo lại sơ đồ ghế")
	}
	if rebuild || room.RoomNumber != in.RoomNumber {
		if err := requireFreeLayout(ctx, tx, id, false); err != nil {
			return nil, err
		}
	}
	if in.Status != room.Status && in.Status != "ACTIVE" {
		var busy bool
		if err := tx.NewRaw("SELECT EXISTS(SELECT 1 FROM showtimes WHERE room_id=? AND status IN ('SCHEDULED','ONGOING') AND end_time>now())", id).Scan(ctx, &busy); err != nil {
			return nil, err
		}
		if busy {
			return nil, fail(409, "Phòng đang có suất chiếu chưa kết thúc")
		}
	}
	if _, err = tx.ExecContext(ctx, "UPDATE rooms SET room_number=?,room_type=?,capacity=?,status=?,updated_at=now() WHERE branch_id=? AND id=?", in.RoomNumber, in.RoomType, in.Capacity, in.Status, b.ID, id); err != nil {
		return nil, err
	}
	if rebuild {
		if _, err = tx.ExecContext(ctx, "DELETE FROM seats WHERE room_id=?", id); err != nil {
			return nil, err
		}
		err = initializeLayout(ctx, tx, id, in.RoomType, in.Capacity)
	}
	return map[string]string{"id": id}, err
}

func deleteRoom(ctx context.Context, tx bun.Tx, b branchRecord, _ workspaceAccess, _ http.ResponseWriter, r *http.Request) (any, error) {
	room, err := lockRoom(ctx, tx, b.ID, r.PathValue("room"))
	if err != nil {
		return nil, err
	}
	if err := requireFreeLayout(ctx, tx, room.ID, true); err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, "DELETE FROM rooms WHERE id=? AND branch_id=?", room.ID, b.ID)
	return true, err
}

func repairRoom(ctx context.Context, tx bun.Tx, b branchRecord, _ workspaceAccess, _ http.ResponseWriter, r *http.Request) (any, error) {
	room, err := lockRoom(ctx, tx, b.ID, r.PathValue("room"))
	if err != nil {
		return nil, err
	}
	if err := requireFreeLayout(ctx, tx, room.ID, false); err != nil {
		return nil, err
	}
	if strings.HasSuffix(r.URL.Path, "/initialize") {
		if room.ActualSeats != 0 {
			return nil, fail(409, "Phòng đã có ghế")
		}
		return true, initializeLayout(ctx, tx, room.ID, room.RoomType, room.Capacity)
	}
	return true, setCapacity(ctx, tx, b.ID, room.ID, room.ActualSeats)
}

func setCapacity(ctx context.Context, tx bun.Tx, branch, room string, count int) error {
	if count < 1 || count > 500 {
		return fail(409, "Phòng cần có từ 1 đến 500 ghế")
	}
	_, err := tx.ExecContext(ctx, "UPDATE rooms SET capacity=?,updated_at=now() WHERE branch_id=? AND id=?", count, branch, room)
	return err
}

type seatInput struct {
	RoomID string `json:"room_id"`
	Row    string `json:"row_number"`
	Number string `json:"seat_number"`
	Kind   string `json:"seat_type"`
	Status string `json:"status"`
}

var rowPattern = regexp.MustCompile("^[A-Z]{1,2}$")
var numberPattern = regexp.MustCompile("^[0-9]{1,3}$")

func (in *seatInput) validate() error {
	in.Row = strings.ToUpper(strings.TrimSpace(in.Row))
	in.Number = strings.TrimSpace(in.Number)
	n, err := strconv.Atoi(in.Number)
	if !validID(in.RoomID) || !rowPattern.MatchString(in.Row) || !numberPattern.MatchString(in.Number) || err != nil || n < 1 || n > 500 {
		return fail(400, "Chọn phòng, hàng A–ZZ và số ghế từ 1 đến 500")
	}
	in.Number = fmt.Sprintf("%02d", n)
	switch in.Kind {
	case "REGULAR", "VIP", "COUPLE":
	default:
		return fail(400, "Loại ghế không hợp lệ")
	}
	switch in.Status {
	case "AVAILABLE", "BLOCKED", "MAINTENANCE":
	default:
		return fail(400, "Trạng thái ghế không hợp lệ")
	}
	return nil
}

func saveSeat(ctx context.Context, tx bun.Tx, b branchRecord, a workspaceAccess, w http.ResponseWriter, r *http.Request) (any, error) {
	id := r.PathValue("seat")
	var old physicalSeat
	if id != "" {
		if err := tx.NewRaw("SELECT s.id,s.room_id,s.row_number,s.seat_number,s.seat_type,s.status FROM seats s JOIN rooms r ON r.id=s.room_id WHERE r.branch_id=? AND s.id=? FOR UPDATE OF s", b.ID, id).Scan(ctx, &old); err != nil {
			return nil, err
		}
		if r.Method == "PATCH" {
			r.SetPathValue("room", old.RoomID)
			return operationalSeatStatus(ctx, tx, b, a, w, r)
		}
	}
	if r.Method == "DELETE" {
		room, err := lockRoom(ctx, tx, b.ID, old.RoomID)
		if err != nil {
			return nil, err
		}
		if err := requireFreeLayout(ctx, tx, room.ID, false); err != nil {
			return nil, err
		}
		if err := setCapacity(ctx, tx, b.ID, room.ID, room.ActualSeats-1); err != nil {
			return nil, err
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM seats WHERE id=? AND room_id=?", id, room.ID)
		return true, err
	}
	var in seatInput
	if err := decode(w, r, &in); err != nil {
		return nil, err
	}
	if id == "" && in.Status == "" {
		in.Status = "AVAILABLE"
	}
	if err := in.validate(); err != nil {
		return nil, err
	}
	if id != "" && in.RoomID != old.RoomID {
		return nil, fail(409, "Không được chuyển ghế sang phòng khác")
	}
	room, err := lockRoom(ctx, tx, b.ID, in.RoomID)
	if err != nil {
		return nil, err
	}
	var duplicate bool
	if err := tx.NewRaw(`SELECT EXISTS(SELECT 1 FROM seats WHERE room_id=? AND upper(row_number)=? AND ltrim(seat_number,'0')=ltrim(?,'0') AND id<>?)`, room.ID, in.Row, in.Number, id).Scan(ctx, &duplicate); err != nil {
		return nil, err
	}
	if duplicate {
		return nil, fail(409, "Vị trí ghế này đã tồn tại trong phòng")
	}
	if id == "" {
		if err := requireFreeLayout(ctx, tx, room.ID, false); err != nil {
			return nil, err
		}
		if err := setCapacity(ctx, tx, b.ID, room.ID, room.ActualSeats+1); err != nil {
			return nil, err
		}
		id = uuid.NewString()
		_, err = tx.ExecContext(ctx, "INSERT INTO seats(id,room_id,row_number,seat_number,seat_type,status) VALUES(?,?,?,?,?,?)", id, room.ID, in.Row, in.Number, in.Kind, in.Status)
	} else {
		_, err = tx.ExecContext(ctx, "UPDATE seats SET row_number=?,seat_number=?,seat_type=?,status=?,updated_at=now() WHERE id=? AND room_id=?", in.Row, in.Number, in.Kind, in.Status, id, room.ID)
	}
	return map[string]string{"id": id}, err
}
