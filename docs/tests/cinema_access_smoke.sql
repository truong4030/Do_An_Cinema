-- Phase 11. Local development database only. This entire check rolls back.
BEGIN;
DO $test$
DECLARE
 admin_uid text; clerk text:=gen_random_uuid()::text; manager text:=gen_random_uuid()::text;
 site_a text; site_b text; original_customer jsonb; admin_role text;
BEGIN
 SELECT u.id,r.id INTO STRICT admin_uid,admin_role FROM users u JOIN roles r ON r.id=u.role_id
 WHERE r.name='admin' AND upper(u.status)='ACTIVE' LIMIT 1;
 SELECT id INTO STRICT site_a FROM cinema_branches WHERE code='HQ001';
 SELECT id INTO STRICT site_b FROM cinema_branches WHERE code='HQ002';
 SELECT coalesce(jsonb_agg(x ORDER BY x.id),'[]') INTO original_customer FROM role_permissions x
 JOIN roles r ON r.id=x.role_id WHERE r.name='customer';
 IF (SELECT count(*) FROM cinema_access_rules)<>35 OR (SELECT count(DISTINCT section) FROM cinema_access_rules)<>6
 OR EXISTS(SELECT 1 FROM cinema_access_rules WHERE 'customer'=ANY(eligible) OR NOT defaults<@eligible)
 OR (SELECT array_agg(code ORDER BY code) FROM cinema_access_rules WHERE locked)
 IS DISTINCT FROM ARRAY['branch_activate','branch_manage','permission_manage','staff_assign']::text[]
 THEN RAISE EXCEPTION 'Unexpected Phase 11 catalog'; END IF;
 RAISE NOTICE 'PASS 35 permissions in 6 groups, 4 protected admin grants';

 DELETE FROM role_permissions WHERE role_id=admin_role AND permission_id IN
 (SELECT id FROM permissions WHERE code IN ('permission_manage','ticket_issue','ticket_reprint','report_export'));
 IF NOT cinema_can(admin_uid,'permission_manage') OR cinema_can(admin_uid,'ticket_issue')
 OR cinema_can(admin_uid,'ticket_reprint') OR cinema_can(admin_uid,'report_export')
 THEN RAISE EXCEPTION 'Incorrect effective admin grants'; END IF;
 RAISE NOTICE 'PASS admin cannot override revoked business grants';

 INSERT INTO users(id,name,email,password,status,role_id,created_at)
 SELECT v.uid,'Phase 11 test',v.uid||'@example.invalid','no-login','ACTIVE',r.id,now()
 FROM (VALUES (clerk,'ticket_staff'),(manager,'manager_staff')) AS v(uid,kind) JOIN roles r ON r.name=v.kind;
 IF cinema_can(clerk,'pos_sell') OR cinema_can(manager,'room_manage')
 THEN RAISE EXCEPTION 'Unassigned account has branch privileges'; END IF;
 INSERT INTO staff_branch_assignments(user_id,branch_id) VALUES (manager,site_a),(manager,site_b),(clerk,site_a);
 BEGIN
   INSERT INTO staff_branch_assignments(user_id,branch_id) VALUES(clerk,site_b);
   RAISE EXCEPTION 'Second assignment unexpectedly accepted';
 EXCEPTION WHEN check_violation OR unique_violation THEN NULL;
 END;
 IF (SELECT count(*) FROM cinema_staff_scope WHERE user_id=manager)<>2 OR
    (SELECT count(*) FROM cinema_staff_scope WHERE user_id=clerk)<>1 THEN RAISE EXCEPTION 'Unexpected branch count'; END IF;
 RAISE NOTICE 'PASS managers may cover two sites, ticket staff only one';
 DELETE FROM staff_branch_assignments WHERE user_id=clerk AND branch_id=site_a;
 INSERT INTO staff_branch_assignments(user_id,branch_id) VALUES(clerk,site_b);
 IF EXISTS (SELECT 1 FROM cinema_staff_scope WHERE user_id=clerk AND branch_id=site_a)
 OR NOT EXISTS (SELECT 1 FROM cinema_staff_scope WHERE user_id=clerk AND branch_id=site_b)
 THEN RAISE EXCEPTION 'Transfer did not remove the old scope'; END IF;
 IF original_customer IS DISTINCT FROM (SELECT coalesce(jsonb_agg(x ORDER BY x.id),'[]') FROM role_permissions x
 JOIN roles r ON r.id=x.role_id WHERE r.name='customer') THEN RAISE EXCEPTION 'Customer changed'; END IF;
 RAISE NOTICE 'PASS transfer removes old branch access, customer permissions unchanged';
END;
$test$;
ROLLBACK;
