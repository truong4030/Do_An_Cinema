# Voucher Service + Checkout (v1)

HQ Cinema adds the public voucher catalogue, personal wallet, checkout, admin management
and live voucher advice. This branch uses the existing shared PostgreSQL deployment:
the independent Go voucher-service owns the REST endpoints and updates the booking and
voucher reservation in **one SQL transaction**. It intentionally does not introduce a
cross-service gRPC/Saga transaction in this first version. The voucher service periodically
reconciles terminal payments/bookings (no release based on wall clock alone); the existing
outbox worker still confirms bookings and creates tickets.

## Run

- Keep the existing repository-root JWT_SECRET shared by auth-service, voucher-service,
  chatbot and payment-service. Never put actual secrets in Git.
- Back up the database before deployment. Run the existing **upseed** migration; this
  adds tables and columns and does not reset existing data.
- `docker compose up -d --build` (existing environment files still required).
- Sign in as an admin, open Manage promotions, create and activate a voucher.
  Admin can assign the voucher_manage permission to manager_staff via existing RBAC.
  Create a customer and claim a voucher on /vouchers.
- Choose seats and proceed to /booking/:bookingId/checkout, select a voucher or none,
  confirm, and pay. The five-minute holding period remains unchanged and is not reset.
- Discounted orders use VND/SePay only. Crypto stays available for non-discounted orders;
  a server-generated ETH quote and verified receiver/amount are prerequisites for
  adding discounted crypto payments. Do not use this demo for real funds without
  a security review of existing crypto payment verification.

## APIs

| Method | Path | Access |
|---|---|---|
| GET | /api/v1/vouchers | Public |
| GET | /api/v1/vouchers/me | Auth |
| POST | /api/v1/vouchers/:id/claim | Auth, one per customer |
| GET | /api/v1/bookings/:id/checkout | Booking owner |
| POST | /api/v1/bookings/:id/checkout | Booking owner |
| GET | /api/v1/admin/vouchers | Admin / authorized manager |
| POST | /api/v1/admin/vouchers | Admin / authorized manager |
| PATCH | /api/v1/admin/vouchers/:id/status | Admin / authorized manager |

Checkout POST body: `{"user_voucher_id":"..."}`; empty string means no voucher.
Once confirmed, the amount is immutable and subsequent calls return the confirmed booking.
New online bookings cannot create payment before checkout confirmation. Legacy and
box-office bookings preserve their existing flow. Original and discount amounts are retained.
Status transitions: reservation -> USED when payment COMPLETED; reservation -> RELEASED
only when booking is CANCELLED and no completed payment exists.

Chatbot recognizes voucher questions and calls the service live using the current auth
header. When the user is in checkout, the frontend sends the current booking id. Booking
ownership is checked by voucher-service. Private advice bypasses shared RAG cache and
persistent chat storage. Non-voucher queries retain the existing Gemini RAG path.

## Tests

- `cd voucher-service && go test -mod=mod ./...`
- Existing services: `go test ./...`; FE and chatbot: `npm ci && npm run build`.
- Integration smoke tests on a disposable database: create and activate promotional code;
  concurrently claim final available voucher; repeat same claim; check min amount, min seats,
  expiration and first-order rules; two bookings competing for one customer voucher;
  confirm checkout without voucher; reject tampered price and direct payment before checkout;
  simulate successful SePay webhook twice; cancel unpaid booking and verify reservation
  returns to wallet; check cross-account API and chatbot access denied.
- This first branch is a reviewable MVP, not production-ready. Admin can create/activate/
  deactivate and view counts; full editing of claimed campaigns, richer conditions, analytics,
  server-priced crypto quotes and full gRPC transport are future work.

## Verification for this branch

- Frontend production build and chatbot TypeScript build passed.
- Go test suites for voucher, booking, payment, gateway and migration compiled/passed
  using Go 1.24.3 (migration currently has no unit tests).
- A disposable PostgreSQL smoke test applied the voucher migration to a minimal
  cinema schema and exercised the HTTP endpoints: concurrent last-voucher claim,
  idempotent claim, cross-user booking denial, 60,000 VND order reduced to 48,000,
  repeated checkout, and reservation reconciliation after a simulated completed payment.
- Full Docker Compose deployment, real SePay callback and real blockchain payments
  were not exercised.
