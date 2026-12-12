# HQ Cinema – Concession MVP (draft)

Base: feature/voucher-checkout-ai @ c9d26bf. This branch is not production-ready until integration testing passes.

## Design
- Go/Bun/PostgreSQL REST concession service, internal port 8091, routed through gateway.
- Products represent sellable SKUs (size/flavor may be separate SKU). Combo is a standalone prepared SKU, not yet a bill of materials. Available stock is decremented when the cart is saved; canceled bookings release once; completed payments mark order paid. Inventory log records deltas.
- Online: seat selection -> existing checkout with concession picker -> save selection (empty means tickets only) -> voucher -> one payment. Original amount is ticket-only; concession amount is separate; existing vouchers discount ticket amount only. Total = tickets + concessions - ticket discount.
- POS: existing box-office page creates OFFLINE booking; picker before payment creation; manual cash/bank confirmation locks booking/payment and saves outbox in transaction.
- Five-minute booking lifetime remains. New POS bookings with concession order participate in expiry reconciliation; review in real compose. No concessions on crypto payments; online orders with food require VND.
- Pickup code is random UUID, visible after completed payment reconciliation; fulfillment transitions PAID -> PREPARING -> READY -> COLLECTED, conditional SQL update prevents duplicate handoff. Text code entry only (QR generation and camera scanner not implemented).
- Chatbot uses available SKUs via existing live context query, not duplicate manual combo catalog. Old positive-price combos imported inactive, zero stock; services remain in old catalog. Manager must verify and activate imported SKUs. No automatic voucher + food recommendation optimization in this MVP.
- Permission codes concession_manage and concession_fulfill seeded for admin; assign explicitly to manager_staff/ticket_staff through existing permission UI. ticket_issue remains necessary for POS cart.
- Revenue summary for paid concessions exists on management page. Global dashboard/revenue category split, standalone food-only sales, component stock, product variants table, refund flow and pickup QR/email are follow-up work.

## Local test (PowerShell)
From repository root, preserve local edits and back up PostgreSQL. Do not run down -v or reset.
```powershell
git status
git fetch origin
git switch feature/concession-service
git pull --ff-only origin feature/concession-service
docker compose --parallel 1 --progress plain build
docker compose up -d --no-build
docker compose ps -a
docker compose logs --tail=100 migrate concession-service api-gateway
curl.exe http://localhost:8000/api/v1/concessions/catalog
```
Migration is additive. Ensure migrate exit code 0. If branch already exists use switch; otherwise use git switch --track origin/feature/concession-service. Do not discard local changes to force a switch.
Use local test database and payment sandbox, not real money. Configure existing root JWT_SECRET and service envs as before.

## Acceptance checklist (not executed)
1. Admin: /admin/concessions. Create active COMBO 79000 stock 10, DRINK 25000 stock 5. Edit price; adjust stock. Grant manager and ticket staff the relevant permissions; re-login.
2. Online: seat total 60000, combo 79000, 30% ticket voucher -> payable 121000. Confirm only after saving food selection. Check persisted total and payment amount. Verify zero-food flow.
3. Concurrent customers: reserve last SKU, second request must fail. Re-save same cart, ensure no double subtraction. Remove item, ensure release. Expire booking and verify stock restored exactly once.
4. Unauthorized customer cannot read/write another booking; unprivileged staff cannot edit catalog or fulfill. No payment can be created using client price mismatch.
5. POS: ticket staff creates booking, saves food, creates payment, confirms CASH. Payment completion must issue ticket and mark food paid. Test duplicate confirmation and expired booking.
6. Staff: /admin/concession-orders. Mark PREPARING then READY. Customer sees code on success/history. Enter code to collect once; second attempt must fail.
7. Chatbot: ask for combo prices before/after edit, then when stock 0. Confirm no stale old combo entries.
8. Regression: old voucher checkout, no voucher, no food, historical bookings, worker events, notification, global analytics. Review total revenue semantics before presenting ticket-only metrics.

## Verification
Source reviewed and changes committed via GitHub. Full Go/React/TypeScript build, database integration and Docker Compose were not executed in this session because the runtime could not clone the repo (DNS/network unavailable). Unit test source added, not run. Treat PR as draft.
