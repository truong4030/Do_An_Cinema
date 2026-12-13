-- Development DB only. Every fixture is rolled back.
BEGIN;
DO $phase6$
DECLARE
 bid text := 'phase6-smoke-'||txid_current()::text;
 rid text := bid||'-room';
 sid text := bid||'-seat';
 tid text := bid||'-showtime';
 mid text;
 duration_min int;
 start_at timestamptz := date_trunc('minute',now())+interval '1 day';
 legacy_count bigint;
BEGIN
 SELECT count(*) INTO legacy_count FROM rooms;
 SELECT id,duration INTO mid,duration_min FROM movies
 WHERE status IN ('SHOWING','UPCOMING') AND duration BETWEEN 1 AND 600 LIMIT 1;
 IF mid IS NULL THEN RAISE EXCEPTION 'A valid movie fixture is required'; END IF;
 INSERT INTO cinema_branches(id,code,name,status)
 VALUES(bid,'T6_'||txid_current()::text,'Phase 6 test','DRAFT');
 INSERT INTO cinema_setup_rooms(id,branch_id,room_number,room_type,capacity)
 VALUES(rid,bid,1,'STANDARD',1);
 INSERT INTO cinema_setup_seats(id,branch_id,room_id,row_number,seat_number,seat_type,status)
 VALUES(sid,bid,rid,'A','1','REGULAR','AVAILABLE');
 INSERT INTO cinema_setup_showtimes(id,branch_id,room_id,movie_id,start_time,end_time,format,base_price)
 VALUES(tid,bid,rid,mid,start_at,start_at+duration_min*interval '1 minute','2D',65000);
 IF EXISTS(SELECT 1 FROM cinema_branch_rooms WHERE branch_id=bid)
 THEN RAISE EXCEPTION 'Unprepared data leaked'; END IF;
 INSERT INTO cinema_branch_preparations(branch_id,prepared_by) VALUES(bid,'smoke');
 IF NOT EXISTS(SELECT 1 FROM cinema_branch_rooms WHERE branch_id=bid AND id=rid AND room_number=1 AND source='PREPARED' AND status='INACTIVE')
 OR NOT EXISTS(SELECT 1 FROM cinema_branch_seats WHERE branch_id=bid AND id=sid AND room_id=rid AND source='PREPARED')
 OR NOT EXISTS(SELECT 1 FROM cinema_branch_showtimes WHERE branch_id=bid AND id=tid AND room_id=rid AND source='PREPARED')
 THEN RAISE EXCEPTION 'Prepared IDs or data missing'; END IF;
 BEGIN
  UPDATE cinema_setup_seats SET status='BLOCKED' WHERE id=sid;
  RAISE EXCEPTION 'Sealed seat update allowed';
 EXCEPTION WHEN check_violation THEN RAISE NOTICE 'PASS: sealed seat cannot be edited';
 END;
 BEGIN
  DELETE FROM cinema_setup_showtimes WHERE id=tid;
  RAISE EXCEPTION 'Sealed schedule deletion allowed';
 EXCEPTION WHEN check_violation THEN RAISE NOTICE 'PASS: sealed schedule cannot be deleted';
 END;
 BEGIN
  UPDATE cinema_branches SET status='ACTIVE' WHERE id=bid;
  RAISE EXCEPTION 'Draft branch activation allowed';
 EXCEPTION WHEN check_violation THEN RAISE NOTICE 'PASS: activation gate intact';
 END;
 IF EXISTS(SELECT 1 FROM cinema_branch_showtimes st JOIN cinema_branches b ON b.id=st.branch_id WHERE st.branch_id=bid AND b.status='ACTIVE' AND st.source='LIVE')
 OR EXISTS(SELECT 1 FROM showtimes WHERE id=tid)
 OR EXISTS(SELECT 1 FROM seats WHERE id=sid)
 OR (SELECT count(*) FROM rooms)<>legacy_count
 THEN RAISE EXCEPTION 'Prepared data leaked into sales'; END IF;
 DELETE FROM cinema_branch_preparations WHERE branch_id=bid;
 UPDATE cinema_setup_seats SET status='BLOCKED' WHERE id=sid;
 IF NOT EXISTS(SELECT 1 FROM cinema_setup_seats WHERE id=sid AND status='BLOCKED')
 OR EXISTS(SELECT 1 FROM cinema_branch_rooms WHERE branch_id=bid)
 THEN RAISE EXCEPTION 'Reopen did not restore editing'; END IF;
 RAISE NOTICE 'PASS: prepared IDs preserved, live data isolated, reopen works';
END; $phase6$;
ROLLBACK;
