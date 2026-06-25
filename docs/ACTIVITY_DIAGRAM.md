# Activity Diagram — Full Order Lifecycle (A-Z)

Renders directly on GitHub (Mermaid). Covers onboarding through delivery, including the
dispatch/batching decision tree, alternate paths (cancel/drop/expire), and admin actions.

```mermaid
flowchart TD
    %% ── 1. Onboarding ──────────────────────────────────────────────
    A1[Signup: customer / rider / admin] --> A2[OTP sent — SMS or console in dev, stored in Redis 10min]
    A2 --> A3[Verify OTP] --> A4[JWT access + refresh token issued]
    A4 -->|role = rider| A5[POST apply-verification: NID, license, vehicle]
    A5 --> A6[Rider + Vehicle + Documents rows created, verification_status = pending]
    A6 --> A7{Admin reviews documents}
    A7 -->|approve| A8[verification_status = verified]
    A7 -->|reject| A9[verification_status = rejected]

    %% ── 2. Rider goes online ───────────────────────────────────────
    A8 --> B1[PUT rider/profile is_online = true]
    B1 --> B2[Connect WS /ws/connect with JWT]
    B2 --> B3[riders.is_online = true — indexed column]

    %% ── 3. Order created ───────────────────────────────────────────
    C1[Customer POST /orders] --> C2[Order row created, status = OPEN]
    C2 --> C3[dispatchNewOrder]

    %% ── 4. Dispatch decision ───────────────────────────────────────
    C3 --> D1[GetOnlineRouteDistances — one PostGIS query:\nis_online index + GiST + ST_Distance/ST_MakeLine]
    D1 --> D2{Best-fit busy rider within\nroute_proximity_meters?}
    D2 -->|Yes| D3[offerOrderToRider: directed ORDER_OFFER, 20s timer]
    D3 --> D4{Rider accepts, rejects,\nor times out?}
    D4 -->|Accept = claim| E1
    D4 -->|Reject or timeout| D5[broadcastToMarketplace]
    D2 -->|No busy candidate| D5

    D5 --> D6[Send NEW_ORDER: busy-eligible riders\n+ idle riders within 2km]
    D6 --> D7{Claimed within 15s?}
    D7 -->|No| D8[Expand: idle riders 2km-4km ring]
    D8 --> D9{Claimed within 15s?}
    D9 -->|No| D10[Expand: idle riders 4km-6km ring]
    D10 --> D11{Claimed?}
    D11 -->|No| D12[Stop expanding — capped at 6km.\nLeave it to the 15min expiry worker.]
    D7 -->|Yes| E1
    D9 -->|Yes| E1
    D11 -->|Yes| E1

    %% ── 5. Claim (atomic, race-free) ───────────────────────────────
    E1[POST orders/:id/claim] --> E2[pg_advisory_xact_lock per rider —\nserializes that rider's own concurrent claims]
    E2 --> E3["SELECT ... WHERE status='OPEN' FOR UPDATE SKIP LOCKED —\nloser sees 0 rows instantly, never waits"]
    E3 --> E4{max_concurrent_orders\nlimit ok?}
    E4 -->|No| E5[409: limit reached]
    E4 -->|Yes| E6[status = CLAIMED, OrderClaim row created]
    E6 --> E7[upsertRouteStops: append PICKUP+DROP\nto rider's active Route]
    E7 --> E8[WS to customer: ORDER_CLAIMED_BY_RIDER]
    E8 --> E9[Broadcast ORDER_CLAIMED to other riders\n— removes it from their feed]

    %% ── 6. Pickup ───────────────────────────────────────────────────
    E9 --> F1[POST rider/orders/:id/pickup]
    F1 --> F2[status = PICKED_UP]
    F2 --> F3[RouteStop type=PICKUP marked ARRIVED]
    F3 --> F4[WS to customer: ORDER_PICKED_UP]

    %% ── 7. Delivery OTP ─────────────────────────────────────────────
    F4 --> G1[POST .../generate-otp]
    G1 --> G2[4-digit OTP -> Redis, 10min TTL]
    G2 --> G3[SMS + WS to customer: DELIVERY_OTP_GENERATED]
    G3 --> G4[POST .../verify-otp with code from customer]
    G4 --> G5{OTP matches Redis value?}
    G5 -->|No| G6[400: incorrect OTP]
    G5 -->|Yes — one-time use, deleted on match| G7[status = DELIVERED\nrider.total_deliveries++]
    G7 --> G8[RouteStop type=DROP marked ARRIVED]
    G8 --> G9{Rider has other\nactive orders?}
    G9 -->|No| G10[Route status = COMPLETED]
    G9 -->|Yes| G11[Route stays ACTIVE]
    G10 --> G12[WS to customer: ORDER_DELIVERED]
    G11 --> G12

    %% ── 8. Rating ───────────────────────────────────────────────────
    G12 --> H1[POST orders/:id/rate]
    H1 --> H2[rider.Rating recalculated from all ratings]

    %% ── Throughout the delivery (parallel) ─────────────────────────
    F1 -.-> I1[Rider sends UPDATE_LOCATION ws ping]
    I1 --> I2[riders.current_lat/lng + current_location updated]
    I2 --> I3{order_id attached\nto the ping?}
    I3 -->|Yes| I4[Append row to rider_locations\n— GPS audit trail]
    I4 --> I5[Forward RIDER_LOCATION_UPDATE to customer]
    I3 -->|No - idle ping| I6[current position updated only,\nno history row]

    %% ── Alternate paths ─────────────────────────────────────────────
    C2 -.-> J1[Customer cancels — only while OPEN]
    J1 --> J2[status = CANCELLED\nbroadcast ORDER_CANCELLED to riders]

    E6 -.-> J3[Rider drops — only while CLAIMED,\nbefore pickup]
    J3 --> J4[Claim deleted, status back to OPEN\nRouteStops removed -> re-dispatchNewOrder]

    C2 -.-> J5[15 minutes pass, still OPEN\n— StartTimeoutWorker, ticks every 1min]
    J5 --> J6[status = EXPIRED\nWS to customer: ORDER_EXPIRED]

    %% ── Admin ───────────────────────────────────────────────────────
    K1[GET admin/riders/pending] --> K2[PUT verify: approve / reject rider]
    K3[GET/PUT admin/configs] --> K4[max_concurrent_orders,\nroute_proximity_meters]
    K5[GET admin/orders/:id/location-history] --> K6[Full GPS trail for a delivery\n— dispute / audit]
```

## Legend

- **Solid arrows** — the main happy-path sequence.
- **Dashed arrows** — branches that can happen *instead of* or *alongside* the main path (cancel, drop, expiry, location pings).
- Box labels reference the actual handler/service code where useful (e.g. `dispatchNewOrder`, `upsertRouteStops`) — see [README.md](../README.md) for the matching API table and prose explanation of each step.
