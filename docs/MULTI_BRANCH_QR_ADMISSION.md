# Phase 8C — QR ticket admission

## Scope and policy
Existing ticket export page adds a QR admission panel for ticket_issue staff. It uses the explicit selected ACTIVE branch, current account permission and assignment checks, and the immutable cinema_booking_branches snapshot. Admin bypasses assignment, not branch or admission rules. A scan only fills the input; staff must click Xác nhận vào rạp. USB scanners (keyboard wedge), pasted/typed ticket UUID and camera QR are supported. QR uses existing raw ticket UUID; food pickup UUID is not a ticket. Native BarcodeDetector + getUserMedia require a supporting browser and secure context (HTTPS or localhost); manual/USB remains available, no new NPM dependency. Source is operator-reported, not cryptographic evidence.

Default admission window: [showtime.start_time - 30 minutes, showtime.end_time). Server uses DB clock after locks; SCHEDULED or ONGOING, active room, available seat, confirmed booking, exact completed payment and UNUSED required. This policy is configurable in code and is a project decision, not a universal cinema standard. Existing manual soát vé uses exactly the same rules, no bypass. Historical tickets remain searchable/printable; cannot check in outside window. Existing USED tickets remain USED, no fabricated historical audit.

PATCH /api/v1/tickets/{id}/mark-used?branch_id=...&source=MANUAL|SCANNER|QR_CAMERA (default MANUAL). Response includes data.outcome, branch_id, checked_at; in-scope ticket metadata when found. ACCEPTED 200; NOT_FOUND 404 without foreign ticket metadata; ALREADY_USED, UNPAID, SHOWTIME_CLOSED, TOO_EARLY, TOO_LATE, INVALID_TICKET 409. Invalid input 400; missing authorization 401/403. No separate client clock authority. A successful state update and audit insert commit together; DB failure rolls back both. Authorized well-formed rejected attempts also commit an audit record. Unauthenticated, forbidden, malformed or DB-failed requests are not audit rows. Unknown/wrong-branch codes record NOT_FOUND with null ticket_id; do not disclose foreign ticket IDs. Existing successful admission audit is unique by ticket_id. The audit is an operational database log, not an immutable external security ledger.

## Migration
New table cinema_ticket_admission_logs: id, branch_id, actor_id, nullable ticket_id, source, outcome, checked_at. No existing tables or ticket statuses are rewritten. Registered in normal up and drop paths; targeted command ticket-admission only applies this additive migration. Do not use reset, down or upseed for this rollout.

## Deploy from a working Phase 8B dev installation
```powershell
git status
git pull --ff-only origin feature/multi-branch-cinema
git log -1 --oneline
docker compose --parallel 1 --progress plain build migrate booking-service frontend
```
Stop if build fails. Finish pending checkout/test scans first. Optional DB backup (do not pipe binary pg_dump through PowerShell):
```powershell
docker compose exec -T postgres pg_dump -U postgres -d cinema_app -Fc -f /tmp/pre_admission.dump
docker compose cp postgres:/tmp/pre_admission.dump ./pre_admission.dump
```
```powershell
docker compose stop api-gateway
docker compose run --rm --no-deps migrate ticket-admission
```
Continue only if migration exits successfully.
```powershell
docker compose up -d --no-deps --no-build --force-recreate booking-service frontend
docker compose start api-gateway
docker compose restart nginx
docker compose ps -a
```
No need to rebuild cinema-service, concession-service or API Gateway if Phase 8B already deployed.

## Acceptance
- Admin/Ticket Staff assigned HQ001: Export ticket page shows admission panel, other DRAFT branches not selectable. No ticket_issue => no panel; direct mutation is rejected.
- A paid UNUSED future ticket more than 30 minutes away: TOO_EARLY, remains UNUSED. Create a test showtime through the normal admin interface if needed. Never change historic showtime or ticket status merely to pass a test.
- Use an actual test paid UNUSED ticket within admission window. Scan/paste UUID, select source, click confirm: ACCEPTED, USED. Repeat: ALREADY_USED, no second acceptance.
- Same ticket on two browser sessions: submit simultaneously, one success only. Use a new test ticket. Actual two-session concurrency still needs to be verified.
- Wrong/unknown ticket UUID or food pickup UUID: NOT_FOUND in authorized branch. DRAFT branch or removed staff assignment: forbidden; no access. After end or cancelled showtime: rejected. Camera requires supported device/browser; USB/manual always available. No real money required (dev CASH).
- Reprint, search, receipt and POS remain functional; reprint does not admit or generate a ticket.
```powershell
docker compose exec -T postgres psql -U postgres -d cinema_app -P pager=off -c "SELECT c.code,l.ticket_id,l.source,l.outcome,l.checked_at AT TIME ZONE 'Asia/Ho_Chi_Minh' AS checked_vn FROM cinema_ticket_admission_logs l JOIN cinema_branches c ON c.id=l.branch_id ORDER BY l.id DESC LIMIT 15;"
docker compose exec -T postgres psql -U postgres -d cinema_app -P pager=off -c "SELECT ticket_id,count(*) FROM cinema_ticket_admission_logs WHERE outcome='ACCEPTED' GROUP BY ticket_id HAVING count(*)>1;"
docker compose exec -T postgres psql -U postgres -d cinema_app -P pager=off -c "SELECT code,status FROM cinema_branches ORDER BY code;"
```
Expected no duplicate accepted rows, HQ001 ACTIVE and others DRAFT. Unit tests run in Booking Service build, including policy boundary tests. Opt-in DB integration uses BOOKING_TEST_DSN with disposable migrated seeded DB, not run by default. ChatGPT has not run local Docker or camera tests.

Next: Phase 8D operational administration/activation gate and two-active-branch acceptance. Branch-aware concession fulfillment UI remains a prerequisite for activation.
