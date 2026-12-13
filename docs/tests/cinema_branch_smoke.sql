-- Run AFTER migration, in a test database. No persistent writes.
BEGIN;
DO $$
DECLARE legacy constant text := '00000000-0000-4000-8000-000000000001';
        draft constant text := '00000000-0000-4000-8000-000000000002';
        test_room text := '00000000-0000-4000-8000-000000009999';
        n integer;
BEGIN
 IF (SELECT count(*) FROM cinema_branches WHERE status='ACTIVE') <> 1
   OR NOT EXISTS(SELECT 1 FROM cinema_branches WHERE id=legacy AND status='ACTIVE') THEN
  RAISE EXCEPTION 'Unexpected operating branch';
 END IF;
 IF EXISTS(SELECT 1 FROM rooms r LEFT JOIN cinema_room_branches m ON m.room_id=r.id
           WHERE m.branch_id IS DISTINCT FROM legacy) THEN
  RAISE EXCEPTION 'Room not mapped to legacy branch';
 END IF;
 IF (SELECT count(*) FROM cinema_branches WHERE code IN ('HQ001','HQ002','HQ003','HQ004')) <> 4 THEN
  RAISE EXCEPTION 'Expected four initial branch records';
 END IF;
 BEGIN
  UPDATE cinema_branches SET status='ACTIVE' WHERE id=draft;
  RAISE EXCEPTION 'Phase gate failed';
 EXCEPTION WHEN check_violation THEN NULL;
 END;
 SELECT coalesce(max(room_number),0)+1 INTO n FROM rooms;
 INSERT INTO rooms(id,room_number,room_type,capacity,status,created_at)
 VALUES(test_room,n,'STANDARD',150,'ACTIVE',now());
 IF NOT EXISTS(SELECT 1 FROM cinema_room_branches WHERE room_id=test_room AND branch_id=legacy) THEN
  RAISE EXCEPTION 'Room mapping trigger failed';
 END IF;
 BEGIN
  UPDATE cinema_room_branches SET branch_id=draft WHERE room_id=test_room;
  RAISE EXCEPTION 'Room scope phase gate failed';
 EXCEPTION WHEN check_violation THEN NULL;
 END;
END;
$$;
ROLLBACK;
