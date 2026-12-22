# Phase 6B — Physical room, seat and showtime promotion

## Safety contract
Only HQ001 remains ACTIVE. New branches can be explicitly promoted by an administrator after Phase 6A preparation and current readiness checks; no activation endpoint. A prepared branch still uses DRAFT until a later sales cutover. Room status INACTIVE and showtime status PREPARED are deliberate, not cancelled schedules. Do not downgrade movie-service or restore an old migration binary after physical promotion: older unscoped repositories would see additional rows. Use the pre-phase database backup if a full coordinated rollback is required.

## Database
- rooms.branch_id has default HQ001, NOT NULL and FK to cinema_branches. Replace exact legacy uniqueness of room_number with unique index (branch_id,room_number), preserve room IDs. Keep cinema_room_branches as existing attribution API; composite FK validates equality with rooms.branch_id. Mapping cannot be changed or independently deleted.
- Existing HQ001 backfill is additive. Legacy trigger assigns actual branch_id (defaults HQ001). Only the old **room mapping** gate is removed; cinema_phase_one_gate still prohibits any other ACTIVE branch.
- cinema_promote_prepared_branch(branch_id,actor) locks branch and movie rows, validates DRAFT and seal, capacities, available seats, future schedule, movie status/duration, format, 15 minute buffer, no outstanding room plans. Inserts manifest, rooms, seats and showtimes in the same transaction, preserving IDs, attributes and prices. Conflicts abort the transaction. Manifest counts verified and completed_at written only on success. Repeated promotion does not create duplicates or change timestamp.
- cinema_branch_promotions immutable completed manifest. Original setup rows remain sealed read-only archive. Unified views suppress duplicate source rows: LIVE (HQ001), PREPARED (sealed setup), PROMOTED (actual tables but not activated).
- Triggers freeze new branch assets and block cross-branch moves, changes/deletes of the manifest and reopen after promotion. This also prevents cascading movie deletion from removing frozen promoted schedules. Shared movie metadata can still change: check readiness again before activation. No operational editing or reverse promotion yet.
- DB booking branch trigger and Booking Service scope guard from Phase 3 still require an ACTIVE branch. Public schedule API only returns LIVE, ACTIVE room and SCHEDULED future showtimes.

## API and services
- POST /api/v1/admin/cinemas/workspaces/{branch}/preparation/promote: admin only, DRAFT, confirmed preparation. GET preparation adds promoted, promoted_at, can_promote. POST preparation/reopen returns 409 after promotion.
- Workspace detail and seat reads switch to physical tables after promotion; existing membership and role checks apply. Admin registry shows actual rooms instead of duplicate archive. Frontend button Chuyển dữ liệu vận hành is explicit, confirms irreversible seal at this phase. No opening of sales.
- Movie-service legacy room/seat/showtime repositories (list, count, detail, bulk IDs, mutation locks/filters) explicitly limited to HQ001. gRPC seat pricing checks room membership. Old APIs remain HQ001-compatible; new branches are read through workspace with branch authorization, not legacy CRUD. Existing legacy staff RBAC and caches are not a complete multi-branch operational staff policy.
- Chatbot current live schedule query explicitly restricts HQ001 and ACTIVE rooms/branch. Analytics/worker gRPC readers use the legacy-scoped repositories. Broader branch-specific analytics, payments, staff operations and chatbot expansion remain later work.

## Deployment (local development)
Confirm Phase 6A deployed, worktree clean, no in-flight booking/payment. Build all five images before migration.
```powershell
git status
git pull --ff-only origin feature/multi-branch-cinema
git log -1 --oneline
docker compose --progress plain build cinema-service
docker compose --parallel 1 --progress plain build migrate movie-service chatbot frontend
```
If any build fails, stop. In maintenance window, stop the gateway to prevent new user traffic, and stop the old code that reads room rows. Do not remove containers or volumes.
```powershell
docker compose stop api-gateway movie-service cinema-service chatbot
docker compose exec -T postgres pg_dump -U postgres -d cinema_app -Fc -f /tmp/hq_before_live_promotion.dump
docker compose cp postgres:/tmp/hq_before_live_promotion.dump ../hq_before_live_promotion.dump
Get-Item ..\hq_before_live_promotion.dump
docker compose exec -T postgres pg_restore -l /tmp/hq_before_live_promotion.dump
docker compose up --no-deps --no-build --force-recreate --exit-code-from migrate migrate
Get-Content -Raw .\docs\tests\cinema_live_promotion_smoke.sql | docker compose exec -T postgres psql -U postgres -d cinema_app -v ON_ERROR_STOP=1
```
All commands must succeed; migration exits 0. Smoke test requires a seeded valid movie and HQ001 room. It creates only rolled-back fixtures; notices show preparation required, readiness, IDs, scoped number, idempotency, guard checks, legacy cascade, activation gate. If fails, stop; do not promote real branch or start incompatible services.
```powershell
docker compose up -d --no-deps --no-build --force-recreate movie-service cinema-service chatbot frontend
docker compose ps -a
docker compose start api-gateway
docker compose restart nginx
curl.exe -i http://localhost:8000/api/v1/cinemas/showtimes
curl.exe -i "http://localhost:8000/api/v1/cinemas/showtimes?branch_id=00000000-0000-4000-8000-000000000002"
```
Expected 200/404. Test HQ001 admin rooms, seats, showtimes, booking, checkout and existing ticket history. Before real promotion verify actual room/seat counts and HQ002 remains prepared. Then Admin > Không gian chi nhánh > HQ002 > Chuyển dữ liệu vận hành (only if readiness is valid). If old dates expired, reopen and revise *before* promotion. After promotion cannot reopen in this phase.
```powershell
docker compose exec -T postgres psql -U postgres -d cinema_app -P pager=off -c "SELECT b.code,b.status,p.room_count,p.seat_count,p.showtime_count,p.completed_at FROM cinema_branches b LEFT JOIN cinema_branch_promotions p ON p.branch_id=b.id ORDER BY b.code;"
docker compose exec -T postgres psql -U postgres -d cinema_app -P pager=off -c "SELECT b.code,r.room_number,r.room_type,r.capacity,r.status,r.source FROM cinema_branch_rooms r JOIN cinema_branches b ON b.id=r.branch_id ORDER BY b.code,r.room_number;"
docker compose exec -T postgres psql -U postgres -d cinema_app -P pager=off -c "SELECT b.code,count(DISTINCT r.id) AS rooms,count(s.id) AS seats FROM cinema_branches b LEFT JOIN rooms r ON r.branch_id=b.id LEFT JOIN seats s ON s.room_id=r.id GROUP BY b.code ORDER BY b.code;"
$st = (docker compose exec -T postgres psql -U postgres -d cinema_app -At -c "SELECT st.id FROM showtimes st JOIN rooms r ON r.id=st.room_id JOIN cinema_branches b ON b.id=r.branch_id WHERE b.code='HQ002' LIMIT 1;").Trim()
curl.exe -i "http://localhost:8000/api/v1/showtimes/$st"
```
Expected HQ002 remains DRAFT, 4 rooms and 580 seats if unchanged; status INACTIVE/PROMOTED, schedule PREPARED. Direct legacy GET by promoted showtime ID must return not found (404), not leak its data. Legacy room/seat/showtime lists and counts remain HQ001-only. Confirm HQ001 public flow, no new branch checkout. Test unauthorized manager and customer promotion denial. Keep archive and backup. Do not use manual UPDATE status.

## Verification scope
SQL smoke and opt-in TestPromotionWithDB (CINEMA_TEST_DSN points only to disposable migrated/seeded database) supplied. Cinema-service unit tests execute during its Docker build. A standalone Go 1.23.2 test of the 24 actual route patterns registered without conflicts; no full build, PostgreSQL migration, or Docker E2E performed in ChatGPT runtime. Actual deployment results and regression testing must be confirmed on the user's machine.

## Phase 7A
[Branch-aware booking and payment integrity](MULTI_BRANCH_BOOKING_PAYMENT.md).
