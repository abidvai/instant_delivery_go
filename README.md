# Instant Delivery — Go Backend

A production-ready instant delivery platform backend built with **Go**, featuring real-time order dispatch via WebSocket, OTP-based delivery verification, rider management, and configurable pricing.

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

---

## Quick Start

```bash
cp .env.example .env    # fill in DB, Redis, JWT_SECRET, Firebase, Twilio
go run cmd/api/main.go
```

Create first admin (only way — no public signup for admin):
```bash
go run tools/create_admin/main.go -name="Admin" -phone="+8801..." -password="..."
```

---

## API Reference

Base URL: `http://localhost:8080`

All protected routes require: `Authorization: Bearer <access_token>`

All responses follow this envelope:
```json
{ "status": "success|error", "message": "...", "data": { ... } }
```

---

### Auth  `/api/user/auth`

| Method | Path | Auth | Description |
|---|---|---|---|
| POST | `/signup` | — | Register (role: customer \| rider) |
| POST | `/verify-phone` | — | Verify OTP → returns tokens |
| POST | `/login` | — | Login with phone + password → returns tokens |
| POST | `/refresh` | — | Exchange refresh token for new access token |
| POST | `/logout` | ✓ | Revoke refresh token |
| POST | `/google` | — | Sign in with Google (Firebase ID token) |
| POST | `/forgot-password` | — | Send OTP to phone for password reset |
| POST | `/reset-password` | — | Reset password using OTP |

**Signup body:**
```json
{ "name": "...", "phone": "+8801...", "email": "...", "password": "...", "role": "customer" }
```

**Login body:**
```json
{ "phone": "+8801...", "password": "..." }
```

**Login / verify-phone response data:**
```json
{
  "access_token": "...",
  "refresh_token": "...",
  "valid_till": "2026-07-02T...",
  "user": { "id": "...", "name": "...", "role": "customer", ... }
}
```

---

### User  `/api/user`  (requires auth)

| Method | Path | Description |
|---|---|---|
| GET | `/me` | Get own profile |
| PUT | `/me` | Update name / profile photo |
| PUT | `/device-token` | Register FCM push token |
| DELETE | `/device-token` | Remove FCM push token |

**PUT /me body:**
```json
{ "name": "New Name", "profile_photo": "https://..." }
```

---

### Addresses  `/api/user/addresses`  (requires auth)

| Method | Path | Description |
|---|---|---|
| GET | `/` | List all saved addresses |
| POST | `/` | Add new address |
| PUT | `/:id` | Update address |
| DELETE | `/:id` | Delete address |
| PUT | `/:id/default` | Set as default address |

**POST / PUT body:**
```json
{
  "label": "Home",
  "address_line": "123 Main St",
  "area": "Gulshan",
  "city": "Dhaka",
  "latitude": 23.7937,
  "longitude": 90.4066,
  "is_default": true
}
```

---

### Notifications  `/api/user/notifications`  (requires auth)

| Method | Path | Description |
|---|---|---|
| GET | `/` | List notifications — `?limit=20&offset=0` |
| GET | `/unread-count` | Get unread badge count |
| PUT | `/read-all` | Mark all as read |
| PUT | `/:id/read` | Mark single notification as read |

**GET / response data:**
```json
{ "notifications": [...], "total": 5, "limit": 20, "offset": 0 }
```

---

### Orders  `/api/orders`  (requires customer auth)

| Method | Path | Description |
|---|---|---|
| POST | `/` | Create new order |
| GET | `/history` | Order history — `?status=active\|completed&limit=10&offset=0` |
| GET | `/:order_id` | Get single order (customer or assigned rider) |
| GET | `/:order_id/rider-location` | Get rider's current location (REST fallback for WS) |
| GET | `/:order_id/events` | Order lifecycle event timeline |
| POST | `/:order_id/claim` | Rider claims OPEN order |
| POST | `/:order_id/reject` | Rider rejects a direct batch offer |
| POST | `/:order_id/cancel` | Customer cancels OPEN/CLAIMED order |
| POST | `/:order_id/rate` | Customer rates rider after delivery |

**POST / body:**
```json
{
  "pickup_lat": 23.7937, "pickup_lng": 90.4066,
  "drop_lat": 23.7800,   "drop_lng": 90.4200,
  "parcel_type": "document",
  "weight": 0.5,
  "description": "Laptop",
  "payment_method": "COD",
  "pickup_address_id": "uuid (optional)",
  "drop_address_id":   "uuid (optional)"
}
```

**POST / response data** — includes calculated `distance_km` and `price`:
```json
{
  "id": "...", "status": "OPEN",
  "distance_km": 2.04, "price": 64.5, "final_price": 64.5,
  ...
}
```

**GET /:order_id response data** — includes rider info when claimed:
```json
{
  "order_id": "...", "status": "CLAIMED",
  "price": 64.5, "final_price": 64.5,
  "pickup_lat": ..., "drop_lat": ...,
  "assigned_at": "...",
  "partner": {
    "id": "...", "name": "...", "phone": "...",
    "rating": 4.8, "current_lat": ..., "current_lng": ...
  }
}
```

**GET /history response data:**
```json
{ "orders": [...], "total": 10, "limit": 10, "offset": 0 }
```

**POST /:order_id/cancel response data:**
```json
{ "cancel_fee": 20 }
```
Cancel fee is 0 if order was OPEN (no rider assigned). A fee is charged if cancelled after rider was assigned (CLAIMED) and within the configured cancel window.

**POST /:order_id/rate body:**
```json
{ "rating": 5, "review": "Fast delivery!" }
```

**Order statuses:** `OPEN` → `CLAIMED` → `PICKED_UP` → `DELIVERED` | `CANCELLED` | `EXPIRED`

---

### Rider  `/api/rider`  (requires rider auth)

| Method | Path | Description |
|---|---|---|
| POST | `/apply-verification` | Submit documents for verification |
| GET | `/profile` | Get own rider profile |
| PUT | `/profile` | Update vehicle info |
| PUT | `/status` | Toggle online/offline (`{"is_online": true}`) |
| PUT | `/location` | Update GPS location |
| GET | `/documents` | View own document statuses |
| PUT | `/documents/:doc_id` | Re-upload a rejected document |
| GET | `/orders/history` | Rider order history — `?status=active\|completed&limit=10&offset=0` |
| POST | `/orders/:order_id/pickup` | Confirm parcel pickup |
| POST | `/orders/:order_id/generate-otp` | Generate 4-digit delivery OTP (sent to customer) |
| POST | `/orders/:order_id/verify-otp` | Verify OTP → marks order DELIVERED |
| POST | `/orders/:order_id/drop` | Emergency: abandon a CLAIMED order (re-opens it) |
| GET | `/route` | Get active batch route |
| PUT | `/route/stops/:stop_id/arrive` | Mark route stop as arrived |

**POST /apply-verification body:**
```json
{
  "nid_number": "1234567890",
  "nid_file_url": "https://...",
  "license_number": "DL-1234",
  "driving_license_file_url": "https://...",
  "vehicle_info_file_url": "https://...",
  "vehicle_type": "motorcycle",
  "brand": "Honda",
  "model": "CB150R",
  "plate_number": "DHAKA-12-3456",
  "fuel_type": "petrol"
}
```

**PUT /status body:**
```json
{ "is_online": true }
```
Fails with 403 if rider is not verified.

**POST /orders/:order_id/verify-otp body:**
```json
{ "otp": "1234" }
```

---

### Admin  `/api/admin`  (requires admin auth)

| Method | Path | Description |
|---|---|---|
| GET | `/riders/pending` | List riders pending verification (with documents) |
| PUT | `/riders/:id/documents/:doc_id` | Approve/reject a document (`{"status":"approved\|rejected"}`) |
| PUT | `/riders/:id/verify` | Set rider verification status (`{"status":"verified\|rejected"}`) |
| GET | `/users` | List all users — `?role=&status=&verification_status=&search=&limit=&offset=` |
| GET | `/users/:id` | Get single user detail |
| PUT | `/users/:id/status` | Suspend/activate user (`{"status":"active\|suspended"}`) |
| GET | `/configs` | Get all system config key-values |
| PUT | `/configs/:key` | Update a config value |
| GET | `/orders/:order_id/location-history` | Rider GPS trail for an order |
| GET | `/analytics/overview` | Platform stats snapshot |
| GET | `/analytics/orders-timeseries` | Daily orders/revenue chart — `?days=7` (max 90) |
| GET | `/analytics/top-riders` | Top riders by delivery count — `?limit=10` |
| GET | `/audit-logs` | Admin action log — `?admin_id=&action=&target_type=&target_id=&limit=&offset=` |

**Admin-configurable system keys** (`PUT /api/admin/configs/:key`):

| Key | Default | Description |
|---|---|---|
| `base_fare_bdt` | 40 | Base fare for every order (BDT) |
| `per_km_rate_bdt` | 12 | Per km rate added to base fare (BDT) |
| `cancel_window_minutes` | 2 | Minutes after claiming within which customer can cancel without fee |
| `cancel_fee_bdt` | 20 | Cancellation fee after window expires (BDT) |
| `max_cancels_per_week` | 3 | Max fee-free cancellations per customer per week |
| `max_concurrent_orders` | 3 | Max simultaneous CLAIMED/PICKED_UP orders per rider |
| `route_proximity_meters` | 500 | Batch route proximity threshold (meters) |

---

### Payments

| Method | Path | Auth | Description |
|---|---|---|---|
| POST | `/api/orders/:order_id/pay` | ✓ customer | Initiate SSLCommerz payment → returns `payment_url` |
| GET | `/api/orders/:order_id/payment` | ✓ customer | Check payment status for an order |
| POST | `/api/payments/ipn` | — (SSLCommerz) | IPN callback — validates and marks payment PAID |
| POST | `/api/payments/success` | — (SSLCommerz) | Browser redirect after successful payment |
| POST | `/api/payments/fail` | — (SSLCommerz) | Browser redirect after failed payment |
| POST | `/api/payments/cancel` | — (SSLCommerz) | Browser redirect when user cancels |

**POST /api/orders/:id/pay response:**
```json
{ "payment_url": "https://sandbox.sslcommerz.com/EasyCheckOut/..." }
```
Redirect the customer to this URL to complete payment.

**GET /api/orders/:id/payment response:**
```json
{
  "id": "...", "order_id": "...",
  "method": "sslcommerz", "amount": 64.5,
  "status": "PENDING|PAID|FAILED|CANCELLED",
  "gateway_tran_id": "IDG-...",
  "val_id": "...",
  "paid_at": "..."
}
```

**Payment flow:**
```
POST /api/orders/:id/pay  →  { payment_url }
  ↓ redirect customer
SSLCommerz payment page
  ↓ customer pays
SSLCommerz POSTs to /api/payments/ipn  →  backend validates → status = PAID
SSLCommerz redirects browser to /api/payments/success
```

> For local testing, SSLCommerz IPN can't reach `localhost`. Use [ngrok](https://ngrok.com) and set `APP_BASE_URL=https://xxxx.ngrok.io` in `.env`.

**Payment statuses:** `PENDING` → `PAID` | `FAILED` | `CANCELLED`

---

### WebSocket  

| Path | Description |
|---|---|
| `GET /api/ws-ticket` | Get a short-lived WS ticket (auth required) |
| `GET /ws/connect?ticket=<ticket>` | Connect to WebSocket using ticket |

**Client → Server messages:**
```json
{ "type": "UPDATE_LOCATION", "payload": { "lat": 23.79, "lng": 90.40, "speed": 30, "heading": 180, "order_id": "..." } }
{ "type": "PING" }
```

**Server → Client messages:**
```json
{ "type": "NEW_ORDER",           "payload": { ... order ... } }
{ "type": "ORDER_CLAIMED",       "payload": { "order_id": "..." } }
{ "type": "ORDER_CANCELLED",     "payload": { "order_id": "..." } }
{ "type": "RIDER_LOCATION_UPDATE","payload": { "order_id": "...", "lat": ..., "lng": ... } }
{ "type": "DIRECT_ORDER_OFFER",  "payload": { ... order ... } }
{ "type": "OFFER_EXPIRED",       "payload": { "order_id": "..." } }
{ "type": "PONG" }
```

---

## Delivery Flow (End-to-End)

```
Customer signup → verify phone → login
  ↓
POST /api/orders  →  order created (price + distance calculated)
  ↓
Rider (verified, online) receives NEW_ORDER via WebSocket
  ↓
POST /api/orders/:id/claim  →  order CLAIMED, rider gets pickup coords
  ↓
Rider travels to pickup
  ↓
POST /api/rider/orders/:id/pickup  →  PICKED_UP
  ↓
POST /api/rider/orders/:id/generate-otp  →  OTP sent to customer
  ↓
Customer shares OTP with rider
  ↓
POST /api/rider/orders/:id/verify-otp  →  DELIVERED
  ↓
POST /api/orders/:id/rate  →  customer rates rider
```

---

## Tools

| Tool | Command | Purpose |
|---|---|---|
| Create admin | `go run tools/create_admin/main.go -name="..." -phone="..." -password="..."` | Only way to create admin accounts |
| Generate token | `go run tools/gen_token_role/main.go <role>` | Dev: generate JWT for any role |
| Check DB connection | `go run tools/check_conn/main.go` | Verify DB connectivity |
