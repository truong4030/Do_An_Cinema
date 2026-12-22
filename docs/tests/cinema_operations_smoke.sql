-- Run after branch-operations. Temporary fixtures are rolled back.
BEGIN;
DO $smoke$
DECLARE
 actor text; cashier text; first_id text; second_id text; draft_id text; movie text; dur int; n int;
 rid text:=gen_random_uuid()::text; other text:=gen_random_uuid()::text;
 sid text:=gen_random_uuid()::text; tid text:=gen_random_uuid()::text;
 starts timestamptz:=date_trunc('minute',clock_timestamp())+interval '2 days';
BEGIN
 SELECT id INTO STRICT first_id FROM cinema_branches WHERE code='HQ001' AND status='ACTIVE';
 SELECT id INTO STRICT second_id FROM cinema_branches WHERE code='HQ002' AND status='ACTIVE';
 SELECT u.id INTO STRICT actor FROM users u JOIN roles r ON u.role_id=r.id WHERE r.name='admin' AND upper(u.status)='ACTIVE' LIMIT 1;
 SELECT u.id INTO STRICT cashier FROM users u JOIN roles r ON u.role_id=r.id WHERE r.name='ticket_staff' AND upper(u.status)='ACTIVE' LIMIT 1;
 SELECT id,duration INTO STRICT movie,dur FROM movies WHERE status IN ('SHOWING','UPCOMING') AND duration BETWEEN 1 AND 600 LIMIT 1;
 SELECT i INTO STRICT n FROM generate_series(1,9999) i WHERE NOT EXISTS(SELECT 1 FROM rooms WHERE room_number=i) LIMIT 1;
 BEGIN
  PERFORM cinema_begin_operations(second_id,cashier,'seat_manage');
  RAISE EXCEPTION 'Ticket staff was permitted';
 EXCEPTION WHEN insufficient_privilege THEN RAISE NOTICE 'PASS ticket staff denied'; END;
 SELECT id INTO draft_id FROM cinema_branches WHERE status='DRAFT' LIMIT 1;
 IF draft_id IS NOT NULL THEN
  BEGIN
   PERFORM cinema_begin_operations(draft_id,actor,'showtime_manage');
   RAISE EXCEPTION 'Draft was permitted';
  EXCEPTION WHEN insufficient_privilege THEN RAISE NOTICE 'PASS draft denied'; END;
 END IF;
 PERFORM cinema_begin_operations(first_id,actor,'seat_manage');
 INSERT INTO rooms(id,branch_id,room_number,room_type,capacity,status) VALUES(other,first_id,n,'STANDARD',1,'ACTIVE');
 PERFORM cinema_begin_operations(second_id,actor,'seat_manage');
 INSERT INTO rooms(id,branch_id,room_number,room_type,capacity,status) VALUES(rid,second_id,n,'STANDARD',1,'ACTIVE');
 IF NOT EXISTS(SELECT 1 FROM cinema_room_branches WHERE room_id=rid AND branch_id=second_id)
 THEN RAISE EXCEPTION 'Missing physical mapping'; END IF;
 BEGIN
  UPDATE rooms SET status='INACTIVE' WHERE id=other;
  RAISE EXCEPTION 'Cross-branch write succeeded';
 EXCEPTION WHEN insufficient_privilege THEN RAISE NOTICE 'PASS independent room numbers and branch scope'; END;
 INSERT INTO seats(id,room_id,row_number,seat_number,seat_type,status) VALUES(sid,rid,'A','01','REGULAR','AVAILABLE');
 UPDATE seats SET status='MAINTENANCE' WHERE id=sid;
 UPDATE seats SET status='AVAILABLE',seat_type='VIP' WHERE id=sid;
 PERFORM cinema_begin_operations(second_id,actor,'showtime_manage');
 BEGIN
  UPDATE seats SET status='BLOCKED' WHERE id=sid;
  RAISE EXCEPTION 'Wrong permission accepted';
 EXCEPTION WHEN insufficient_privilege THEN RAISE NOTICE 'PASS separate seat and schedule roles'; END;
 INSERT INTO showtimes(id,room_id,movie_id,start_time,end_time,format,base_price,status)
 VALUES(tid,rid,movie,starts,starts+dur*interval '1 minute','2D',60000,'SCHEDULED');
 UPDATE showtimes SET base_price=65000 WHERE id=tid;
 BEGIN
  INSERT INTO showtimes(id,room_id,movie_id,start_time,end_time,format,base_price,status)
  VALUES(gen_random_uuid()::text,rid,movie,starts+(dur+14)*interval '1 minute',starts+(2*dur+14)*interval '1 minute','2D',60000,'SCHEDULED');
  RAISE EXCEPTION 'Schedule without full buffer accepted';
 EXCEPTION WHEN check_violation THEN RAISE NOTICE 'PASS 15 minute buffer'; END;
 UPDATE showtimes SET status='CANCELED' WHERE id=tid;
 PERFORM cinema_begin_operations(second_id,actor,'seat_manage');
 BEGIN
  DELETE FROM rooms WHERE id=rid;
  RAISE EXCEPTION 'Schedule history lost';
 EXCEPTION WHEN check_violation THEN RAISE NOTICE 'PASS preserved history'; END;
END;
$smoke$;
ROLLBACK;
