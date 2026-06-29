# 🚀 Instant Delivery — Go Backend

A production-ready instant delivery platform backend built with **Go**, featuring real-time order dispatch via WebSocket, OTP-based delivery verification, rider management, and payment integration.

📊 See [docs/ACTIVITY_DIAGRAM.md](docs/ACTIVITY_DIAGRAM.md) for the full order lifecycle, A-Z, as a diagram.

---

## 🧱 Tech Stack

| Layer             | Technology                      |
| ----------------- | ------------------------------- |
| Language          | Go 1.26                         |
| Web Framework     | Gin                             |
| ORM               | GORM                            |
| Database          | PostgreSQL (pgx/v5)             |
| Cache / OTP / Cross-instance coordination | Redis (OTP storage, WS Pub/Sub fan-out, directed-offer state) |
| Auth              | JWT (golang-jwt/v5)             |
| Real-time         | WebSocket (nhooyr.io/websocket) |
| SMS (OTP)         | Twilio                          |
| Payment           | bKash                           |
| Config            | godotenv                        |

---

## 📁 Project Structure

```
instant_delivery_go/
├── cmd/
│   └── api/
│       └── main.go           # Entry point
├── config/
│   └── config.go             # Env config loader
├── internal/
│   ├── app/
│   │   └── app.go            # Dependency injection & route registration
│   ├── domain/               # Domain models (GORM structs)
│   │   ├── user.go           # User, Address, UserDocument
│   │   ├── rider.go          # Rider, Vehicle, RiderLocation
│   │   ├── order.go          # Order, OrderClaim, OrderEvent, Route, RouteStop
│   │   ├── payment.go        # Payment model
│   │   ├── promo.go          # Promo codes
│   │   └── chat.go           # Chat messages
│   ├── handler/              # HTTP handlers
│   │   ├── user/             # Auth & User handlers
│   │   ├── rider/            # Rider handlers
│   │   ├── order/            # Order handlers
│   │   └── admin/            # Admin handlers
│   ├── service/              # Business logic
│   ├── repository/           # Database queries
│   ├── routes/               # Route definitions
│   └── websocket/            # WebSocket hub
├── pkg/
│   ├── jwt/                  # JWT helpers
│   ├── middleware/           # Auth middleware
│   ├── otp/                  # OTP generation
│   ├── redis/                # Redis client
│   ├── sms/                  # Twilio SMS
│   ├── bkash/                # bKash payment
│   ├── geo/                  # Geolocation utilities
│   ├── logger/               # Logging
│   └── response/             # Standardized API responses
├── migrations/               # DB migration files
├── .env.example              # Environment variable template
├── .gitignore
└── go.mod
```

---

## 🔌 API Endpoints

### 🔐 Auth (Public)

| Method | Endpoint                      | Description                                                |
| ------ | ----------------------------- | ---------------------------------------------------------- |
| POST   | `/api/user/auth/signup`       | Register — creates unverified account & sends OTP to phone |
| POST   | `/api/user/auth/verify-phone` | Submit OTP → activates account & returns JWT tokens        |
| POST   | `/api/user/auth/login`        | Login & get JWT                                            |
| POST   | `/api/user/auth/refresh`      | Refresh access token                                       |
| POST   | `/api/user/auth/logout`       | Revoke a refresh token (blocklisted until it would've expired anyway) |

### 👤 User (Protected)

| Method | Endpoint       | Description              |
| ------ | -------------- | ------------------------ |
| GET    | `/api/user/me` | Get current user profile |
| PUT    | `/api/user/me` | Update profile           |

### 🛵 Rider (Protected)

| Method | Endpoint                                    | Description                                          |
| ------ | -------------------------------------------- | ----------------------------------------------------- |
| POST   | `/api/rider/apply-verification`             | Submit verification documents                        |
| GET    | `/api/rider/profile`                        | Get rider profile (status, rating, vehicle, wallet)   |
| PUT    | `/api/rider/profile`                        | Update online status and/or vehicle info              |
| PUT    | `/api/rider/location`                       | REST fallback to the WS `UPDATE_LOCATION` message — for clients that can't hold a live WS connection |
| GET    | `/api/rider/orders/history`                 | Rider's order history (filter by status, paginated)  |
| POST   | `/api/rider/orders/:order_id/pickup`        | Confirm parcel pickup                                 |
| POST   | `/api/rider/orders/:order_id/generate-otp`  | Generate delivery OTP                                 |
| POST   | `/api/rider/orders/:order_id/verify-otp`    | Verify delivery OTP                                   |
| POST   | `/api/rider/orders/:order_id/drop`          | Release a CLAIMED order back to the marketplace (only before pickup) |
| GET    | `/api/rider/route`                          | Get rider's active route (ordered PICKUP/DROP stops)  |
| PUT    | `/api/rider/route/stops/:stop_id/arrive`    | Manually mark a route stop as ARRIVED                 |

### 📦 Orders (Protected)

| Method | Endpoint                      | Description                                            |
| ------ | ----------------------------- | ------------------------------------------------------- |
| POST   | `/api/orders`                 | Create a new order                                     |
| POST   | `/api/orders/:order_id/claim` | Rider claims an order (also how a directly-offered batch order is accepted) |
| POST   | `/api/orders/:order_id/reject` | Rider declines a directly-offered batch order early (skips the offer timeout) |
| POST   | `/api/orders/:order_id/cancel` | Customer cancels their own OPEN order                 |
| GET    | `/api/orders/:order_id`       | Customer fetches a single order's live status          |
| GET    | `/api/orders/:order_id/rider-location` | Lightweight, pollable fallback to the WS `RIDER_LOCATION_UPDATE` feed — active orders only |
| GET    | `/api/orders/:order_id/events` | Full lifecycle event timeline for an order (owner customer or assigned rider) |
| POST   | `/api/orders/:order_id/rate`  | Customer rates the rider of a DELIVERED order          |
| GET    | `/api/orders/history`         | Customer's order history (filter by status, paginated) |

`GET /api/orders/history` and `GET /api/rider/orders/history` accept `?status=active|completed|<RAW_STATUS>&limit=10&offset=0`.

A rider can hold multiple active orders at once (default limit: 3 — admin-configurable) as long as each new pickup is within `route_proximity_meters` of their current route; see [Multi-order claiming & batching](#-multi-order-claiming--batching) below.

OPEN orders that sit unclaimed for 15 minutes are auto-expired by a background worker (`StartTimeoutWorker`, ticks every minute) — the customer is notified via `ORDER_EXPIRED` over WebSocket.

### 🛡️ Admin (Protected)

| Method | Endpoint                       | Description                                                  |
| ------ | ------------------------------ | -------------------------------------------------------------- |
| GET    | `/api/admin/riders/pending`    | List riders pending verification                              |
| PUT    | `/api/admin/riders/:id/documents/:doc_id` | Review a document                                  |
| PUT    | `/api/admin/riders/:id/verify` | Approve/reject a rider                                        |
| GET    | `/api/admin/users`              | Paginated/filtered user list — `?role=&status=&verification_status=&search=&limit=&offset=` |
| GET    | `/api/admin/users/:id`          | Full profile of any single user (any role)                    |
| PUT    | `/api/admin/users/:id/status`   | Suspend/reactivate a user — body `{"status": "active"\|"suspended"}` |
| GET    | `/api/admin/configs`           | Get system config values (`max_concurrent_orders`, `route_proximity_meters`) |
| PUT    | `/api/admin/configs/:key`      | Update a system config value — body `{"value": "..."}`       |
| GET    | `/api/admin/orders/:order_id/location-history` | Rider's full GPS trail for an order — dispute/audit tool |
| GET    | `/api/admin/analytics/overview`        | Current-state snapshot: user/rider counts, order counts by status, revenue totals |
| GET    | `/api/admin/analytics/orders-timeseries` | Daily order/revenue breakdown — `?days=7` (default 7, max 90) |
| GET    | `/api/admin/analytics/top-riders`      | Highest-volume riders by total deliveries — `?limit=10` (default 10, max 100) |
| GET    | `/api/admin/audit-logs`                | Admin action audit trail (who did what, before/after values) — filter by `admin_id`, `action`, `target_type`, `target_id`; `?limit=&offset=` |

Suspension is enforced at `Login` and `RefreshToken` — a suspended user can't sign in or renew their
session. An already-issued **access** token stays valid until it naturally expires (≤24h); this avoids
adding a DB lookup to every authenticated request just to catch a suspension immediately. Acceptable
since refresh is blocked the moment they try to renew.

### 🔴 WebSocket

| Protocol | Endpoint      | Description                                                          |
| -------- | ------------- | ---------------------------------------------------------------------|
| WS       | `/ws/connect` | Real-time feed for riders, customers & shop owners (auth via header, `?ticket=`, or dev-only `?token=`) |
| GET      | `/api/ws-ticket` | Issues a short-lived, single-use ticket for the `?ticket=` browser auth path above |

---

## 🧭 Multi-order claiming & batching

Riders aren't limited to one order at a time. A rider can pick up a second (or third) order while
one is already in progress, gated by two admin-configurable checks (`SystemConfig` table, tunable
via `/api/admin/configs`):

- **`max_concurrent_orders`** (default `3`) — how many CLAIMED/PICKED_UP orders a rider may hold at once. Enforced atomically inside the claim transaction (a per-rider Postgres advisory lock), so firing two claim requests at once can't bypass it.
- **`route_proximity_meters`** (default `500`) — once a rider has an active order, any new order's pickup must be within this distance of the line between the rider's current position and their active delivery's drop point, **and** its drop must be within this distance of that same active drop point.

Both distances are computed in PostGIS (`ST_Distance`/`ST_MakeLine` on `geography` points) — not an
app-level haversine loop. The pickup→route check is skipped if the rider has no location fix yet
(`current_lat`/`current_lng` are `0,0` until their first `UPDATE_LOCATION` WS ping).

Two query paths share this same math (`evaluateRouteDistance`), so the rule can't drift between them:
- **`OrderRepo.GetRouteDistances(userIDs, ...)`** — scoped to one specific rider, used at claim time.
- **`OrderRepo.GetOnlineRouteDistances(...)`** — used by dispatch (see below). Filters by the indexed
  `riders.is_online` column directly in SQL, instead of taking a Go-supplied list of online rider IDs —
  so the query shape is the same whether 10 or 100,000 riders are online; no ID list ever round-trips
  through app memory. A GiST index on `riders.current_location` (kept in sync on every
  `UPDATE_LOCATION` ping) lets Postgres cheaply skip riders that are obviously too far away (a coarse
  50km `ST_DWithin` pre-check) before computing the exact line distance for the rest.

Claiming an order auto-appends `PICKUP`/`DROP` stops to the rider's active `Route` (see `GET /api/rider/route`).
Stops are marked `ARRIVED` automatically as the rider progresses through the existing pickup/OTP flow
(`POST .../pickup`, `POST .../verify-otp`) — `PUT /api/rider/route/stops/:stop_id/arrive` is only needed
for manual/UI-driven progress updates. The Route closes out (`COMPLETED`) once the rider has no more active orders.
Stop *order* is currently FIFO (claim order) — no route-optimization/reordering yet (see [Planned Features](#-planned-features)).

### How a new order is dispatched

A freshly-created order isn't always blasted to every online rider. `OrderService.dispatchNewOrder`
runs one `GetOnlineRouteDistances` query and decides between two paths:

**1. Busy-rider direct offer (instant, unchanged by batching below).** If the new order fits within
`route_proximity_meters` of some busy rider's current route, the single best-fit one (smallest added
drop distance) is offered the order **directly**:
- They receive a one-to-one `ORDER_OFFER` WS message (not a broadcast) with a 20s window (`offerTimeoutDuration`).
- **Accept** = call the normal `POST /api/orders/:order_id/claim`.
- **Decline early** = `POST /api/orders/:order_id/reject` — falls back to the open marketplace immediately instead of waiting out the timeout.
- If they do neither within 20s, it falls back to the marketplace automatically.

There's no retry chain across multiple busy candidates on reject/timeout yet. Offer state itself lives
in Redis (`order_offer:<orderID>`, not an in-process map), so it survives restarts and stays
consistent across multiple API instances — see [WebSocket TODO](#-websocket--whats-left-to-do).

**2. Idle-rider batch assignment (Hungarian algorithm).** If no busy rider fits, the order is queued
for `orderBatchWindow` (3s, `OrderService.enqueueForBatch`) instead of being matched the instant it
arrives. When the window closes (`flushBatch`):
- Every order queued in that window, and the union of idle riders within reach of any of them, are
  assembled into a cost matrix (rows = orders, columns = riders).
- Each cell is the rider's distance to that order's pickup, **minus an idle-time fairness bonus**
  (50m discount per minute idle, capped at 1500m / 30 minutes — see `idleFairnessBonusMeters`) so a
  rider who's been waiting longer is more likely to win close calls instead of it being pure
  fastest-tap-wins regardless of wait time. `domain.Rider.BecameIdleAt` tracks this, reset whenever a
  rider goes online or finishes their last active delivery.
- `hungarianMinCost` (`internal/service/assignment.go`, O(n³) Kuhn-Munkres, unit-tested) solves the
  assignment that minimizes *total* cost across the whole batch — this matters when orders arrive
  close together: matching each one to its individually-nearest rider can be worse overall than a
  pairing that looks suboptimal per-order. Concretely, with riders A/B and orders X/Y where A is
  closest to both: greedy gives X to A (it arrived first) and strands Y on B; the batch solver instead
  finds A→Y, B→X, which has a lower *combined* distance — same idea Uber/DoorDash-style dispatch uses
  during high-demand batching.
- Each order the solver actually matched gets the same directed `ORDER_OFFER` flow as the busy-rider
  path above (accept via claim, decline via reject, 20s timeout). Orders the solver couldn't match
  (more orders than nearby idle riders that window) fall back to the **expanding-radius broadcast**:
  `NEW_ORDER` goes out immediately to idle riders within 2km of the pickup; if still unclaimed after
  15s (`idleRiderRadiusStep`), it additionally reaches the 2-4km ring, then 4-6km after another 15s.
  Capped at 6km — beyond that a rider is no longer "instant" away in city traffic, so it's left to the
  15-minute order-expiry worker instead of force-matching someone too far. Riders with no GPS fix yet
  are excluded from every tier — we don't know where they are, so they can't be placed in any ring.

This is still not a perfect global optimizer — it only batches whatever lands in the same 3-second
window, and a rider can only be assigned one order per batch even if `max_concurrent_orders` would
allow more. Good enough to materially beat naive one-at-a-time greedy matching without adding a
noticeable delay to "instant" delivery.

### Rider GPS history (dispute/audit trail)

Every `UPDATE_LOCATION` ping that's tagged with an `order_id` (i.e. sent while actively delivering
something) is also appended to `rider_locations` — an append-only trail, separate from the
`riders.current_lat/lng` "current position" columns. Idle pings (no `order_id`) aren't logged, so the
table only grows during active deliveries, not on every GPS tick. Admins can pull a delivery's full
path via `GET /api/admin/orders/:order_id/location-history` — useful for "the rider never showed up" /
"delivery took too long" disputes.

---

## 🗄️ Domain Models

### User Roles

- `customer` — places orders
- `rider` — delivers orders
- `shop_owner` — (planned)
- `admin` — manages platform

### Order Status Flow

```
OPEN → CLAIMED → PICKED_UP → DELIVERED
```

### Rider Verification Flow

```
pending → documents submitted → admin review → verified / rejected
```

---

## ⚙️ Setup & Run

### 1. Prerequisites

- Go 1.21+
- PostgreSQL
- Redis

### 2. Clone & Install

```bash
git clone https://github.com/abidvai/instant_delivery.git
cd instant_delivery_go
go mod download
```

### 3. Environment Variables

Create a `.env` file (see `.env.example`) or provide a single `DATABASE_URL` for hosted DBs (Neon, etc.). Example `.env` keys:

```env
DB_HOST=localhost
DB_USER=your_db_user
DB_PASSWORD=your_db_password
DB_NAME=instant_delivery
DB_PORT=5432
PORT=8080

REDIS_ADDR=localhost:6379
REDIS_PASSWORD=

# Twilio (optional — OTP prints to console if empty)
TWILIO_ACCOUNT_SID=
TWILIO_AUTH_TOKEN=
TWILIO_FROM=

# Required — app refuses to start without this (see Security section)
JWT_SECRET=

# Optional — comma-separated browser origins allowed to open a WebSocket
# connection. Leave empty if there's no browser frontend yet; doesn't
# affect Flutter/Postman connections either way.
ALLOWED_ORIGINS=
```

Or set `DATABASE_URL` (recommended for Neon/pooler usage):

```
DATABASE_URL=postgresql://user:pass@host:port/dbname?sslmode=require
```

### 4. Run

```bash
go run cmd/api/main.go
```

Server starts at: `http://localhost:8080`

---

## 🧑‍💻 Developer setup (Postgres + PostGIS + GORM)

Follow these steps to set up a development environment and understand how this project uses GORM with PostGIS.

1. Install prerequisites

```bash
# macOS (example)
brew install postgresql redis
brew install postgis # adds PostGIS extension for Postgres

# or use Docker (recommended for isolation)
docker run --name instant-postgres -e POSTGRES_PASSWORD=pass -e POSTGRES_USER=dev -e POSTGRES_DB=instant_delivery -p 5432:5432 -d postgres:15
# then create PostGIS extension inside container / psql
```

2. Create PostGIS extension (app may create it)

The application attempts to run `CREATE EXTENSION IF NOT EXISTS postgis;` on startup before running `AutoMigrate`. If your hosted provider (e.g., Neon) disallows extension creation for your role, create the extension manually using a privileged session:

```sql
CREATE EXTENSION IF NOT EXISTS postgis;
```

If you prefer to isolate development, run Postgres+PostGIS with Docker.

--

### Tools & Quick Tests

Helper tools are available in the `tools/` directory to speed up dev and testing:

- `tools/check_conn` — verify `DATABASE_URL` connectivity.
- `tools/gen_token` — generate a quick rider token for testing WS.
- `tools/gen_token_role` — generate a token for a specific role (e.g., `customer`).
- `tools/create_user_and_token` — insert a minimal verified user and print an access token (usage: `go run ./tools/create_user_and_token customer`).

Examples:

1. Check DB connectivity with `DATABASE_URL`:

```bash
DATABASE_URL='<your_database_url>' go run ./tools/check_conn
# => OK: connected to database
```

2. Create a verified test customer and get a token:

```bash
DATABASE_URL='<your_database_url>' go run ./tools/create_user_and_token customer
# => prints USER_ID and ACCESS_TOKEN
```

3. Create an order as that customer (replace `<ACCESS_TOKEN>`):

```bash
curl -X POST http://localhost:8080/api/orders \
  -H "Authorization: Bearer <ACCESS_TOKEN>" \
  -H "Content-Type: application/json" \
  -d '{"pickup_lat":23.7808875,"pickup_lng":90.2792371,"drop_lat":23.7508875,"drop_lng":90.4142371,"parcel_type":"small","weight":0.5,"description":"Docs","payment_method":"COD"}'
```

4. Connect a rider to WebSocket and observe `NEW_ORDER` broadcasts:

```bash
# get a rider token
go run ./tools/gen_token

# connect
websocat "ws://localhost:8080/ws/connect?token=<ACCESS_TOKEN>"
```

3. Environment variables

Copy `.env.example` to `.env` and set database and Redis credentials. Example values the app expects:

```
DB_HOST=localhost
DB_USER=dev
DB_PASSWORD=pass
DB_NAME=instant_delivery
DB_PORT=5432
PORT=8080

REDIS_ADDR=localhost:6379
REDIS_PASSWORD=

# JWT_SECRET (optional override)
JWT_SECRET=your-secret
```

4. Install Go dependencies

```bash
go mod download
```

5. Run the server

```bash
go run cmd/api/main.go
```

6. Post-deploy / backfill (optional)

If you added addresses/orders before PostGIS was enabled, backfill geometry columns:

```sql
UPDATE addresses SET location = ST_SetSRID(ST_MakePoint(longitude, latitude), 4326) WHERE location IS NULL;
UPDATE orders SET pickup_location = ST_SetSRID(ST_MakePoint(pickup_lng, pickup_lat), 4326) WHERE pickup_location IS NULL;
UPDATE orders SET drop_location = ST_SetSRID(ST_MakePoint(drop_lng, drop_lat), 4326) WHERE drop_location IS NULL;
```

---

## 🔧 Notes on GORM and PostGIS usage

- This project uses GORM for most DB interactions (Create/Preload/Transaction/Updates).
- PostGIS functions (e.g., `ST_MakePoint`, `ST_SetSRID`) are executed via raw SQL (`db.Exec`) because GORM does not have first-class helpers for geometry functions.
- Where transactional or locking behavior is required (order claim), GORM features are used (`Transaction`, `clause.Locking`).
- If you prefer to keep everything in GORM style, you can replace `db.Exec` with `db.Exec(gorm.Expr("..."))` or use `Select` with raw SQL expressions — but raw SQL is explicit and fine for PostGIS operations.

## 🧾 GORM Schema (Core Models)

Below are the core domain models used by the application with the most important `gorm` tags and key fields. Use these as a quick reference when working with the DB layer.

```go
// User (internal/domain/user.go)
type User struct {
  ID                 uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
  Name               string    `gorm:"type:varchar;not null" json:"name"`
  Phone              string    `gorm:"type:varchar;unique;not null" json:"phone"`
  Email              string    `gorm:"type:varchar;unique" json:"email"`
  Password           string    `gorm:"type:varchar;not null" json:"-"`
  Role               Role      `gorm:"type:varchar;not null" json:"role"`
  IsPhoneVerified    bool      `gorm:"default:false" json:"is_phone_verified"`
  VerificationStatus string    `gorm:"type:varchar;default:'pending'" json:"verification_status"`
  ProfilePhoto       string    `gorm:"type:varchar" json:"profile_photo"`
}

// Address (internal/domain/user.go)
type Address struct {
  ID          uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
  UserID      uuid.UUID `gorm:"type:uuid;not null" json:"user_id"`
  AddressLine string    `gorm:"type:text;not null" json:"address_line"`
  Latitude    float64   `gorm:"not null" json:"latitude"`
  Longitude   float64   `gorm:"not null" json:"longitude"`
  Location    string    `gorm:"type:geometry(POINT,4326)" json:"location"` // PostGIS POINT
}

// UserDocument (internal/domain/user.go)
type UserDocument struct {
  ID      uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
  UserID  uuid.UUID `gorm:"type:uuid;not null" json:"user_id"`
  Type    string    `gorm:"type:varchar;not null" json:"type"`
  FileURL string    `gorm:"type:text;not null" json:"file_url"`
  Status  string    `gorm:"type:varchar;default:'pending'" json:"status"`
}

// Order (internal/domain/order.go)
type Order struct {
  ID             uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
  CustomerID     uuid.UUID `gorm:"type:uuid;not null" json:"customer_id"`
  PickupLat      float64   `gorm:"not null" json:"pickup_lat"`
  PickupLng      float64   `gorm:"not null" json:"pickup_lng"`
  PickupLocation string    `gorm:"type:geometry(POINT,4326)" json:"pickup_location"`
  DropLat        float64   `gorm:"not null" json:"drop_lat"`
  DropLng        float64   `gorm:"not null" json:"drop_lng"`
  DropLocation   string    `gorm:"type:geometry(POINT,4326)" json:"drop_location"`
  Status         string    `gorm:"type:varchar;default:'OPEN'" json:"status"`
  Price          float64   `gorm:"type:decimal(10,2)" json:"price"`
}

// OrderClaim (internal/domain/order.go)
type OrderClaim struct {
  ID      uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
  OrderID uuid.UUID `gorm:"type:uuid;not null" json:"order_id"`
  RiderID uuid.UUID `gorm:"type:uuid;not null" json:"rider_id"`
  Status  string    `gorm:"type:varchar;default:'CLAIMED'" json:"status"`
}
```

Notes:

- GORM migrations are performed in `config.ConnectDB()` via `db.AutoMigrate(...)`.
- Geometry columns use `type:geometry(POINT,4326)` and are populated with PostGIS SQL (`ST_MakePoint` / `ST_SetSRID`) in repository code.
- Use `db.Raw` / `db.Exec` or `gorm.Expr` for spatial queries; transactional/locking logic uses GORM primitives.

---

## 🧪 Testing WebSocket (order feed)

1. Generate a rider access token (example tool included):

```bash
go run ./tools/gen_token
```

2. Start the server and connect with a WebSocket client (dev mode accepts `?token=`):

```bash
# using websocat
websocat "ws://localhost:8080/ws/connect?token=<ACCESS_TOKEN>"

# using wscat (npm)
wscat -c "ws://localhost:8080/ws/connect?token=<ACCESS_TOKEN>"
```

3. Create an order as an authenticated customer (REST). Each new order triggers a `NEW_ORDER` message broadcast to connected riders.

---

If you'd like, I can add a `docker-compose.yml` to run Postgres + PostGIS + Redis for local development, and a simple migration script to ensure PostGIS is created before the app runs.

---

## 🔑 Authentication

All protected routes require a Bearer token in the `Authorization` header:

```
Authorization: Bearer <access_token>
```

JWT tokens are issued on login. Use the `/refresh` endpoint to get a new access token.

---

## 📡 WebSocket — Real-time Feed

Riders, customers, and shop owners all connect through the **same** endpoint. Role
(`rider` vs `customer`) is derived from the JWT, not from the URL.

**Endpoint:** `ws://localhost:8080/ws/connect`

Token is passed in the `Authorization` **header** — never in the URL (query params are logged by servers and proxies). In non-release mode (`GIN_MODE != release`) a `?token=` query param fallback is also accepted, purely so tools like Postman (which can't send custom headers on the WS handshake) can connect during dev.

```dart
// Flutter (dart:io)
final socket = await WebSocket.connect(
  'ws://host/ws/connect',
  headers: {'Authorization': 'Bearer $accessToken'},
);
```

```bash
# Dev-only — websocat / wscat (no custom header support)
websocat "ws://localhost:8080/ws/connect?token=<ACCESS_TOKEN>"
```

```javascript
// Browser — ticket-based approach since browsers cannot send custom headers
// during the WS handshake. A real JWT never goes in the URL — only an
// opaque, 30-second, single-use ticket (pkg/wsticket). Step 1 is a normal
// REST call (browsers can set headers there); step 2 is the WS handshake.
const { data } = await (await fetch('/api/ws-ticket', {
  headers: { Authorization: `Bearer ${accessToken}` },
})).json();
const ws = new WebSocket(`wss://host/ws/connect?ticket=${data.ticket}`);
```

Every message uses the same envelope: `{ "type": "...", "payload": { ... } }`.

### Server → Client messages

| Type                     | Sent to              | When                                                  |
| ------------------------ | --------------------- | ------------------------------------------------------ |
| `NEW_ORDER`              | Eligible online riders (idle, or busy riders the order fits within proximity) | A customer creates an order — see [batching](#-multi-order-claiming--batching) |
| `ORDER_OFFER`            | One specific busy rider | The order is a good batch-fit for exactly that rider; includes `expires_in_seconds` (20s) |
| `ORDER_CLAIMED`          | All online riders     | Any rider claims an order (so others drop it from feed) |
| `ORDER_CLAIMED_BY_RIDER` | The order's customer  | A rider claims their order (includes rider + vehicle info) |
| `ORDER_PICKED_UP`        | The order's customer  | Rider confirms pickup                                  |
| `DELIVERY_OTP_GENERATED` | The order's customer  | Rider requests the delivery OTP (also sent via SMS)    |
| `ORDER_DELIVERED`        | The order's customer  | Rider verifies the OTP successfully                    |
| `ORDER_DROPPED_BY_RIDER` | The order's customer  | Rider drops a CLAIMED order back to the marketplace    |
| `ORDER_CANCELLED`        | All online riders     | Customer cancels an OPEN order — remove it from feed   |
| `ORDER_EXPIRED`          | The order's customer  | Order auto-expired after 15 minutes with no claim      |
| `RIDER_LOCATION_UPDATE`  | The order's customer  | Rider sends `UPDATE_LOCATION` while on an active order  |

### Client → Server messages

| Type              | Sent by | Payload                                          | Effect                                                          |
| ----------------- | ------- | ------------------------------------------------- | ---------------------------------------------------------------- |
| `UPDATE_LOCATION` | Rider   | `{ "lat": 23.8, "lng": 90.4, "speed": 12.5, "heading": 90, "order_id": "..." }` | Persists rider's location; if `order_id` is set, relays it to that order's customer as `RIDER_LOCATION_UPDATE` and appends a GPS trail point |

`PUT /api/rider/location` is the REST equivalent of this message (same body, same effect) for clients
that can't hold a live WS connection. Both transports call the exact same repository methods
(`RiderRepo.UpdateLocation`, `OrderRepo.AppendRiderLocationHistory`/`GetOrderCustomerID`), so they
can't drift on what a location update actually does.

Example push:

```json
{
  "type": "NEW_ORDER",
  "payload": { "order_id": "...", "pickup_lat": 23.8, "pickup_lng": 90.4, "parcel_type": "small", "price": 120 }
}
```

---

## 🚧 WebSocket — What's left to do

The order flow over WS works end-to-end, but the following are still open:

- [x] **Sync `is_online` on disconnect** — done. `Hub.Unregister` now marks the rider offline in Postgres (`RiderRepo.SetOffline`) whenever their last connection drops, cleanly or otherwise (crash, lost signal). Reconnecting does *not* automatically flip them back online — `is_online` is still an explicit rider action (`PUT /api/rider/profile`), separate from "do I have a live socket."
- [x] **Browser ticket auth** — done. `GET /api/ws-ticket` (`pkg/wsticket`) issues a Redis-backed, 30s, single-use ticket; `ws/connect?ticket=...` consumes it atomically (`GETDEL`). Verified live: connects with no `Authorization` header at all, and a second connect with the same ticket correctly fails (already consumed).
- [x] **Lock down origin checking** — done. `ServeWS` now sets `OriginPatterns` from `ALLOWED_ORIGINS` (comma-separated) instead of `InsecureSkipVerify: true`. Only affects browser clients (they always send an `Origin` header); Flutter/Postman connections send none and are unaffected either way.
- [ ] **Heartbeat / dead-connection cleanup** — no ping/pong or idle timeout; a half-open TCP connection (phone sleep, lost signal) stays registered in the `Hub` until the next failed write.
- [x] **Geo-filtered `NEW_ORDER` broadcast** — done for both busy riders (`route_proximity_meters`) and idle riders (expanding-radius broadcast, capped at 6km). See [batching](#-multi-order-claiming--batching).
- [x] **Order cancellation over WS** — done. Customer cancel → `ORDER_CANCELLED` broadcast to riders; rider drop → `ORDER_DROPPED_BY_RIDER` to the customer.
- [ ] **Batch-offer retry chain** — `dispatchNewOrder` only tries the single best busy-rider candidate before falling back to the open broadcast; it doesn't walk to the 2nd/3rd-best candidate on reject/timeout.
- [x] **Offer state durability** — done. Directed-offer state (who currently holds an `ORDER_OFFER`) moved from an in-process map to Redis (`order_offer:<orderID>`, TTL = `offerTimeoutDuration`), so it survives a restart and is consistent across instances. The reject-vs-timeout race is resolved with an atomic Lua check-then-delete script.
- [x] **Horizontal scaling** — done. `Hub` now fans every `SendToUser`/`BroadcastToRiders`/`BroadcastToAll` out through a shared Redis Pub/Sub channel (`ws:fanout`); every API instance subscribes and delivers locally only to clients it actually holds the connection for. Verified live with two server processes on different ports sharing one Postgres + Redis: an order created against instance A correctly reached a rider whose WS was connected to instance B. Candidate *selection* for dispatch (`GetOnlineRouteDistances`) already queried Postgres directly by `riders.is_online`, so combined with this, dispatch is now fully instance-count-agnostic end to end.

---

## 🔒 Security hardening

A pass over auth/session handling, found by reviewing the code (not by a real incident). All fixed and verified live:

- [x] **Admin self-signup closed** — `SignupRequest.Role` no longer accepts `admin` (was `oneof=customer rider shop_owner admin` — anyone could `POST /api/user/auth/signup` and become an admin). Admin accounts are now only created via `tools/create_admin`, a CLI script run directly against the DB — no HTTP path to mint one.
- [x] **No insecure JWT secret fallback** — `pkg/jwt` used to fall back to a hardcoded string (`"super-secret-key-change-this-in-production"`, visible in source) whenever `JWT_SECRET` wasn't set, and — separately — read `JWT_SECRET` from the environment at package-init time, *before* `main()` ever calls `godotenv.Load()`, so setting it in `.env` silently had no effect either way. Now reads the secret lazily on first real use (after `.env` is loaded) and refuses to start at all if it's missing.
- [x] **Rate limiting** — Redis-backed (`pkg/middleware.RateLimitByIP`, so the limit holds across every instance, not just whichever one receives a given request) on signup (5/hr/IP), login (10/5min/IP), verify-phone (10/5min/IP), refresh (20/5min/IP), and delivery-OTP verify (10/5min/IP).
- [x] **OTP brute-force lockout** — `pkg/otp` now caps each OTP at 5 wrong guesses (tracked in Redis, keyed to that OTP) before deleting it and forcing a fresh one — closes the brute-force gap a 4-digit code would otherwise have within its 10-minute window. Also switched generation from `math/rand` to `crypto/rand`.
- [x] **Logout / refresh-token revocation** — `POST /api/user/auth/logout` blocklists the refresh token (hashed, not stored raw) in Redis with a TTL matching its own remaining lifetime. A revoked refresh token can never mint a new access token again. The already-issued access token keeps working until its own ≤24h expiry — same accepted tradeoff as account suspension (see `UpdateUserStatus`): checking a blocklist on every authenticated request would trade away the point of a stateless access token for a same-day-at-most exposure window.
- [x] **Security headers** — `X-Content-Type-Options`, `X-Frame-Options`, `Strict-Transport-Security`, `Referrer-Policy` set globally (`pkg/middleware.SecurityHeaders`).
- [x] **Trusted proxies** — `router.SetTrustedProxies(nil)`; no reverse proxy/load balancer in front of this app yet, so `X-Forwarded-For` is never trusted (avoids IP-spoofing via a forged header). Update this if a real proxy is added later.
- [x] **WebSocket origin check** — see the WS TODO list above.

---

## 🛠️ Architecture

This project follows **Clean Architecture** principles:

```
Handler → Service → Repository → Database
```

- **Handler**: Parses HTTP request, calls service, returns response
- **Service**: Business logic, orchestrates repositories
- **Repository**: Database queries via GORM
- **Domain**: Pure structs, no dependencies

Dependency injection is done centrally in `internal/app/app.go`.

---

## 📌 Planned Features

- [x] Real-time rider location tracking (basic version live — see [WebSocket TODO](#-websocket--whats-left-to-do) for remaining gaps)
- [x] Order cancellation flow (customer cancel + rider drop, both notify the other side over WS)
- [x] Order batching (system offers a good-fit order directly to a busy rider, with accept/reject)
- [x] Rider GPS history for dispute/audit (admin-only, see [batching section](#-multi-order-claiming--batching))
- [x] Distance filter for idle-rider matching — expanding-radius broadcast (2km → 4km → 6km, 15s steps), see [batching section](#-multi-order-claiming--batching)
- [x] Batch/optimal order-rider assignment for idle riders (Hungarian algorithm, see [batching section](#-multi-order-claiming--batching))
- [x] Idle-time fairness weighting, folded into the same assignment as a cost discount (capped at 30 minutes)
- [x] Admin dashboard APIs — user management (list/filter/search, suspend/reactivate), analytics (overview, daily order/revenue time series, top riders), and an audit trail for admin actions (verify rider, review document, suspend/reactivate user, update config)
- [ ] Surge pricing zones
- [ ] Promo code system
- [ ] bKash payment integration
- [ ] In-app chat (Customer ↔ Rider)
- [ ] Route optimization (stop sequencing within a rider's own multi-order route — see [WebSocket TODO](#-websocket--whats-left-to-do))

---

## 👨‍💻 Author

**Abdullah Al Abid**
GitHub: [@abidvai](https://github.com/abidvai)
