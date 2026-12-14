-- Development DB only. This script never commits its fixtures.
BEGIN;
DO $phase6b$
DECLARE
 legacy text := '00000000-0000-4000-8000-000000000001';
 bid text := 'phase6b-smoke-'||txid_current()::text;
 rid text := bid||'-room';
 sid text := bid||'-seat';
 tid text := bid||'-showtime';
 mid text;
 rn int;
 duration_min int;
 start_at timestamptz := date_trunc('minute',now())+interval '1 day';
 legacy_rooms bigint; legacy_seats bigint; legacy_showtimes bigint; booking_count bigint;
 first_done timestamptz;
BEGIN
 SELECT count(*) INTO legacy_rooms FROM rooms WHERE branch_id=legacy;
 SELECT count(*) INTO legacy_seats FROM seats s JOIN rooms r ON r.id=s.room_id WHERE r.branch_id=legacy;
 SELECT count(*) INTO legacy_showtimes FROM showtimes s JOIN rooms r ON r.id=s.room_id WHERE r.branch_id=legacy;
 SELECT count(*) INTO booking_count FROM bookings;
 SELECT room_number INTO rn FROM rooms WHERE branch_id=legacy ORDER BY room_number LIMIT 1;
 SELECT id,duration INTO mid,duration_min FROM movies
 WHERE status IN ('SHOWING','UPCOMING') AND duration BETWEEN 1 AND 600 LIMIT 1;
 IF mid IS NULL OR rn IS NULL THEN RAISE EXCEPTION 'Seeded HQ001 room and valid movie required'; END IF;
 INSERT INTO cinema_branches(id,code,name,status)
 VALUES(bid,'T6B_'||txid_current()::text,'Phase 6B test','DRAFT');
 INSERT INTO cinema_setup_rooms(id,branch_id,room_number,room_type,capacity)
 VALUES(rid,bid,rn,'STANDARD',1);
 INSERT INTO cinema_setup_seats(id,branch_id,room_id,row_number,seat_number,seat_type,status)
 VALUES(sid,bid,rid,'A','1','REGULAR','AVAILABLE');
 BEGIN
  PERFORM cinema_promote_prepared_branch(bid,'smoke');
  RAISE EXCEPTION 'Unprepared branch allowed';
 EXCEPTION WHEN check_violation THEN RAISE NOTICE 'PASS: preparation required';
 END;
 INSERT INTO cinema_branch_preparations(branch_id,prepared_by) VALUES(bid,'smoke');
 BEGIN
  PERFORM cinema_promote_prepared_branch(bid,'smoke');
  RAISE EXCEPTION 'Branch without schedule allowed';
 EXCEPTION WHEN check_violation THEN RAISE NOTICE 'PASS: current readiness required';
 END;
 IF EXISTS(SELECT 1 FROM rooms WHERE branch_id=bid) OR EXISTS(SELECT 1 FROM cinema_branch_promotions WHERE branch_id=bid)
 THEN RAISE EXCEPTION 'Failed promotion left data'; END IF;
 DELETE FROM cinema_branch_preparations WHERE branch_id=bid;
 INSERT INTO cinema_setup_showtimes(id,branch_id,room_id,movie_id,start_time,end_time,format,base_price)
 VALUES(tid,bid,rid,mid,start_at,start_at+duration_min*interval '1 minute','2D',65000);
 INSERT INTO cinema_branch_preparations(branch_id,prepared_by) VALUES(bid,'smoke');
 PERFORM cinema_promote_prepared_branch(bid,'smoke');
 SELECT completed_at INTO STRICT first_done FROM cinema_branch_promotions WHERE branch_id=bid;
 IF first_done IS NULL OR NOT EXISTS(SELECT 1 FROM cinema_branch_promotions WHERE branch_id=bid AND room_count=1 AND seat_count=1 AND showtime_count=1)
 THEN RAISE EXCEPTION 'Incomplete promotion manifest'; END IF;
 PERFORM cinema_promote_prepared_branch(bid,'smoke-repeat');
 IF NOT EXISTS(SELECT 1 FROM cinema_branch_promotions WHERE branch_id=bid AND completed_at=first_done AND promoted_by='smoke')
 THEN RAISE EXCEPTION 'Repeat promotion changed manifest'; END IF;
 IF NOT EXISTS(SELECT 1 FROM rooms WHERE id=rid AND branch_id=bid AND room_number=rn AND status='INACTIVE')
 OR NOT EXISTS(SELECT 1 FROM cinema_room_branches WHERE room_id=rid AND branch_id=bid)
 OR NOT EXISTS(SELECT 1 FROM seats WHERE id=sid AND room_id=rid AND status='AVAILABLE')
 OR NOT EXISTS(SELECT 1 FROM showtimes WHERE id=tid AND room_id=rid AND movie_id=mid AND status='PREPARED' AND start_time=start_at AND base_price=65000)
 OR (SELECT count(*) FROM cinema_branch_rooms WHERE id=rid AND source='PROMOTED')<>1
 OR (SELECT count(*) FROM cinema_branch_rooms WHERE id=rid)<>1
 OR (SELECT count(*) FROM cinema_branch_seats WHERE id=sid AND source='PROMOTED')<>1
 OR (SELECT count(*) FROM cinema_branch_seats WHERE id=sid)<>1
 OR (SELECT count(*) FROM cinema_branch_showtimes WHERE id=tid AND source='PROMOTED')<>1
 OR (SELECT count(*) FROM cinema_branch_showtimes WHERE id=tid)<>1
 THEN RAISE EXCEPTION 'Physical IDs, state or unified views mismatch'; END IF;
 RAISE NOTICE 'PASS: physical promotion, original IDs, branch-local number and idempotency';
 BEGIN
  DELETE FROM cinema_branch_promotions WHERE branch_id=bid;
  RAISE EXCEPTION 'Promotion manifest deleted';
 EXCEPTION WHEN check_violation THEN RAISE NOTICE 'PASS: promotion manifest immutable';
 END;
 -- Confirm that normal HQ001 asset creation and room cascade still work.
 INSERT INTO rooms(id,room_number,room_type,capacity,status)
 VALUES(bid||'-legacy-room',(SELECT max(room_number)+1 FROM rooms WHERE branch_id=legacy),'STANDARD',1,'ACTIVE');
 INSERT INTO seats(id,room_id,row_number,seat_number,seat_type,status)
 VALUES(bid||'-legacy-seat',bid||'-legacy-room','A','1','REGULAR','AVAILABLE');
 IF NOT EXISTS(SELECT 1 FROM cinema_room_branches WHERE room_id=bid||'-legacy-room' AND branch_id=legacy)
 THEN RAISE EXCEPTION 'Legacy mapping default lost'; END IF;
 DELETE FROM rooms WHERE id=bid||'-legacy-room';
 IF EXISTS(SELECT 1 FROM seats WHERE id=bid||'-legacy-seat') OR EXISTS(SELECT 1 FROM cinema_room_branches WHERE room_id=bid||'-legacy-room')
 THEN RAISE EXCEPTION 'Legacy cascade broken'; END IF;
 RAISE NOTICE 'PASS: legacy room creation and cascade remain valid';
 BEGIN
  INSERT INTO rooms(id,room_number,room_type,capacity,status) VALUES(bid||'-duplicate',rn,'STANDARD',1,'ACTIVE');
  RAISE EXCEPTION 'Duplicate HQ001 room number allowed';
 EXCEPTION WHEN unique_violation THEN RAISE NOTICE 'PASS: same-branch room number uniqueness';
 END;
 BEGIN
  UPDATE rooms SET status='ACTIVE' WHERE id=rid;
  RAISE EXCEPTION 'Promoted room activated';
 EXCEPTION WHEN check_violation THEN RAISE NOTICE 'PASS: promoted room frozen';
 END;
 BEGIN
  UPDATE showtimes SET status='SCHEDULED' WHERE id=tid;
  RAISE EXCEPTION 'Promoted showtime opened';
 EXCEPTION WHEN check_violation THEN RAISE NOTICE 'PASS: promoted showtime frozen';
 END;
 BEGIN
  UPDATE seats SET row_number='Z' WHERE id=sid;
  RAISE EXCEPTION 'Promoted seat layout changed';
 EXCEPTION WHEN check_violation THEN RAISE NOTICE 'PASS: promoted seat layout protected';
 END;
 BEGIN
  DELETE FROM cinema_room_branches WHERE room_id=rid;
  RAISE EXCEPTION 'Room attribution removed';
 EXCEPTION WHEN check_violation THEN RAISE NOTICE 'PASS: room mapping immutable';
 END;
 BEGIN
  DELETE FROM cinema_branch_preparations WHERE branch_id=bid;
  RAISE EXCEPTION 'Promoted workspace reopened';
 EXCEPTION WHEN check_violation THEN RAISE NOTICE 'PASS: promoted seal protected';
 END;
 BEGIN
  UPDATE cinema_branches SET status='ACTIVE' WHERE id=bid;
  RAISE EXCEPTION 'Draft branch activation allowed';
 EXCEPTION WHEN check_violation THEN RAISE NOTICE 'PASS: activation gate intact';
 END;
 IF EXISTS(SELECT 1 FROM cinema_branch_showtimes st JOIN cinema_branches b ON b.id=st.branch_id
   WHERE st.id=tid AND b.status='ACTIVE' AND st.source='LIVE' AND st.status='SCHEDULED')
 OR (SELECT count(*) FROM rooms WHERE branch_id=legacy)<>legacy_rooms
 OR (SELECT count(*) FROM seats s JOIN rooms r ON r.id=s.room_id WHERE r.branch_id=legacy)<>legacy_seats
 OR (SELECT count(*) FROM showtimes s JOIN rooms r ON r.id=s.room_id WHERE r.branch_id=legacy)<>legacy_showtimes
 OR (SELECT count(*) FROM bookings)<>booking_count
 THEN RAISE EXCEPTION 'Legacy data changed or sale leak'; END IF;
 RAISE NOTICE 'PASS: HQ001 and booking records preserved; promoted data not sellable';
END; $phase6b$;
ROLLBACK;
