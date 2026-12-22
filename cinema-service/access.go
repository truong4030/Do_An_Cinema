package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"slices"
	"sort"

	"github.com/uptrace/bun"
)

type capability struct {
	Code     string   `json:"code"`
	Label    string   `json:"label"`
	Section  int      `json:"section"`
	Eligible []string `json:"eligible"`
	Defaults []string `json:"defaults"`
	Requires []string `json:"requires"`
	Locked   bool     `json:"locked"`
}
type matrix struct {
	Revision int64               `json:"revision"`
	Rules    []capability        `json:"rules"`
	Grants   map[string][]string `json:"grants"`
}

var operators = []string{"admin", "manager_staff", "ticket_staff"}

// Never use a JWT permission snapshot for branch access or authorization.
func can(ctx context.Context, db bun.IDB, uid, code string) (bool, error) {
	var ok bool
	err := db.NewRaw("SELECT cinema_can(?,?)", uid, code).Scan(ctx, &ok)
	return ok, err
}
func needed(ctx context.Context, db bun.IDB, uid, code string) error {
	allowed, err := can(ctx, db, uid, code)
	if err != nil {
		return err
	}
	if !allowed {
		return fail(403, "Bạn chưa được cấp quyền cho thao tác này")
	}
	return nil
}

func (s *server) accessMe(_ http.ResponseWriter, r *http.Request) (any, error) {
	uid, err := s.userID(r)
	if err != nil {
		return nil, err
	}
	var raw string
	err = s.db.NewRaw(`SELECT json_build_object('id',u.id,'name',u.name,'role',r.name,'roleId',r.id,
 'permissions',ARRAY(SELECT c.code FROM cinema_access_rules c WHERE cinema_can(u.id,c.code) ORDER BY c.code),
 'branches',ARRAY(SELECT json_build_object('id',b.id,'code',b.code,'name',b.name,'status',b.status)
  FROM cinema_branches b WHERE r.name='admin' OR EXISTS(SELECT 1 FROM cinema_staff_scope a WHERE a.user_id=u.id AND a.branch_id=b.id) ORDER BY b.code),
 'conflict',r.name='ticket_staff' AND (SELECT count(*) FROM staff_branch_assignments WHERE user_id=u.id)>1)::text
 FROM users u JOIN roles r ON r.id=u.role_id WHERE u.id=? AND upper(u.status)='ACTIVE' AND r.name IN ('admin','ticket_staff','manager_staff')`, uid).Scan(r.Context(), &raw)
	if err == sql.ErrNoRows {
		return nil, fail(403, "Tài khoản không còn quyền truy cập trang quản trị")
	}
	return json.RawMessage(raw), err
}

func readMatrix(ctx context.Context, db bun.IDB) (matrix, error) {
	var raw string
	var m matrix
	err := db.NewRaw(`SELECT json_build_object('revision',revision,
 'rules',(SELECT json_agg(c ORDER BY c.position) FROM cinema_access_rules c),
 'grants',(SELECT json_object_agg(r.name,ARRAY(SELECT c.code FROM cinema_access_rules c
 WHERE r.name=ANY(c.eligible) AND (c.locked OR EXISTS(SELECT 1 FROM role_permissions x JOIN permissions p ON x.permission_id=p.id
 WHERE x.role_id=r.id AND p.code=c.code)) ORDER BY c.code))
 FROM roles r WHERE r.name IN('admin','manager_staff','ticket_staff')))::text FROM cinema_access_state WHERE id=1`).Scan(ctx, &raw)
	if err != nil {
		return m, err
	}
	return m, json.Unmarshal([]byte(raw), &m)
}

func (s *server) policy(_ http.ResponseWriter, r *http.Request) (any, error) {
	return readMatrix(r.Context(), s.db)
}
func validateGrants(rules []capability, grants map[string][]string) error {
	if len(grants) != len(operators) {
		return fail(400, "Cần đủ ba vai trò nội bộ")
	}
	for _, role := range operators {
		codes, ok := grants[role]
		if !ok || codes == nil {
			return fail(400, "Vai trò không hợp lệ")
		}
		seen := map[string]bool{}
		for _, code := range codes {
			if seen[code] {
				return fail(400, "Mã quyền bị lặp")
			}
			seen[code] = true
		}
		valid := 0
		for _, rule := range rules {
			if !slices.Contains(rule.Eligible, role) {
				continue
			}
			if rule.Locked && !seen[rule.Code] {
				return fail(403, "Không thể gỡ quyền quản trị hệ thống")
			}
			if !seen[rule.Code] {
				continue
			}
			valid++
			for _, need := range rule.Requires {
				if !seen[need] {
					return fail(400, rule.Label+" cần quyền "+need)
				}
			}
		}
		if valid != len(codes) {
			return fail(403, "Vai trò không được cấp một trong các quyền đã chọn")
		}
		sort.Strings(codes)
	}
	return nil
}
func recordChange(ctx context.Context, tx bun.Tx, actor, subject, action string, old, new []string) error {
	a, _ := json.Marshal(old)
	b, _ := json.Marshal(new)
	_, err := tx.ExecContext(ctx, `INSERT INTO cinema_access_log(actor_id,actor_name,subject,action,before_values,after_values)
 SELECT id,name,?,?,?::jsonb,?::jsonb FROM users WHERE id=?`, subject, action, string(a), string(b), actor)
	return err
}
func (s *server) savePolicy(w http.ResponseWriter, r *http.Request) (any, error) {
	uid, err := s.userID(r)
	if err != nil {
		return nil, err
	}
	var in struct {
		Revision int64               `json:"revision"`
		Grants   map[string][]string `json:"grants"`
	}
	if err = decode(w, r, &in); err != nil {
		return nil, err
	}
	var result matrix
	err = s.db.RunInTx(r.Context(), nil, func(ctx context.Context, tx bun.Tx) error {
		var rev int64
		if err := tx.NewRaw("SELECT revision FROM cinema_access_state WHERE id=1 FOR UPDATE").Scan(ctx, &rev); err != nil {
			return err
		}
		if err := needed(ctx, tx, uid, "permission_manage"); err != nil {
			return err
		}
		if rev != in.Revision {
			return fail(409, "Một quản trị viên khác vừa cập nhật. Hãy tải lại trước khi lưu.")
		}
		old, err := readMatrix(ctx, tx)
		if err != nil {
			return err
		}
		if err = validateGrants(old.Rules, in.Grants); err != nil {
			return err
		}
		changed := false
		for _, role := range operators {
			codes := in.Grants[role]
			if slices.Equal(codes, old.Grants[role]) {
				continue
			}
			changed = true
			raw, _ := json.Marshal(codes)
			// Preserve unrelated profile and customer permissions and existing grant IDs.
			if _, err = tx.ExecContext(ctx, `DELETE FROM role_permissions x USING roles r,permissions p,cinema_access_rules c
    WHERE r.id=x.role_id AND p.id=x.permission_id AND c.code=p.code AND r.name=?
    AND p.code NOT IN (SELECT jsonb_array_elements_text(?::jsonb))`, role, string(raw)); err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, `INSERT INTO role_permissions(id,role_id,permission_id)
    SELECT gen_random_uuid()::text,r.id,p.id FROM roles r CROSS JOIN permissions p
    WHERE r.name=? AND p.code IN(SELECT jsonb_array_elements_text(?::jsonb))
    AND NOT EXISTS(SELECT 1 FROM role_permissions x WHERE x.role_id=r.id AND x.permission_id=p.id)`, role, string(raw)); err != nil {
				return err
			}
			if err = recordChange(ctx, tx, uid, role, "permissions", old.Grants[role], codes); err != nil {
				return err
			}
		}
		if changed {
			if _, err = tx.ExecContext(ctx, "UPDATE cinema_access_state SET revision=revision+1 WHERE id=1"); err != nil {
				return err
			}
		}
		result, err = readMatrix(ctx, tx)
		return err
	})
	return result, err
}
func (s *server) accessHistory(_ http.ResponseWriter, r *http.Request) (any, error) {
	var raw string
	err := s.db.NewRaw(`SELECT coalesce(json_agg(d),'[]')::text FROM (
 SELECT id,actor_name,action,subject,before_values,after_values,created_at FROM cinema_access_log ORDER BY id DESC LIMIT 200) d`).Scan(r.Context(), &raw)
	return json.RawMessage(raw), err
}

func (s *server) assignments(_ http.ResponseWriter, r *http.Request) (any, error) {
	var raw string
	err := s.db.NewRaw(`SELECT coalesce(json_agg(d),'[]')::text FROM (
 SELECT u.id,u.name,u.email,upper(u.status) AS status,r.name AS role,
 ARRAY(SELECT a.branch_id FROM staff_branch_assignments a WHERE a.user_id=u.id ORDER BY a.branch_id) AS branches
 FROM users u JOIN roles r ON r.id=u.role_id WHERE r.name IN('manager_staff','ticket_staff') ORDER BY r.name,u.name,u.id) d`).Scan(r.Context(), &raw)
	return json.RawMessage(raw), err
}

func (s *server) transfer(w http.ResponseWriter, r *http.Request) (any, error) {
	actor, err := s.userID(r)
	if err != nil {
		return nil, err
	}
	uid := r.PathValue("user")
	var in struct {
		Previous []string `json:"previous"`
		Branches []string `json:"branches"`
	}
	if err = decode(w, r, &in); err != nil {
		return nil, err
	}
	if !validID(uid) || in.Previous == nil || in.Branches == nil {
		return nil, fail(400, "Thiếu nhân viên hoặc phân công")
	}
	sort.Strings(in.Previous)
	sort.Strings(in.Branches)
	for i, id := range in.Branches {
		if !validID(id) || (i > 0 && in.Branches[i-1] == id) {
			return nil, fail(400, "Danh sách chi nhánh không hợp lệ")
		}
	}
	err = s.db.RunInTx(r.Context(), nil, func(ctx context.Context, tx bun.Tx) error {
		if err := needed(ctx, tx, actor, "staff_assign"); err != nil {
			return err
		}
		var person struct{ Name, Role, Status string }
		if err := tx.NewRaw(`SELECT u.name,r.name AS role,upper(u.status) AS status FROM users u JOIN roles r ON r.id=u.role_id
    WHERE u.id=? AND r.name IN ('ticket_staff','manager_staff') FOR UPDATE OF u`, uid).Scan(ctx, &person); err != nil {
			return err
		}
		if person.Role == "ticket_staff" && len(in.Branches) != 1 {
			return fail(400, "Nhân viên bán vé phải có đúng một chi nhánh")
		}
		previous := []string{}
		if err := tx.NewRaw("SELECT branch_id FROM staff_branch_assignments WHERE user_id=? ORDER BY branch_id", uid).Scan(ctx, &previous); err != nil {
			return err
		}
		if !slices.Equal(previous, in.Previous) {
			return fail(409, "Phân công đã thay đổi. Hãy tải lại danh sách.")
		}
		if slices.Equal(previous, in.Branches) {
			return nil
		}
		if person.Status != "ACTIVE" && !(person.Role == "ticket_staff" && len(previous) > 1 && slices.Contains(previous, in.Branches[0])) {
			return fail(409, "Tài khoản chưa hoạt động")
		}
		combined := append(slices.Clone(previous), in.Branches...)
		sort.Strings(combined)
		before, after := []string{}, []string{}
		for _, id := range slices.Compact(combined) {
			var code string
			if err := tx.NewRaw("SELECT code FROM cinema_branches WHERE id=? AND status IN('ACTIVE','DRAFT') FOR UPDATE", id).Scan(ctx, &code); err != nil {
				return err
			}
			if slices.Contains(previous, id) {
				before = append(before, code)
			}
			if slices.Contains(in.Branches, id) {
				after = append(after, code)
			}
		}
		for _, id := range previous {
			if !slices.Contains(in.Branches, id) {
				if _, err := tx.ExecContext(ctx, "DELETE FROM staff_branch_assignments WHERE user_id=? AND branch_id=?", uid, id); err != nil {
					return err
				}
			}
		}
		for _, id := range in.Branches {
			if slices.Contains(previous, id) {
				if person.Role == "ticket_staff" {
					if _, err := tx.ExecContext(ctx, "UPDATE staff_branch_assignments SET single_site=true WHERE user_id=? AND branch_id=?", uid, id); err != nil {
						return err
					}
				}
				continue
			}
			if _, err := tx.ExecContext(ctx, "INSERT INTO staff_branch_assignments(user_id,branch_id) VALUES(?,?)", uid, id); err != nil {
				return err
			}
		}
		return recordChange(ctx, tx, actor, person.Name+" · "+uid, "assignment", before, after)
	})
	return true, operationError(err)
}
func (s *server) registerAccess(m *http.ServeMux) {
	const base = "/api/v1/admin/cinemas/access"
	m.HandleFunc("GET "+base+"/me", s.wrap(false, s.accessMe))
	m.HandleFunc("GET "+base+"/policy", s.wrap(true, s.policy))
	m.HandleFunc("PUT "+base+"/policy", s.wrap(true, s.savePolicy))
	m.HandleFunc("GET "+base+"/history", s.wrap(true, s.accessHistory))
	m.HandleFunc("GET "+base+"/assignments", s.wrap(true, s.assignments))
	m.HandleFunc("PUT "+base+"/assignments/{user}", s.wrap(true, s.transfer))
}
