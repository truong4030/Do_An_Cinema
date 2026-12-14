CREATE TABLE IF NOT EXISTS cinema_access_rules(
 code text PRIMARY KEY, label text NOT NULL, section int NOT NULL, position int NOT NULL,
 eligible text[] NOT NULL, defaults text[] NOT NULL, requires text[] NOT NULL, inherited text[] NOT NULL,
 locked boolean NOT NULL);
CREATE TABLE IF NOT EXISTS cinema_access_state(
 id int PRIMARY KEY CHECK(id=1), revision bigint NOT NULL DEFAULT 1, initialized boolean NOT NULL DEFAULT false);
INSERT INTO cinema_access_state(id) VALUES(1) ON CONFLICT DO NOTHING;
SELECT id FROM cinema_access_state WHERE id=1 FOR UPDATE;
CREATE TABLE IF NOT EXISTS cinema_access_log(
 id bigserial PRIMARY KEY, actor_id text NOT NULL, actor_name text NOT NULL, subject text NOT NULL,
 action text NOT NULL, before_values jsonb NOT NULL, after_values jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT clock_timestamp());
INSERT INTO cinema_access_rules VALUES
('permission_manage','Quản lý phân quyền',1,0,'{admin}','{admin}','{}','{}',true),
('branch_manage','Quản lý chi nhánh',1,1,'{admin}','{admin}','{}','{}',true),
('branch_activate','Kích hoạt chi nhánh',1,2,'{admin}','{admin}','{}','{}',true),
('staff_assign','Phân công và điều chuyển',1,3,'{admin}','{admin}','{}','{}',true),
('staff_manage','Quản lý tài khoản nhân viên',1,4,'{admin}','{admin}','{}','{}',false),
('dashboard_view','Truy cập bảng điều khiển',1,5,'{admin,manager_staff,ticket_staff}','{admin,manager_staff,ticket_staff}','{}','{profile_view}',false),
('movie_manage','Quản lý phim toàn hệ thống',2,6,'{admin,manager_staff}','{admin,manager_staff}','{}','{}',false),
('room_view','Xem phòng chiếu',2,7,'{admin,manager_staff}','{admin,manager_staff}','{}','{seat_manage,showtime_manage}',false),
('room_manage','Quản lý phòng và tạo sơ đồ',2,8,'{admin,manager_staff}','{admin,manager_staff}','{room_view}','{seat_manage}',false),
('seat_manage','Quản lý ghế ngồi',2,9,'{admin,manager_staff}','{admin,manager_staff}','{room_view}','{}',false),
('showtime_manage','Quản lý lịch chiếu',2,10,'{admin,manager_staff}','{admin,manager_staff}','{room_view}','{}',false),
('branch_setup','Thiết lập rạp nháp',2,11,'{admin,manager_staff}','{admin,manager_staff}','{}','{showtime_manage,seat_manage,concession_manage}',false),
('pos_sell','Bán vé tại quầy',3,12,'{admin,manager_staff,ticket_staff}','{admin,ticket_staff}','{payment_process,ticket_view}','{ticket_issue}',false),
('ticket_view','Tra cứu vé',3,13,'{admin,manager_staff,ticket_staff}','{admin,manager_staff,ticket_staff}','{}','{}',false),
('ticket_issue','Xuất và in vé lần đầu',3,14,'{admin,manager_staff,ticket_staff}','{admin,ticket_staff}','{ticket_view}','{}',false),
('ticket_reprint','In lại vé',3,15,'{admin,manager_staff,ticket_staff}','{admin,manager_staff,ticket_staff}','{ticket_view}','{ticket_issue}',false),
('ticket_admit','Soát vé QR và thủ công',3,16,'{admin,manager_staff,ticket_staff}','{admin,ticket_staff}','{ticket_view}','{ticket_issue}',false),
('payment_process','Xử lý thanh toán tại quầy',3,17,'{admin,manager_staff,ticket_staff}','{admin,ticket_staff}','{}','{}',false),
('booking_history','Xem lịch sử đặt vé',3,18,'{admin,manager_staff,ticket_staff}','{admin,manager_staff,ticket_staff}','{ticket_view}','{ticket_view}',false),
('concession_manage','Danh mục bỏng nước toàn hệ thống',4,19,'{admin}','{admin}','{}','{}',false),
('stock_price','Quản lý giá tại chi nhánh',4,20,'{admin,manager_staff}','{admin,manager_staff}','{}','{concession_manage}',false),
('stock_manage','Quản lý tồn kho',4,21,'{admin,manager_staff}','{admin,manager_staff}','{}','{concession_manage}',false),
('concession_sell','Bán bỏng nước kèm vé',4,22,'{admin,manager_staff,ticket_staff}','{admin,ticket_staff}','{pos_sell}','{ticket_issue}',false),
('concession_fulfill','Giao bỏng nước',4,23,'{admin,manager_staff,ticket_staff}','{admin,ticket_staff}','{}','{}',false),
('stock_history','Xem lịch sử xuất nhập kho',4,24,'{admin,manager_staff}','{admin,manager_staff}','{}','{concession_manage}',false),
('voucher_manage','Quản lý mã giảm giá',5,25,'{admin,manager_staff}','{admin,manager_staff}','{}','{}',false),
('news_manage','Quản lý tin tức toàn hệ thống',5,26,'{admin,manager_staff}','{admin,manager_staff}','{}','{}',false),
('chatbot_documents','Quản lý tài liệu Chatbot AI',5,27,'{admin,manager_staff}','{admin}','{}','{news_manage}',false),
('chatbot_catalog','Quản lý dịch vụ Chatbot AI',5,28,'{admin,manager_staff}','{admin}','{}','{news_manage}',false),
('report_view','Thống kê tổng quan',6,29,'{admin,manager_staff}','{admin,manager_staff}','{}','{}',false),
('report_ticket','Doanh thu vé',6,30,'{admin,manager_staff}','{admin,manager_staff}','{report_view}','{report_view}',false),
('report_food','Doanh thu bỏng nước',6,31,'{admin,manager_staff}','{admin,manager_staff}','{report_view}','{report_view}',false),
('report_movie','Thống kê phim và suất chiếu',6,32,'{admin,manager_staff}','{admin,manager_staff}','{report_ticket}','{report_view}',false),
('report_compare','So sánh các chi nhánh',6,33,'{admin,manager_staff}','{admin,manager_staff}','{report_view}','{report_view}',false),
('report_export','Xuất báo cáo Excel',6,34,'{admin,manager_staff}','{admin,manager_staff}','{report_view}','{report_view}',false)
ON CONFLICT(code) DO UPDATE SET label=excluded.label, section=excluded.section,position=excluded.position,
 eligible=excluded.eligible,defaults=excluded.defaults,requires=excluded.requires,inherited=excluded.inherited,locked=excluded.locked;
INSERT INTO permissions(id,code,name,description) SELECT gen_random_uuid()::text, code,label,label FROM cinema_access_rules
ON CONFLICT(code) DO NOTHING;

-- Only derive split permissions once. Never re-grant an administrator's
-- deliberately revoked business permission on a later upseed.
DO $backfill$
BEGIN
 IF (SELECT NOT initialized FROM cinema_access_state WHERE id=1) AND EXISTS(SELECT 1 FROM roles WHERE name='admin') THEN
  INSERT INTO role_permissions(id,role_id,permission_id)
  SELECT gen_random_uuid()::text,r.id,p.id FROM roles r CROSS JOIN cinema_access_rules c JOIN permissions p ON p.code=c.code
  WHERE r.name=ANY(c.eligible) AND (c.locked OR EXISTS(
    SELECT 1 FROM role_permissions x JOIN permissions old ON x.permission_id=old.id WHERE x.role_id=r.id AND old.code=ANY(c.inherited)))
   AND (c.code NOT IN ('pos_sell','concession_sell') OR EXISTS(
    SELECT 1 FROM role_permissions x JOIN permissions old ON x.permission_id=old.id WHERE x.role_id=r.id AND old.code='payment_process'))
   AND NOT EXISTS(SELECT 1 FROM role_permissions x WHERE x.role_id=r.id AND x.permission_id=p.id);
  -- A legacy ticket issuer could already read tickets.
  INSERT INTO role_permissions(id,role_id,permission_id)
  SELECT gen_random_uuid()::text,r.id,p.id FROM roles r JOIN permissions p ON p.code='ticket_view'
  WHERE r.name IN('admin','manager_staff','ticket_staff') AND EXISTS(
   SELECT 1 FROM role_permissions x JOIN permissions old ON x.permission_id=old.id WHERE x.role_id=r.id AND old.code='ticket_issue')
   AND NOT EXISTS(SELECT 1 FROM role_permissions x WHERE x.role_id=r.id AND x.permission_id=p.id);
  UPDATE cinema_access_state SET initialized=true WHERE id=1;
 END IF;
END; $backfill$;

-- Existing multi-assigned cashiers are preserved for an explicit resolution.
-- The partial index is the final concurrency guard for all new writes.
LOCK TABLE staff_branch_assignments IN SHARE ROW EXCLUSIVE MODE;
ALTER TABLE staff_branch_assignments ADD COLUMN IF NOT EXISTS single_site boolean NOT NULL DEFAULT false;
DROP TRIGGER IF EXISTS cinema_single_site ON staff_branch_assignments;
UPDATE staff_branch_assignments a SET single_site=true
 WHERE NOT a.single_site AND EXISTS(SELECT 1 FROM users u JOIN roles r ON u.role_id=r.id WHERE u.id=a.user_id AND r.name='ticket_staff')
 AND NOT EXISTS(SELECT 1 FROM staff_branch_assignments x WHERE x.user_id=a.user_id AND x.branch_id<>a.branch_id);
CREATE UNIQUE INDEX IF NOT EXISTS cinema_ticket_single_site ON staff_branch_assignments(user_id) WHERE single_site;
CREATE OR REPLACE FUNCTION cinema_scope_guard() RETURNS trigger LANGUAGE plpgsql AS $scope$
DECLARE kind text;
BEGIN
 IF TG_OP='UPDATE' AND NEW.user_id<>OLD.user_id THEN RAISE EXCEPTION 'Cannot move assignment between people' USING ERRCODE='23514'; END IF;
 SELECT r.name INTO STRICT kind FROM users u JOIN roles r ON u.role_id=r.id WHERE u.id=NEW.user_id FOR UPDATE OF u;
 IF kind NOT IN('ticket_staff','manager_staff') THEN RAISE EXCEPTION 'Not branch staff' USING ERRCODE='23514'; END IF;
 NEW.single_site:=(kind='ticket_staff');
 IF NEW.single_site AND EXISTS(SELECT 1 FROM staff_branch_assignments a WHERE a.user_id=NEW.user_id
   AND a.branch_id<>NEW.branch_id AND (TG_OP='INSERT' OR a.branch_id<>OLD.branch_id))
 THEN RAISE EXCEPTION 'Choose a single cinema' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END; $scope$;
CREATE TRIGGER cinema_single_site BEFORE INSERT OR UPDATE ON staff_branch_assignments FOR EACH ROW EXECUTE FUNCTION cinema_scope_guard();
CREATE OR REPLACE FUNCTION cinema_role_guard() RETURNS trigger LANGUAGE plpgsql AS $role$
DECLARE kind text;
BEGIN
 SELECT name INTO STRICT kind FROM roles WHERE id=NEW.role_id;
 IF kind='ticket_staff' AND (SELECT count(*) FROM staff_branch_assignments WHERE user_id=NEW.id)>1
 THEN RAISE EXCEPTION 'Select one assignment before changing role' USING ERRCODE='23514'; END IF;
 IF kind NOT IN ('manager_staff','ticket_staff') AND EXISTS(SELECT 1 FROM staff_branch_assignments WHERE user_id=NEW.id)
 THEN RAISE EXCEPTION 'Remove existing assignments before changing role' USING ERRCODE='23514'; END IF;
 UPDATE staff_branch_assignments SET single_site=(kind='ticket_staff') WHERE user_id=NEW.id;
 RETURN NEW;
END; $role$;
DROP TRIGGER IF EXISTS cinema_assignment_role ON users;
CREATE TRIGGER cinema_assignment_role AFTER UPDATE OF role_id ON users FOR EACH ROW WHEN(OLD.role_id IS DISTINCT FROM NEW.role_id) EXECUTE FUNCTION cinema_role_guard();

CREATE OR REPLACE VIEW cinema_staff_scope AS
 SELECT a.user_id,a.branch_id FROM staff_branch_assignments a
 WHERE EXISTS(SELECT 1 FROM users u JOIN roles r ON r.id=u.role_id WHERE u.id=a.user_id AND upper(u.status)='ACTIVE'
 AND (r.name='manager_staff' OR (r.name='ticket_staff' AND NOT EXISTS(
 SELECT 1 FROM staff_branch_assignments x WHERE x.user_id=a.user_id AND x.branch_id<>a.branch_id))));
CREATE OR REPLACE FUNCTION cinema_can(uid text, capability text) RETURNS boolean LANGUAGE sql STABLE AS $can$
 SELECT EXISTS(SELECT 1 FROM users u JOIN roles r ON r.id=u.role_id JOIN cinema_access_rules c ON r.name=ANY(c.eligible)
 WHERE u.id=uid AND upper(u.status)='ACTIVE' AND c.code=capability AND (c.locked OR EXISTS(
 SELECT 1 FROM role_permissions rp JOIN permissions p ON rp.permission_id=p.id WHERE rp.role_id=r.id AND p.code=c.code))
 AND (r.name='admin' OR EXISTS(SELECT 1 FROM cinema_staff_scope a WHERE a.user_id=u.id)));
$can$;
