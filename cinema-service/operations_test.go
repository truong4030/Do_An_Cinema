package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
	"github.com/uptrace/bun/driver/pgdriver"
)

func TestOperationRoutesRequireAccount(t *testing.T) {
	s := &server{secret: []byte("test")}
	mux := s.routes()
	for _, path := range []string{"GET rooms", "POST rooms", "PUT rooms/" + legacyID, "DELETE rooms/" + legacyID,
		"GET seats", "POST seats", "PATCH seats/" + legacyID + "/status", "DELETE seats/" + legacyID,
		"GET showtimes/options", "GET showtimes", "POST showtimes", "PUT showtimes/" + legacyID, "DELETE showtimes/" + legacyID} {
		method, tail, _ := strings.Cut(path, " ")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, "/api/v1/admin/cinemas/operations/"+legacyID+"/"+tail, nil))
		if w.Code != 401 {
			t.Fatalf("%s: %d", path, w.Code)
		}
	}
}
func TestOperationSeatValidation(t *testing.T) {
	for _, tc := range []struct {
		row, number, kind, status string
		valid                     bool
	}{
		{"aa", "1", "REGULAR", "AVAILABLE", true}, {"H", "07", "VIP", "BLOCKED", true},
		{"A", "0", "VIP", "AVAILABLE", false}, {"B", "1", "COUPLE", "OCCUPIED", false},
		{"ZZZ", "2", "REGULAR", "MAINTENANCE", false}, {"Z", "2", "FAKE", "BLOCKED", false},
	} {
		in := seatInput{legacyID, tc.row, tc.number, tc.kind, tc.status}
		if (in.validate() == nil) != tc.valid {
			t.Errorf("unexpected validation for %+v", tc)
		}
		if tc.valid && tc.number == "1" && (in.Row != "AA" || in.Number != "01") {
			t.Fatal("seat not normalized")
		}
	}
}

// This suite commits real HTTP requests, including canceled history.
// It only runs against an explicitly supplied disposable fixture database.
func TestOperationPostgres(t *testing.T) {
	dsn := os.Getenv("CINEMA_OPERATIONS_TEST_DSN")
	if dsn == "" {
		t.Skip("requires disposable multi-branch fixture")
	}
	db := bun.NewDB(sql.OpenDB(pgdriver.NewConnector(pgdriver.WithDSN(dsn))), pgdialect.New())
	defer db.Close()
	ctx := context.Background()
	query := func(q string, dst any, args ...any) {
		t.Helper()
		if err := db.NewRaw(q, args...).Scan(ctx, dst); err != nil {
			t.Fatal(err)
		}
	}
	var hq2, draft, admin, manager, ticket, movie string
	query("SELECT id FROM cinema_branches WHERE code='HQ002' AND status='ACTIVE'", &hq2)
	query("SELECT id FROM cinema_branches WHERE status='DRAFT' LIMIT 1", &draft)
	query("SELECT u.id FROM users u JOIN roles r ON u.role_id=r.id WHERE r.name='admin' AND u.status='ACTIVE' LIMIT 1", &admin)
	query("SELECT u.id FROM users u JOIN roles r ON u.role_id=r.id JOIN staff_branch_assignments a ON a.user_id=u.id WHERE a.branch_id=? AND u.status='ACTIVE' AND r.name='manager_staff' AND NOT EXISTS(SELECT 1 FROM staff_branch_assignments WHERE user_id=u.id AND branch_id=?) LIMIT 1", &manager, hq2, legacyID)
	query("SELECT u.id FROM users u JOIN roles r ON u.role_id=r.id WHERE r.name='ticket_staff' AND u.status='ACTIVE' LIMIT 1", &ticket)
	var duration int
	query("SELECT id FROM movies WHERE status IN ('SHOWING','UPCOMING') AND duration BETWEEN 1 AND 600 LIMIT 1", &movie)
	query("SELECT duration FROM movies WHERE id=?", &duration, movie)
	var number int
	query("SELECT n FROM generate_series(8000,9999) n WHERE NOT EXISTS(SELECT 1 FROM rooms WHERE room_number=n) LIMIT 1", &number)
	s := &server{db: db, secret: []byte(uuid.NewString())}
	mux := s.routes()
	type obj = map[string]any
	request := func(user, branch, method, path string, payload obj) *httptest.ResponseRecorder {
		data, _ := json.Marshal(payload)
		req := httptest.NewRequest(method, "/api/v1/admin/cinemas/operations/"+branch+"/"+path, bytes.NewReader(data))
		// A role in a stale token cannot elevate current DB permissions.
		tok, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"userId": user, "role": "admin", "exp": time.Now().Add(time.Minute).Unix()}).SignedString(s.secret)
		req.Header.Set("Authorization", "Bearer "+tok)
		resp := httptest.NewRecorder()
		mux.ServeHTTP(resp, req)
		return resp
	}
	call := func(user, branch, method, path string, payload obj, want int) obj {
		t.Helper()
		w := request(user, branch, method, path, payload)
		if w.Code != want {
			t.Fatalf("%s %s expected %d got %d %s", method, path, want, w.Code, w.Body.String())
		}
		var body obj
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		result, _ := body["data"].(obj)
		return result
	}
	call(admin, draft, "GET", "rooms", nil, 409)
	call(admin, draft, "POST", "rooms", nil, 409)
	call(ticket, hq2, "GET", "rooms", nil, 403)
	call(ticket, hq2, "GET", "showtimes/options", nil, 403)
	call(manager, legacyID, "GET", "seats", nil, 403)
	call(manager, legacyID, "POST", "rooms", nil, 403)
	call(manager, hq2, "GET", "rooms?branch_id="+legacyID, nil, 400)
	call(manager, hq2, "GET", "showtimes/options", nil, 200)
	plan := obj{"room_number": number, "room_type": "STANDARD", "capacity": 10}
	room := call(manager, hq2, "POST", "rooms", plan, 200)["id"].(string)
	other := call(admin, legacyID, "POST", "rooms", plan, 200)["id"].(string)
	call(admin, hq2, "POST", "rooms", plan, 409)
	call(admin, hq2, "GET", "rooms/"+other, nil, 404)
	call(admin, hq2, "DELETE", "rooms/"+other, nil, 404)
	call(admin, hq2, "PUT", "rooms/"+other, obj{"room_number": 1, "room_type": "VIP", "capacity": 3, "status": "ACTIVE"}, 404)
	call(admin, legacyID, "DELETE", "rooms/"+other, nil, 200)
	plan["status"] = "MAINTENANCE"
	plan["capacity"] = 8
	plan["room_type"] = "VIP"
	call(manager, hq2, "PUT", "rooms/"+room, plan, 409)
	plan["rebuild"] = true
	call(manager, hq2, "PUT", "rooms/"+room, plan, 200)
	plan["status"] = "ACTIVE"
	call(manager, hq2, "PUT", "rooms/"+room, plan, 200)
	check := call(manager, hq2, "GET", "rooms/"+room, nil, 200)
	if check["actual_seats"] != float64(8) || check["capacity"] != float64(8) || check["status"] != "ACTIVE" {
		t.Fatalf("room: %+v", check)
	}
	seatData := obj{"room_id": room, "row_number": "aa", "seat_number": "1", "seat_type": "VIP"}
	seat := call(manager, hq2, "POST", "seats", seatData, 200)["id"].(string)
	call(manager, hq2, "POST", "seats", seatData, 409)
	call(admin, legacyID, "GET", "seats/"+seat, nil, 404)
	call(admin, legacyID, "PATCH", "seats/"+seat+"/status", obj{"status": "BLOCKED"}, 404)
	seatData["status"] = "BLOCKED"
	seatData["seat_type"] = "COUPLE"
	call(manager, hq2, "PUT", "seats/"+seat, seatData, 200)
	call(manager, hq2, "PATCH", "seats/"+seat+"/status", obj{"status": "MAINTENANCE"}, 200)
	check = call(manager, hq2, "GET", "seats/"+seat, nil, 200)
	if check["status"] != "MAINTENANCE" || check["seat_number"] != "01" || check["seat_type"] != "COUPLE" {
		t.Fatal(check)
	}
	call(manager, hq2, "DELETE", "seats/"+seat, nil, 200)
	if call(manager, hq2, "GET", "rooms/"+room, nil, 200)["capacity"] != float64(8) {
		t.Fatal("capacity mismatch")
	}
	start := time.Now().UTC().Truncate(time.Minute).Add(48 * time.Hour)
	show := obj{"room_id": room, "movie_id": movie, "format": "2D", "start_time": start, "base_price": 65000}
	call(admin, legacyID, "POST", "showtimes", show, 404)
	show["format"] = "IMAX"
	call(admin, hq2, "POST", "showtimes", show, 400)
	show["format"] = "2D"
	results := make(chan *httptest.ResponseRecorder, 2)
	for i := 0; i < 2; i++ {
		go func() { results <- request(manager, hq2, "POST", "showtimes", show) }()
	}
	first, second := <-results, <-results
	if first.Code != 200 {
		first, second = second, first
	}
	if first.Code != 200 || second.Code != 409 {
		t.Fatalf("overlap %s / %s", first.Body.String(), second.Body.String())
	}
	var body obj
	_ = json.Unmarshal(first.Body.Bytes(), &body)
	id := body["data"].(obj)["id"].(string)
	call(admin, legacyID, "DELETE", "showtimes/"+id, nil, 404)
	call(admin, legacyID, "PUT", "showtimes/"+id, show, 404)
	call(admin, hq2, "DELETE", "rooms/"+room, nil, 409)
	show["base_price"] = 72000
	call(manager, hq2, "PUT", "showtimes/"+id, show, 200)
	// Public sale reads must follow the scoped edit and disappear on cancellation.
	sale := func(branch string, want int) {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/cinemas/showtimes/"+id+"/booking?branch_id="+branch, nil))
		if w.Code != want {
			t.Fatalf("sale detail: %d %s", w.Code, w.Body.String())
		}
		if want == 200 {
			var result struct {
				Data saleDetail `json:"data"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if result.Data.BranchID != hq2 || result.Data.Room.ID != room || result.Data.BasePrice != 72000 || len(result.Data.Seats) != 8 {
				t.Fatal("wrong branch, room, price or seat count in sale detail")
			}
		}
	}
	sale(hq2, 200)
	sale(legacyID, 404)
	show["start_time"] = start.Add(time.Duration(duration+14) * time.Minute)
	call(manager, hq2, "POST", "showtimes", show, 409)
	show["start_time"] = start.Add(time.Duration(duration+15) * time.Minute)
	id2 := call(manager, hq2, "POST", "showtimes", show, 200)["id"].(string)
	call(manager, hq2, "PUT", "showtimes/"+id, show, 409)
	for _, sid := range []string{id, id2} {
		call(manager, hq2, "DELETE", "showtimes/"+sid, nil, 200)
		if call(manager, hq2, "GET", "showtimes/"+sid, nil, 200)["status"] != "CANCELED" {
			t.Fatal("history missing")
		}
	}
	sale(hq2, 404)
	var sold struct {
		Seat string
		Room string
		Show string
	}
	query(`SELECT t.seat_id AS seat,r.id AS room,st.id AS show FROM tickets t JOIN showtimes st ON st.id=t.showtime_id JOIN rooms r ON st.room_id=r.id WHERE r.branch_id=? AND st.start_time>now() LIMIT 1`, &sold, hq2)
	call(admin, hq2, "PATCH", "seats/"+sold.Seat+"/status", obj{"status": "BLOCKED"}, 409)
	call(admin, hq2, "DELETE", "seats/"+sold.Seat, nil, 409)
	call(admin, hq2, "DELETE", "rooms/"+sold.Room, nil, 409)
	call(admin, hq2, "DELETE", "showtimes/"+sold.Show, nil, 409)
	call(admin, hq2, "PUT", "showtimes/"+sold.Show, show, 409)
	listing := call(manager, hq2, "GET", fmt.Sprintf("rooms?search=%d", number), nil, 200)
	if len(listing["data"].([]any)) != 1 {
		t.Fatal("wrong room scope")
	}
}

func TestOperationPermissions(t *testing.T) {
	active := branchRecord{ID: legacyID, Status: "ACTIVE"}
	for _, a := range []workspaceAccess{
		{Role: "manager_staff", ManageRooms: true},
		{Role: "manager_staff", ManageShowtimes: true},
		{Role: "ticket_staff", ManageRooms: true, ManageShowtimes: true},
	} {
		for _, schedule := range []bool{true, false} {
			allowed := a.Role == "manager_staff" && (schedule && a.ManageShowtimes || !schedule && a.ManageRooms)
			err := authorizeOperation(context.Background(), bun.Tx{}, active, a, schedule, false)
			if (err == nil) != allowed {
				t.Fatalf("unexpected decision for %+v, schedule %v", a, schedule)
			}
		}
	}
}
