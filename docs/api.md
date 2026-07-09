# API Reference — Instant Delivery

Base URL: `http://localhost:8080`

All protected routes require: `Authorization: Bearer <access_token>`

All responses use this envelope:
```json
{ "status": "success|error", "message": "...", "data": { ... } }
```

---

## Auth  `/api/user/auth`

| Method | Path | Auth | Description |
|---|---|---|---|
| POST | `/signup` | — | Register (role: `customer` \| `rider`) |
| POST | `/verify-phone` | — | Verify OTP → returns tokens |
| POST | `/login` | — | Login with phone + password |
| POST | `/refresh` | — | Exchange refresh token for new access token |
| POST | `/logout` | ✓ | Revoke refresh token |
| POST | `/google` | — | Sign in with Google (Firebase ID token) |
| POST | `/forgot-password` | — | Send OTP to phone for password reset |
| POST | `/reset-password` | — | Reset password using OTP |

**POST /signup**
```json
// Request
{ "name": "John", "phone": "+8801...", "email": "j@x.com", "password": "...", "role": "customer" }

// Response
{ "status": "success", "message": "OTP sent to your phone" }
```

**POST /verify-phone**
```json
// Request
{ "phone": "+8801...", "otp": "123456" }

// Response data
{
  "access_token": "eyJ...",
  "refresh_token": "eyJ...",
  "valid_till": "2026-07-03T15:30:00+06:00",
  "user": {
    "id": "uuid", "name": "John", "phone": "+8801...",
    "role": "customer", "status": "active"
  }
}
```

**POST /login**
```json
// Request
{ "phone": "+8801...", "password": "..." }

// Response data — same as /verify-phone
```

**POST /google**
```json
// Request
{ "id_token": "<Firebase ID token>" }

// Response data — same as /verify-phone
```

**POST /refresh**
```json
// Request
{ "refresh_token": "eyJ..." }

// Response data
{
  "access_token": "eyJ...",
  "refresh_token": "eyJ...",
  "valid_till": "2026-07-04T15:30:00+06:00"
}
```

**POST /logout**
```json
// Request
{ "refresh_token": "eyJ..." }
// Response: { "status": "success", "message": "Logged out successfully" }
```

**POST /forgot-password**
```json
// Request
{ "phone": "+8801..." }
// Response: { "status": "success", "message": "OTP sent" }
```

**POST /reset-password**
```json
// Request
{ "phone": "+8801...", "otp": "123456", "new_password": "..." }
// Response: { "status": "success", "message": "Password reset successfully" }
```

---

## User  `/api/user`  (auth required)

| Method | Path | Description |
|---|---|---|
| GET | `/me` | Get own profile |
| PUT | `/me` | Update name / profile photo |
| PUT | `/device-token` | Register FCM push token |
| DELETE | `/device-token` | Remove FCM push token |

**GET /me — response data**
```json
{
  "id": "uuid",
  "name": "John",
  "phone": "+8801888000001",
  "email": "j@x.com",
  "is_email_verified": false,
  "is_phone_verified": true,
  "verification_status": "unverified",
  "profile_photo": "",
  "status": "active",
  "role": "customer",
  "created_at": "...",
  "updated_at": "..."
}
```

**PUT /me**
```json
// Request
{ "name": "New Name", "profile_photo": "https://cdn.example.com/photo.jpg" }

// Response data — same shape as GET /me
```

**PUT /device-token**
```json
// Request
{ "token": "<FCM device token>" }
// Response: { "status": "success", "message": "Device token registered" }
```

---

## Addresses  `/api/user/addresses`  (auth required)

| Method | Path | Description |
|---|---|---|
| GET | `/` | List all saved addresses |
| POST | `/` | Add new address |
| PUT | `/:id` | Update address |
| DELETE | `/:id` | Delete address |
| PUT | `/:id/default` | Set as default address |

**POST / PUT body**
```json
{
  "label": "Home",
  "address_line": "123 Gulshan Ave",
  "area": "Gulshan",
  "city": "Dhaka",
  "latitude": 23.7937,
  "longitude": 90.4066,
  "is_default": true
}
```

**GET / — response data**
```json
[
  {
    "id": "uuid",
    "user_id": "uuid",
    "label": "Home",
    "address_line": "123 Gulshan Ave",
    "area": "Gulshan",
    "city": "Dhaka",
    "latitude": 23.7937,
    "longitude": 90.4066,
    "is_default": true,
    "created_at": "..."
  }
]
```

---

## Notifications  `/api/user/notifications`  (auth required)

| Method | Path | Description |
|---|---|---|
| GET | `/` | List notifications — `?limit=20&offset=0` |
| GET | `/unread-count` | Get unread badge count |
| PUT | `/read-all` | Mark all as read |
| PUT | `/:id/read` | Mark single notification as read |

**GET / — response data**
```json
{
  "notifications": [
    {
      "id": "uuid",
      "user_id": "uuid",
      "title": "Order Delivered!",
      "body": "Your parcel has been delivered successfully.",
      "data": "{\"order_id\":\"...\",\"type\":\"ORDER_DELIVERED\"}",
      "is_read": false,
      "created_at": "..."
    }
  ],
  "total": 7,
  "limit": 20,
  "offset": 0
}
```

**GET /unread-count — response data**
```json
{ "unread_count": 7 }
```

---

## Orders  `/api/orders`  (auth required)

| Method | Path | Role | Description |
|---|---|---|---|
| POST | `/` | customer | Create new order |
| GET | `/history` | customer | Order history — `?status=active\|completed&limit=10&offset=0` |
| GET | `/:order_id` | customer / rider | Get single order |
| GET | `/:order_id/rider-location` | customer | Rider's current GPS (REST fallback for WS) |
| GET | `/:order_id/events` | customer | Order lifecycle event timeline |
| POST | `/:order_id/claim` | rider | Claim an OPEN order |
| POST | `/:order_id/reject` | rider | Reject a direct batch offer |
| POST | `/:order_id/cancel` | customer | Cancel OPEN/CLAIMED order |
| POST | `/:order_id/rate` | customer | Rate rider after delivery |

**POST / — create order**
```json
// Request
{
  "pickup_lat": 23.7937,
  "pickup_lng": 90.4066,
  "drop_lat": 23.7800,
  "drop_lng": 90.4200,
  "parcel_type": "document",
  "weight": 0.5,
  "description": "Laptop bag",
  "payment_method": "COD",
  "pickup_address_id": "uuid (optional)",
  "drop_address_id": "uuid (optional)"
}

// Response data
{
  "id": "uuid",
  "customer_id": "uuid",
  "status": "OPEN",
  "distance_km": 2.04,
  "price": 64.5,
  "final_price": 64.5,
  "pickup_lat": 23.7937,
  "pickup_lng": 90.4066,
  "drop_lat": 23.78,
  "drop_lng": 90.42,
  "parcel_type": "document",
  "weight": 0.5,
  "description": "Laptop bag",
  "payment_method": "COD",
  "created_at": "...",
  "updated_at": "..."
}
```

`payment_method`: `"COD"` (cash) or `"digital"` (SSLCommerz)

**GET /:order_id — response data**

When OPEN/PICKED_UP (no partner location after delivery):
```json
{
  "order_id": "uuid",
  "status": "CLAIMED",
  "price": 64.5,
  "final_price": 64.5,
  "parcel_type": "document",
  "weight": 0.5,
  "description": "Laptop bag",
  "payment_method": "COD",
  "pickup_lat": 23.7937,
  "pickup_lng": 90.4066,
  "drop_lat": 23.78,
  "drop_lng": 90.42,
  "assigned_at": "...",
  "created_at": "...",
  "updated_at": "...",
  "eta_pickup_minutes": 4,    // only when status=CLAIMED — minutes until rider reaches pickup
  "eta_delivery_minutes": 11, // when status=CLAIMED or PICKED_UP — minutes until customer gets parcel
  "partner": {
    "id": "uuid",
    "name": "Flow Rider",
    "phone": "+8801999000001",
    "profile_photo": "",
    "rating": 5,
    "current_lat": 23.795,
    "current_lng": 90.407
  }
}
```

**GET /:order_id/rider-location — response data**
```json
{ "lat": 23.795, "lng": 90.407, "last_active_at": "..." }
```

**GET /:order_id/events — response data**
```json
[
  {
    "id": "uuid",
    "order_id": "uuid",
    "event_type": "CLAIMED",
    "actor_id": "uuid",
    "actor_type": "rider",
    "note": "Rider claimed the order from the marketplace.",
    "created_at": "..."
  },
  { "event_type": "PICKED_UP", ... },
  { "event_type": "DELIVERED", ... }
]
```

**GET /history — response data**
```json
{
  "orders": [
    {
      "order_id": "uuid",
      "status": "DELIVERED",
      "price": 64.5,
      "final_price": 64.5,
      "parcel_type": "document",
      "rider_rating": 5,
      "rider_review": "Super fast!",
      "partner": { "id": "...", "name": "...", "phone": "...", "rating": 5 },
      "created_at": "..."
    }
  ],
  "total": 10,
  "limit": 10,
  "offset": 0
}
```

**POST /:order_id/cancel — response data**
```json
{ "cancel_fee": 0 }
```
Fee is 0 if order was OPEN. Non-zero if cancelled after rider assigned and cancel window has passed.

**POST /:order_id/rate**
```json
// Request
{ "rating": 5, "review": "Fast delivery!" }
```

**Order statuses:** `OPEN` → `CLAIMED` → `PICKED_UP` → `DELIVERED` | `CANCELLED` | `EXPIRED`

---

## Rider  `/api/rider`  (rider auth required)

| Method | Path | Description |
|---|---|---|
| POST | `/apply-verification` | Submit KYC documents |
| GET | `/profile` | Get own rider profile |
| PUT | `/profile` | Update vehicle info |
| PUT | `/status` | Toggle online/offline |
| PUT | `/location` | Push GPS location update |
| GET | `/documents` | View own document statuses |
| PUT | `/documents/:doc_id` | Re-upload a rejected document |
| GET | `/orders/history` | Rider order history — `?status=active\|completed&limit=10&offset=0` |
| POST | `/orders/:order_id/pickup` | Confirm parcel pickup from sender |
| POST | `/orders/:order_id/generate-otp` | Generate 4-digit delivery OTP (sent to customer via SMS) |
| POST | `/orders/:order_id/verify-otp` | Verify OTP → marks order DELIVERED |
| POST | `/orders/:order_id/drop` | Emergency: abandon order (re-opens it) |
| GET | `/route` | Get active batch route |
| PUT | `/route/stops/:stop_id/arrive` | Mark route stop as arrived |
| GET | `/earnings` | Paginated earning history — `?limit=20&offset=0` |
| GET | `/earnings/summary` | Lifetime earning totals + wallet balance |

**POST /apply-verification**
```json
// Request
{
  "nid_number": "1234567890",
  "nid_file_url": "https://cdn.example.com/nid.jpg",
  "license_number": "DL-1234",
  "driving_license_file_url": "https://cdn.example.com/dl.jpg",
  "vehicle_info_file_url": "https://cdn.example.com/vehicle.jpg",
  "vehicle_type": "motorcycle",
  "brand": "Honda",
  "model": "CB150R",
  "plate_number": "DHAKA-12-3456",
  "fuel_type": "petrol"
}
```

**GET /profile — response data**
```json
{
  "rider_id": "uuid",
  "user_id": "uuid",
  "name": "Flow Rider",
  "phone": "+8801999000001",
  "email": "rider@x.com",
  "profile_photo": "",
  "is_online": true,
  "status": "online",
  "rating": 5,
  "total_deliveries": 2,
  "wallet_balance": 0,
  "total_earnings": 0,
  "verification_status": "verified",
  "role": "rider",
  "vehicle": {
    "type": "motorcycle",
    "brand": "Honda",
    "model": "CB150R",
    "plate_number": "DHAKA-12-3456",
    "fuel_type": "petrol"
  }
}
```

**PUT /status**
```json
// Request
{ "is_online": true }
// Returns 403 if rider is not verified
```

**PUT /location**
```json
// Request
{ "lat": 23.7937, "lng": 90.4066, "speed": 30, "heading": 180 }
```

**GET /documents — response data**
```json
[
  {
    "id": "uuid",
    "user_id": "uuid",
    "type": "NID",
    "file_url": "https://...",
    "document_number": "1234567890",
    "status": "approved",
    "created_at": "..."
  },
  { "type": "DrivingLicense", "status": "approved", ... },
  { "type": "VehicleInfo", "status": "pending", ... }
]
```

**POST /orders/:order_id/verify-otp**
```json
// Request
{ "otp": "1234" }
```

**GET /earnings — response data**
```json
{
  "earnings": [
    {
      "id": "uuid",
      "order_id": "uuid",
      "base_amount": 64.5,
      "platform_fee": 12.9,
      "net_earnings": 51.6,
      "status": "settled",
      "earned_at": "2026-07-08T14:22:00Z"
    }
  ],
  "total": 12,
  "limit": 20,
  "offset": 0
}
```

**GET /earnings/summary — response data**
```json
{
  "total_gross_bdt": 5000,
  "total_platform_fee": 1000,
  "total_net_bdt": 4000,
  "wallet_balance": 3200
}
```
- `total_gross_bdt` — sum of all order prices before fee deduction
- `total_platform_fee` — platform's share (default 20%, admin-configurable via `platform_fee_percent`)
- `total_net_bdt` — what the rider actually earned
- `wallet_balance` — current wallet balance (increases with each delivery, not yet withdrawn)

---

## Admin  `/api/admin`  (admin auth required)

| Method | Path | Description |
|---|---|---|
| GET | `/riders/pending` | List riders pending KYC (with documents) |
| PUT | `/riders/:id/documents/:doc_id` | Approve/reject a document |
| PUT | `/riders/:id/verify` | Set rider verification status |
| GET | `/users` | List users — `?role=&status=&verification_status=&search=&limit=&offset=` |
| GET | `/users/:id` | Get user detail |
| PUT | `/users/:id/status` | Suspend/activate user |
| GET | `/configs` | Get all system config key-values |
| PUT | `/configs/:key` | Update a config value |
| GET | `/orders/:order_id/location-history` | Rider GPS trail for an order |
| GET | `/analytics/overview` | Platform stats snapshot |
| GET | `/analytics/orders-timeseries` | Daily chart — `?days=7` (max 90) |
| GET | `/analytics/top-riders` | Top riders by deliveries — `?limit=10` |
| GET | `/audit-logs` | Admin action log — `?admin_id=&action=&target_type=&target_id=&limit=&offset=` |

**PUT /riders/:id/documents/:doc_id**
```json
// Request
{ "status": "approved" }
// status: "approved" | "rejected"
```

**PUT /riders/:id/verify**
```json
// Request
{ "status": "verified" }
// status: "verified" | "rejected"
```

**PUT /users/:id/status**
```json
// Request
{ "status": "suspended" }
// status: "active" | "suspended"
```

**GET /users — response data**
```json
{
  "users": [
    {
      "id": "uuid",
      "name": "Flow Rider",
      "phone": "+8801999000001",
      "email": "rider@x.com",
      "role": "rider",
      "status": "active",
      "verification_status": "verified",
      "created_at": "..."
    }
  ],
  "total": 23,
  "limit": 10,
  "offset": 0
}
```

**GET /riders/pending — response data**

Same as users list but each item includes:
```json
"documents": [
  { "id": "uuid", "type": "NID", "file_url": "...", "document_number": "...", "status": "pending" },
  { "type": "DrivingLicense", ... },
  { "type": "VehicleInfo", ... }
]
```

**GET /configs — response data**
```json
{
  "base_fare_bdt": "40",
  "per_km_rate_bdt": "12",
  "cancel_window_minutes": "2",
  "cancel_fee_bdt": "20",
  "max_cancels_per_week": "3",
  "max_concurrent_orders": "5",
  "route_proximity_meters": "500"
}
```

**PUT /configs/:key**
```json
// Request
{ "value": "50" }

// Response data
{ "key": "base_fare_bdt", "value": "50" }
```

**Configurable keys:**

| Key | Default | Description |
|---|---|---|
| `base_fare_bdt` | 40 | Base fare for every order (BDT) |
| `per_km_rate_bdt` | 12 | Per km charge added to base fare (BDT) |
| `cancel_window_minutes` | 2 | Minutes after claiming within which cancel is fee-free |
| `cancel_fee_bdt` | 20 | Cancellation fee after window expires (BDT) |
| `max_cancels_per_week` | 3 | Max fee-free cancellations per customer per week |
| `max_concurrent_orders` | 5 | Max simultaneous active orders per rider |
| `route_proximity_meters` | 500 | Batch route proximity threshold (meters) |
| `avg_speed_kmh` | 20 | Average city speed used for ETA calculation (km/h) |
| `platform_fee_percent` | 20 | Platform's cut of each delivery (%), rider gets the rest |

**GET /analytics/overview — response data**
```json
{
  "total_customers": 28,
  "total_riders": 23,
  "total_admins": 6,
  "riders_online_now": 9,
  "riders_verified": 11,
  "riders_pending_verification": 9,
  "orders_open": 0,
  "orders_claimed": 4,
  "orders_picked_up": 2,
  "orders_delivered": 13,
  "orders_cancelled": 2,
  "orders_expired": 36,
  "total_revenue": 129,
  "revenue_today": 64.5
}
```

**GET /analytics/orders-timeseries — response data**
```json
[
  {
    "date": "2026-07-02",
    "created": 4,
    "delivered": 1,
    "cancelled": 0,
    "expired": 3,
    "revenue": 64.5
  }
]
```

**GET /analytics/top-riders — response data**
```json
[
  { "rider_id": "uuid", "name": "...", "phone": "...", "total_deliveries": 4, "rating": 5 }
]
```

**GET /audit-logs — response data**
```json
{
  "logs": [
    {
      "id": "uuid",
      "admin_id": "uuid",
      "action": "verify_rider",
      "target_type": "user",
      "target_id": "uuid",
      "before_value": "pending",
      "after_value": "verified",
      "created_at": "...",
      "admin": { "id": "...", "name": "Flow Admin", "phone": "...", "role": "admin" }
    }
  ],
  "total": 7,
  "limit": 20,
  "offset": 0
}
```

---

## Payments

| Method | Path | Auth | Description |
|---|---|---|---|
| POST | `/api/orders/:order_id/pay` | ✓ customer | Initiate SSLCommerz payment |
| GET | `/api/orders/:order_id/payment` | ✓ customer | Get payment status for order |
| POST | `/api/payments/ipn` | — (SSLCommerz) | IPN callback — validates and marks PAID |
| POST | `/api/payments/success` | — (SSLCommerz) | Browser redirect after successful payment |
| POST | `/api/payments/fail` | — (SSLCommerz) | Browser redirect after failed payment |
| POST | `/api/payments/cancel` | — (SSLCommerz) | Browser redirect when user cancels |

**Payment statuses:** `NONE` (COD) | `PENDING` → `PAID` | `FAILED` | `CANCELLED` | `COLLECTED` (COD after delivery)

**COD flow:** No payment API needed. Rider collects cash at the door. On `POST /rider/orders/:id/verify-otp`, the backend automatically credits the rider's wallet (80% of order price) and records a `COLLECTED` payment. Admin configures the split via `platform_fee_percent`.

Only the SSLCommerz flow below is needed for `payment_method: "digital"` orders.

**POST /api/orders/:id/pay — response data**
```json
{ "payment_url": "https://sandbox.sslcommerz.com/EasyCheckOut/..." }
```
Redirect the customer to this URL to complete payment on the SSLCommerz hosted page.

**GET /api/orders/:id/payment — response data**
```json
{
  "id": "uuid",
  "order_id": "uuid",
  "method": "sslcommerz",
  "amount": 64.5,
  "status": "PENDING",
  "gateway_tran_id": "IDG-uuid",
  "val_id": "...",
  "gateway_card_type": "VISA-Dutch Bangla",
  "paid_at": "...",
  "created_at": "..."
}
```

**Payment statuses:** `PENDING` → `PAID` | `FAILED` | `CANCELLED`

**Payment flow:**
```
Customer: POST /api/orders/:id/pay
  → { payment_url }
  → redirect to SSLCommerz hosted page

Customer pays on SSLCommerz page
  → SSLCommerz POSTs to /api/payments/ipn (server-to-server)
  → backend validates with SSLCommerz API → status = PAID
  → SSLCommerz redirects browser to /api/payments/success
```

> For local testing, SSLCommerz IPN cannot reach `localhost`. The `/success` redirect also validates the payment, so it works locally. In production set `APP_BASE_URL` to your real server URL.

---

## WebSocket

| Path | Auth | Description |
|---|---|---|
| GET `/api/ws-ticket` | ✓ | Get a short-lived one-time ticket |
| GET `/ws/connect?ticket=<ticket>` | — | Open WebSocket connection |

**Client → Server**
```json
{ "type": "UPDATE_LOCATION", "payload": { "lat": 23.79, "lng": 90.40, "speed": 30, "heading": 180, "order_id": "uuid" } }
{ "type": "PING" }
```

**Server → Client**

| Event | Who | Payload |
|---|---|---|
| `NEW_ORDER` | all online riders (broadcast) | order fields: `order_id`, `pickup_lat/lng`, `drop_lat/lng`, `price`, `parcel_type`, `payment_method` |
| `ORDER_OFFER` | specific rider (batch match) | same as `NEW_ORDER` |
| `ORDER_CLAIMED` | all riders (broadcast) | `{ "order_id": "uuid" }` — remove from available list |
| `ORDER_CLAIMED_BY_RIDER` | customer | `{ "order_id": "uuid" }` — rider accepted, show tracking UI |
| `ORDER_PICKED_UP` | customer | `{ "order_id": "uuid" }` — parcel in transit |
| `ORDER_DELIVERED` | customer | `{ "order_id": "uuid" }` — delivery complete |
| `ORDER_CANCELLED` | customer and assigned rider | `{ "order_id": "uuid" }` |
| `DELIVERY_OTP_GENERATED` | customer | `{ "order_id": "uuid", "otp": "1234" }` — show OTP to customer |
| `RIDER_LOCATION_UPDATE` | customer | `{ "order_id": "uuid", "lat": 23.79, "lng": 90.40, "speed": 30, "heading": 180, "eta_pickup_minutes": 4, "eta_delivery_minutes": 11 }` |
| `OFFER_EXPIRED` | rider | `{ "order_id": "uuid" }` — offer timed out, remove from UI |
| `PONG` | sender | — |

```json
// Example RIDER_LOCATION_UPDATE
{
  "type": "RIDER_LOCATION_UPDATE",
  "payload": {
    "order_id": "uuid",
    "lat": 23.795,
    "lng": 90.407,
    "speed": 28,
    "heading": 135,
    "eta_pickup_minutes": 4,
    "eta_delivery_minutes": 11
  }
}
```

`eta_pickup_minutes` and `eta_delivery_minutes` are present only when a rider has an active order. Update the countdown UI on every `RIDER_LOCATION_UPDATE` ping.
