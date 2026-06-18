# 🚀 Instant Delivery — Go Backend

A production-ready instant delivery platform backend built with **Go**, featuring real-time order dispatch via WebSocket, OTP-based delivery verification, rider management, and payment integration.

---

## 🧱 Tech Stack

| Layer | Technology |
|---|---|
| Language | Go 1.26 |
| Web Framework | Gin |
| ORM | GORM |
| Database | PostgreSQL (pgx/v5) |
| Cache / OTP Store | Redis |
| Auth | JWT (golang-jwt/v5) |
| Real-time | WebSocket (nhooyr.io/websocket) |
| SMS (OTP) | Twilio |
| Payment | bKash |
| Config | godotenv |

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
| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/api/user/auth/signup` | Register — creates unverified account & sends OTP to phone |
| POST | `/api/user/auth/verify-phone` | Submit OTP → activates account & returns JWT tokens |
| POST | `/api/user/auth/login` | Login & get JWT |
| POST | `/api/user/auth/refresh` | Refresh access token |

### 👤 User (Protected)
| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/api/user/me` | Get current user profile |
| PUT | `/api/user/me` | Update profile |

### 🛵 Rider (Protected)
| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/api/rider/apply-verification` | Submit verification documents |
| POST | `/api/rider/orders/:order_id/pickup` | Confirm parcel pickup |
| POST | `/api/rider/orders/:order_id/generate-otp` | Generate delivery OTP |
| POST | `/api/rider/orders/:order_id/verify-otp` | Verify delivery OTP |

### 📦 Orders (Protected)
| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/api/orders` | Create a new order |
| POST | `/api/orders/:order_id/claim` | Rider claims an order |

### 🛡️ Admin (Protected)
| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/api/admin/riders/pending` | List riders pending verification |
| PUT | `/api/admin/riders/:id/documents/:doc_id` | Review a document |
| PUT | `/api/admin/riders/:id/verify` | Approve/reject a rider |

### 🔴 WebSocket
| Protocol | Endpoint | Description |
|----------|----------|-------------|
| WS | `/ws/rider` | Live order feed for riders (auth via header) |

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
Create a `.env` file (see `.env.example`):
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
```

### 4. Run
```bash
go run cmd/api/main.go
```

Server starts at: `http://localhost:8080`

---

## 🔑 Authentication

All protected routes require a Bearer token in the `Authorization` header:

```
Authorization: Bearer <access_token>
```

JWT tokens are issued on login. Use the `/refresh` endpoint to get a new access token.

---

## 📡 WebSocket — Live Order Feed

Riders connect via WebSocket to receive real-time order notifications.

**Endpoint:** `ws://localhost:8080/ws/rider`

Token is passed in the `Authorization` **header** — never in the URL (query params are logged by servers and proxies).

```dart
// Flutter (dart:io)
final socket = await WebSocket.connect(
  'ws://host/ws/rider',
  headers: {'Authorization': 'Bearer $accessToken'},
);
```

```javascript
// Browser (if needed) — use a ticket-based approach since browsers
// do not support custom headers on WebSocket connections.
// 1. GET /api/ws-ticket  → { ticket: "short-lived-token" }
// 2. ws://host/ws/rider?ticket=<ticket>  (ticket expires in 30s)
```

Once connected, the server pushes new orders as JSON:
```json
{
  "type": "new_order",
  "payload": { "order_id": "...", "pickup_lat": 23.8, "pickup_lng": 90.4, ... }
}
```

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

- [ ] Real-time rider location tracking
- [ ] Surge pricing zones
- [ ] Promo code system
- [ ] bKash payment integration
- [ ] In-app chat (Customer ↔ Rider)
- [ ] Admin dashboard APIs
- [ ] Route optimization

---

## 👨‍💻 Author

**Abdullah Al Abid**
GitHub: [@abidvai](https://github.com/abidvai)
