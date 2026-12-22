# Phase 8B — Branch-aware ticket lookup and printing

## Scope
The existing ticket export page now selects an ACTIVE working cinema from an authenticated list. Admin may choose any ACTIVE branch; manager_staff and ticket_staff need explicit assignment (including HQ001) plus ticket_view or ticket_issue. ticket_view alone is read-only; issuing/printing and manual check-in require ticket_issue. No roles, permissions, assignments, database schema or activation status are changed. This version includes Phase 8A; deploy the matching frontend and all three modified backend services together.

The selected branch is an explicit scope constraint, not trusted ownership. Ticket and print queries use cinema_booking_branches and physical showtime/room relations. Lookup by ticket ID returns the confirmed booking's ticket group, not an unrelated booking. Cross-branch IDs return no data in an authorized active scope; unauthorized/inactive scope is rejected. Historical confirmed tickets remain searchable; the showtime dropdown contains sold showtimes, including past ones, 30 per page. Ticket search caps a single result at 1000 and rejects larger result sets rather than silently truncating. No customer identity is returned by this ticket endpoint.

## APIs
- GET /api/v1/admin/cinemas/tickets/branches — authorized ACTIVE branches, can_issue flag.
- GET /api/v1/admin/cinemas/tickets/{branch}/showtimes?page=1 — sold showtimes in the branch.
- GET /api/v1/tickets/search?branch_id=...&booking_id=... (or ticket_id or showtime_id; exactly one).
- PATCH /api/v1/tickets/{id}/mark-used?branch_id=... — existing manual check-in, now scoped to branch, ticket_issue, confirmed booking, exact completed payment and UNUSED. Concurrent/repeated attempts cannot both update. A full QR camera workflow, admission window and validation audit are still Phase 8C.
- POST /api/v1/admin/concessions/bookings/batch?branch_id=...
- GET /api/v1/admin/concessions/bookings/{id}?branch_id=...
- POST /api/v1/admin/concessions/print-log?branch_id=...
- POST /api/v1/admin/concessions/lookup?branch_id=... — existing scoped pickup lookup; the ticket page sends explicit branch. Legacy HQ001 fulfillment page can still use its existing default until branch fulfillment UI is upgraded.

The ticket and print summary/log contracts now require explicit branch; no implicit HQ001 fallback in these endpoints. No JWT: 401; missing/malformed input: 400; missing rights/assignment: 403; other-branch ticket lookup within permitted scope: empty list (or 404 for individual mutation/print booking); repeated manual check-in or invalid payment/order state: 409. Cinema ticket showtime API returns 404 for an assigned DRAFT branch. Admin is still blocked from DRAFT operations.

## Printing
The print summary returns branch_id/code/name/address. Both thermal and A4 templates show actual cinema identity. A print request checks live role/permission/assignment and the immutable booking snapshot inside a transaction; booking must be CONFIRMED and payment COMPLETED with exact amount. Ticket IDs must belong to that booking. Food slip requires a positive claimable concession order and pickup code. Each print request is logged as before, no ticket or pickup code regenerated, no inventory change, no check-in and no handover. A print log records a request, not proof a physical printer produced paper. Reprints preserve codes. UI read-only permission is enforced on server print endpoint, not a mechanism to prevent copying information already shown on screen.

## Local rollout (development)
Finish pending test orders before replacing containers. No migration.
```powershell
git status
git pull --ff-only origin feature/multi-branch-cinema
git log -1 --oneline
docker compose --parallel 1 --progress plain build cinema-service booking-service concession-service frontend
```
Do not recreate on build error.
```powershell
docker compose stop api-gateway
docker compose up -d --no-deps --no-build --force-recreate cinema-service booking-service concession-service frontend
docker compose start api-gateway
docker compose restart nginx
docker compose ps -a
```
The three backend Dockerfiles run unit tests. DB integration tests are opt-in on disposable seeded DB; they are not run by default and have not been executed in ChatGPT.

## Acceptance tests
1. curl.exe -i "http://localhost:8000/api/v1/admin/cinemas/tickets/branches" => 401.
2. Admin: open Xuất vé, HQ001 selected automatically if sole ACTIVE branch. No HQ002/3/4. Search latest confirmed HQ001 booking ID, a ticket ID, and a sold showtime. All returned tickets must have branch_code HQ001; history works even after showtime ended.
3. POS: sell two seats and optional Pepsi M with test CASH; success page opens ticket export with branch_id and bookingId. Verify totals, tickets, payment and selected branch. Inspect preview and print A4 or 80mm to a local PDF; both movie and food slips show correct cinema. Reprint same tickets; IDs unchanged. Do not make real transfers.
4. Assigned test ticket_staff: search and print. Unassigned account: no eligible branch and direct request 403. Restore test assignments after testing. For direct GET checks, use browser DevTools Network with existing login; never paste or share bearer tokens.
5. Admin: change branch parameter in a copy of GET request to HQ002 DRAFT, request must be rejected. Omit branch => 400. Use known valid HQ001 ticket ID with wrong branch; no data is returned. Check customer role cannot access staff endpoint.
6. View-only account with ticket_view but not ticket_issue: view permitted with assignment, print/mark denied. Do not edit production role permissions just for this test; use opt-in disposable DB fixture or dedicated test environment.
7. Manual check-in: on a dedicated test ticket, mark USED once, repeat should return 409; no new ticket. This is not a complete QR admission policy yet.
8. Print log counts increase, ticket count does not. Inspect SQL:
```powershell
docker compose exec -T postgres psql -U postgres -d cinema_app -P pager=off -c "SELECT c.code,l.booking_id,l.print_type,l.created_at,l.actor_id FROM concession_print_logs l JOIN cinema_booking_branches x ON x.booking_id=l.booking_id JOIN cinema_branches c ON c.id=x.branch_id ORDER BY l.created_at DESC LIMIT 10;"
docker compose exec -T postgres psql -U postgres -d cinema_app -P pager=off -c "SELECT code,status FROM cinema_branches ORDER BY code;"
```
9. Verify customer booking and existing HQ001 food fulfillment still work.

## Next
Complete Phase 8C QR validation and admission rules (including audit and concurrent scanner tests), then Phase 8D operational management, safe activation and full two-branch acceptance before any new branch opens. Analytics and chatbot scope follow. Ticket printing has no separate printer service or new schema.

## Phase 8C
[QR admission and audit policy](MULTI_BRANCH_QR_ADMISSION.md).
