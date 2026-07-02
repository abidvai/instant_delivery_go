# Instant Delivery — Go Backend

A production-ready instant delivery platform backend built with **Go**, featuring real-time order dispatch via WebSocket, OTP-based delivery verification, rider KYC management, configurable pricing, and SSLCommerz payment integration.

---

## Tech Stack

| Layer | Technology |
|---|---|
| Language | Go 1.22+ |
| Web Framework | Gin |
| ORM | GORM |
| Database | PostgreSQL + PostGIS |
| Cache / OTP | Redis |
| Auth | JWT (HS256) |
| Real-time | WebSocket (nhooyr.io/websocket) |
| Push Notifications | Firebase FCM |
| SMS (OTP) | Twilio |
| Payments | SSLCommerz |

---

## Quick Start

```bash
cp .env.example .env    # fill in DB, Redis, JWT_SECRET, Firebase, Twilio, SSLCommerz
go run cmd/api/main.go
```

Create first admin (only way — no public signup for admin):
```bash
go run tools/create_admin/main.go -name="Admin" -phone="+8801..." -password="..."
```

---

## API Reference

Full request/response documentation: **[docs/api.md](docs/api.md)**

Base URL: `http://localhost:8080`

All protected routes require: `Authorization: Bearer <access_token>`

All responses use this envelope:
```json
{ "status": "success|error", "message": "...", "data": { ... } }
```

**Route groups:**

| Group | Base path | Auth |
|---|---|---|
| Auth | `/api/user/auth` | public |
| User profile | `/api/user` | any role |
| Addresses | `/api/user/addresses` | any role |
| Notifications | `/api/user/notifications` | any role |
| Orders | `/api/orders` | customer / rider |
| Rider | `/api/rider` | rider |
| Admin | `/api/admin` | admin |
| Payments | `/api/orders/:id/pay`, `/api/payments/*` | customer / public (callbacks) |
| WebSocket | `/api/ws-ticket`, `/ws/connect` | any role / ticket |

---

## Delivery Flow

```
Customer signup → verify phone → login
  ↓
POST /api/orders  →  order created (price + distance calculated)
  ↓
Rider (verified, online) receives NEW_ORDER via WebSocket
  ↓
POST /api/orders/:id/claim  →  CLAIMED, rider gets pickup coords
  ↓
Rider travels to pickup location
  ↓
POST /api/rider/orders/:id/pickup  →  PICKED_UP
  ↓
POST /api/rider/orders/:id/generate-otp  →  OTP sent to customer (SMS)
  ↓
Customer shares OTP with rider
  ↓
POST /api/rider/orders/:id/verify-otp  →  DELIVERED
  ↓
POST /api/orders/:id/rate  →  customer rates rider
```

**Order statuses:** `OPEN` → `CLAIMED` → `PICKED_UP` → `DELIVERED` | `CANCELLED` | `EXPIRED`

---

## Admin-configurable Keys

| Key | Default | Description |
|---|---|---|
| `base_fare_bdt` | 40 | Base fare per order (BDT) |
| `per_km_rate_bdt` | 12 | Per km rate added to base fare (BDT) |
| `cancel_window_minutes` | 2 | Minutes after claim within which cancel is fee-free |
| `cancel_fee_bdt` | 20 | Cancellation fee after window expires (BDT) |
| `max_cancels_per_week` | 3 | Max fee-free cancellations per customer per week |
| `max_concurrent_orders` | 5 | Max simultaneous active orders per rider |
| `route_proximity_meters` | 500 | Batch route proximity threshold (meters) |

Update via `PUT /api/admin/configs/:key` with `{ "value": "..." }`.

---

## Tools

| Tool | Command | Purpose |
|---|---|---|
| Create admin | `go run tools/create_admin/main.go -name="..." -phone="..." -password="..."` | Only way to create admin accounts |
| Generate token | `go run tools/gen_token_role/main.go <role>` | Dev: generate JWT for any role |
| Check DB connection | `go run tools/check_conn/main.go` | Verify DB connectivity |
