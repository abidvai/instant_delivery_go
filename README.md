# Instant Delivery — Go Backend

A production-ready instant delivery platform backend built with **Go**, featuring real-time order dispatch via WebSocket, OTP-based delivery verification, rider KYC management, configurable pricing, SSLCommerz payment integration, COD tracking, and Firebase push notifications.

---

## Tech Stack

| Layer | Technology |
|---|---|
| Language | Go 1.22+ |
| Web Framework | Gin |
| ORM | GORM |
| Database | PostgreSQL (Neon + PgBouncer) |
| Cache / OTP | Redis |
| Auth | JWT (HS256) + Google Sign-In (Firebase) |
| Real-time | WebSocket (nhooyr.io/websocket) |
| Push Notifications | Firebase FCM |
| SMS (OTP + promo) | AlphaSMS |
| Payments | SSLCommerz + COD |
| Maps / Geocoding | Barikoi (reverse geocode, autocomplete) |
| Routing | OSRM (road distance + polyline) |

---

## Quick Start

```bash
cp .env.example .env    # fill in DATABASE_URL, REDIS_ADDR, JWT_SECRET, etc.
go run cmd/api/main.go
```

Create first admin (only way — no public signup for admin):
```bash
go run tools/create_admin/main.go -name="Admin" -phone="+8801..." -password="..."
```

---

## Environment Variables

| Variable | Required | Description |
|---|---|---|
| `DATABASE_URL` | ✅ | PostgreSQL connection string |
| `REDIS_ADDR` | ✅ | Redis address (`host:port`) |
| `JWT_SECRET` | ✅ | Secret key for signing JWTs — app refuses to start without it |
| `ALPHASMS_API_KEY` | ✅ | AlphaSMS API key (OTP + promotional SMS) |
| `ALPHASMS_SENDER_ID` | ✅ | AlphaSMS sender ID |
| `BARIKOI_API_KEY` | ✅ | Barikoi API key (reverse geocode, autocomplete) |
| `CLOUDINARY_CLOUD_NAME` | — | Cloudinary cloud name (file uploads) |
| `CLOUDINARY_API_KEY` | — | Cloudinary API key |
| `CLOUDINARY_API_SECRET` | — | Cloudinary API secret |
| `SSLCOMMERZ_STORE_ID` | — | SSLCommerz store ID |
| `SSLCOMMERZ_STORE_PASS` | — | SSLCommerz store password |
| `SSLCOMMERZ_SANDBOX` | — | `true` for sandbox, `false` for live |
| `APP_BASE_URL` | — | Public base URL for SSLCommerz callbacks |

Firebase service account key → `config/firebase_service_account.json` (gitignored).

---

## API Reference

Base URL: `http://localhost:8080`

All protected routes require: `Authorization: Bearer <access_token>`

All responses follow this envelope:
```json
{ "status": "success|error", "message": "...", "data": { ... } }
```

---

### Auth — `/api/user/auth` (public)

| Method | Path | Description |
|---|---|---|
| POST | `/signup` | Register with phone + password |
| POST | `/verify-phone` | Verify OTP sent to phone |
| POST | `/login` | Login → returns `access_token` + `refresh_token` |
| POST | `/refresh` | Refresh access token |
| POST | `/logout` | Revoke refresh token |
| POST | `/google` | Sign in with Google |
| POST | `/forgot-password` | Send reset OTP |
| POST | `/verify-reset-otp` | Verify reset OTP |
| POST | `/reset-password` | Set new password |

---

### User Profile — `/api/user` (auth required)

| Method | Path | Description |
|---|---|---|
| GET | `/me` | Get own profile |
| PUT | `/me` | Update name, profile photo |
| PUT | `/me/password` | Change password |
| PUT | `/me/notification-preferences` | Update notification preferences |
| PUT | `/me/payment-method` | Set preferred payment method (`COD` / `SSLCOMMERZ`) |

---

### Addresses — `/api/user/addresses` (auth required)

Auto-fills `address_line`, `area`, `city` from Barikoi reverse geocode — frontend only needs to send `lat`/`lng`.

| Method | Path | Description |
|---|---|---|
| GET | `/` | List all saved addresses |
| POST | `/` | Create address |
| PUT | `/:id` | Update address |
| DELETE | `/:id` | Delete address |
| PUT | `/:id/default` | Set as default (atomic — no double-default) |

**POST / PUT body:**
```json
{
  "label": "Home",
  "latitude": 23.7461,
  "longitude": 90.3742,
  "is_default": true,
  "address_line": "Flat 3B, House 12"
}
```
`address_line`, `area`, `city` — optional, auto-filled from Barikoi if omitted.

---

### Notifications — `/api/user/notifications` (auth required)

| Method | Path | Description |
|---|---|---|
| GET | `/` | Get notification history (paginated: `?limit=20&offset=0`) |
| GET | `/unread-count` | Unread badge count |
| PUT | `/read-all` | Mark all as read |
| PUT | `/:id/read` | Mark one as read |
| DELETE | `/` | Delete all notifications |
| DELETE | `/:id` | Delete one notification |
| PUT | `/device-token` | Register FCM device token |
| DELETE | `/device-token` | Remove FCM device token (on logout) |

**Notification preferences** (`PUT /api/user/me/notification-preferences`):
```json
{
  "order_updates": true,
  "promotions": false,
  "sms_alerts": true
}
```
- `order_updates` — push for order status changes
- `promotions` — push for admin broadcast notifications
- `sms_alerts` — SMS for promotional broadcasts (OTP SMS always goes regardless)

---

### Orders — `/api/orders` (auth required)

#### Fare Estimate (before creating order)
```
GET /api/orders/estimate?pickup_lat=23.81&pickup_lng=90.41&drop_lat=23.74&drop_lng=90.37
```
Response:
```json
{
  "distance_km": 5.43,
  "duration_seconds": 812,
  "base_fare": 40,
  "per_km_rate": 12,
  "total_fare": 105,
  "coordinates": [[90.41, 23.81], [90.40, 23.79], ...]
}
```
`coordinates` — `[lng, lat]` pairs (GeoJSON order) for drawing polyline on map.

#### Fare Formula
```
total_fare = base_fare + (per_km_rate × distance_km)   [rounded to nearest BDT]
```
Distance is actual road distance via OSRM, not straight-line.

#### Create Order
```
POST /api/orders
```
```json
{
  "pickup_lat": 23.8103,
  "pickup_lng": 90.4125,
  "drop_lat": 23.7461,
  "drop_lng": 90.3742,
  "parcel_type": "document",
  "payment_method": "COD",
  "weight": 1.5,
  "description": "Fragile item",
  "pickup_address_id": "uuid",
  "drop_address_id": "uuid"
}
```
`payment_method`: `COD` or `SSLCOMMERZ`
`pickup_address_id` / `drop_address_id`: optional, link to saved addresses.

#### Other Order Endpoints

| Method | Path | Description |
|---|---|---|
| GET | `/history` | Customer order history |
| GET | `/:id` | Order detail (rider sees customer info, customer sees rider info) |
| GET | `/:id/rider-location` | Live rider lat/lng for tracking |
| GET | `/:id/events` | Order lifecycle events |
| POST | `/:id/claim` | Rider claims an open order |
| POST | `/:id/reject` | Rider rejects an order offer |
| POST | `/:id/cancel` | Customer cancels order |
| POST | `/:id/rate` | Customer rates rider after delivery |
| POST | `/:id/pay` | Initiate SSLCommerz payment |
| GET | `/:id/payment` | Payment status |

---

### Rider — `/api/rider` (auth required, rider role)

| Method | Path | Description |
|---|---|---|
| POST | `/apply-verification` | Submit KYC documents |
| GET | `/profile` | Get rider profile |
| PUT | `/profile` | Update rider profile |
| PUT | `/status` | Toggle online/offline |
| PUT | `/location` | Update GPS location |
| GET | `/orders/history` | Rider delivery history |
| POST | `/orders/:id/pickup` | Confirm parcel pickup |
| POST | `/orders/:id/generate-otp` | Generate delivery OTP (sent to customer via SMS) |
| POST | `/orders/:id/verify-otp` | Verify OTP → marks order DELIVERED |
| POST | `/orders/:id/drop` | Drop order (reassigns to another rider) |
| GET | `/route` | Get active multi-stop route |
| PUT | `/route/stops/:stop_id/arrive` | Mark route stop as arrived |
| GET | `/documents` | List own KYC documents |
| PUT | `/documents/:doc_id` | Re-upload a rejected document |
| GET | `/earnings` | Earnings history |
| GET | `/earnings/summary` | Total gross / fee / net earnings |

---

### Admin — `/api/admin` (auth required, admin role)

| Method | Path | Description |
|---|---|---|
| GET | `/riders/pending` | List pending KYC applications |
| PUT | `/riders/:id/documents/:doc_id` | Approve / reject a document |
| PUT | `/riders/:id/verify` | Fully verify a rider |
| GET | `/users` | List all users (filterable) |
| GET | `/users/:id` | User detail |
| PUT | `/users/:id/status` | Activate / suspend a user |
| GET | `/configs` | Get all system config values |
| PUT | `/configs/:key` | Update a config value |
| GET | `/orders/:id/location-history` | Rider GPS trail for an order |
| GET | `/analytics/overview` | Dashboard stats |
| GET | `/analytics/orders-timeseries` | Orders per day chart data |
| GET | `/analytics/top-riders` | Top performing riders |
| GET | `/audit-logs` | Admin action audit trail |
| POST | `/broadcast-sms` | Send promotional SMS to all opted-in users (background, batched) |
| POST | `/broadcast-notification` | Send push to all users with promotions enabled (background, batched) |

**Broadcast SMS body:**
```json
{ "message": "Special offer today!" }
```

**Broadcast notification body:**
```json
{ "title": "Flash Sale!", "body": "Open the app to see today's offer." }
```

---

### Places / Maps — `/api/places` (auth required)

| Method | Path | Description |
|---|---|---|
| GET | `/search?q=dhanmondi` | Autocomplete place search (Barikoi) |
| GET | `/reverse?lat=23.74&lng=90.37` | Reverse geocode lat/lng → address |

---

### Payments — public callbacks (called by SSLCommerz)

| Method | Path |
|---|---|
| POST | `/api/payments/ipn` |
| POST | `/api/payments/success` |
| POST | `/api/payments/fail` |
| POST | `/api/payments/cancel` |

---

### WebSocket

| Method | Path | Description |
|---|---|---|
| GET | `/api/ws-ticket` | Issue a short-lived WS ticket (auth required) |
| GET | `/ws/connect?ticket=<ticket>` | Open WebSocket connection |

**Server → client message types:**
- `ORDER_OFFER` — new order available for rider to claim
- `ORDER_CLAIMED` — order taken (removes from other riders' feeds)
- `ORDER_STATUS` — status update for customer
- `RIDER_LOCATION` — rider GPS update for customer tracking

---

## Delivery Flow

```
Customer: GET /api/orders/estimate  →  fare + polyline preview
  ↓
Customer: POST /api/orders  →  order created (OPEN), nearby riders notified
  ↓
Rider receives ORDER_OFFER via WebSocket + FCM push
  ↓
Rider: POST /api/orders/:id/claim  →  CLAIMED
  ↓
Rider travels to pickup location
  ↓
Rider: POST /api/rider/orders/:id/pickup  →  PICKED_UP
  ↓
Rider: POST /api/rider/orders/:id/generate-otp  →  OTP sent to customer via SMS
  ↓
Customer shares OTP with rider verbally
  ↓
Rider: POST /api/rider/orders/:id/verify-otp  →  DELIVERED
  ├── COD: payment record created, rider wallet credited atomically
  └── SSLCOMMERZ: customer pays via POST /api/orders/:id/pay
  ↓
Customer: POST /api/orders/:id/rate  →  rider rating updated
```

**Order statuses:** `OPEN` → `CLAIMED` → `PICKED_UP` → `DELIVERED` | `CANCELLED` | `EXPIRED`

---

## Admin-configurable Keys

Update via `PUT /api/admin/configs/:key` with body `{ "value": "..." }`.

| Key | Default | Description |
|---|---|---|
| `base_fare_bdt` | 40 | Base fare per order (BDT) |
| `per_km_rate_bdt` | 12 | Per km charge on top of base fare (BDT) |
| `cancel_window_minutes` | 2 | Minutes after claim within which cancel is fee-free |
| `cancel_fee_bdt` | 20 | Cancellation fee charged after window expires (BDT) |
| `max_cancels_per_week` | 3 | Max fee-free cancellations per customer per week |
| `max_concurrent_orders` | 5 | Max simultaneous active orders per rider |
| `route_proximity_meters` | 500 | Batch route proximity threshold (meters) |

---

## Tools

| Tool | Command | Purpose |
|---|---|---|
| Create admin | `go run tools/create_admin/main.go -name="..." -phone="..." -password="..."` | Only way to create admin accounts |
| Generate token | `go run tools/gen_token_role/main.go <role>` | Dev: generate JWT for any role |
| Check DB connection | `go run tools/check_conn/main.go` | Verify DB connectivity |
