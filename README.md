# Smart Dropbox — Backend

The server for the Smart Dropbox term project (2110575 IoT Systems). It receives data from the
dropbox (Raspberry Pi gateway + ESP32-S3), stores it, and serves the web frontend.

- Language: **Go** · Web framework: **Fiber** · Database: **PostgreSQL + TimescaleDB** (via **GORM**)
- Message queue: **MQTT** (TLS broker run by the infra teammate)
- Production: `https://api.captainistz.me` — deployed automatically on every push to `main`

> **Status (2026-11-28):** skeleton working — config, database connection, health checks,
> metrics. Parcels, users, MQTT and the dashboard are planned (see [Roadmap](#roadmap)).

---

## 1. How to run it locally

### What you need (once)

| Tool | Why | Install |
|---|---|---|
| Go 1.27+ | compiles and runs the backend | `winget install GoLang.Go` |
| Docker Desktop | runs the database on your machine | docker.com |

### Every time

```powershell
docker compose up -d   # 1. start the local database (TimescaleDB) in the background
go run .               # 2. build and start the backend (Ctrl+C to stop)
```

The first time, copy `.env.example` to `.env` and set `DB_PASSWORD=local-dev-only` (the password
used in `docker-compose.yml`). `.env` is never committed.

### Check that it works

| URL | What it tells you | Expected |
|---|---|---|
| http://localhost:8080/livez | is the process running? | `200 {"data":{"status":"ok"}}` |
| http://localhost:8080/readyz | can it reach the database? | `200` ok, or `503` if the DB is down |
| http://localhost:2112/metrics | Prometheus metrics (memory, CPU, …) | a long text list |

### Useful commands

| Command | What it does |
|---|---|
| `go run .` | build and run |
| `go build ./...` | compile only — prints nothing if OK |
| `go vet ./...` | look for common mistakes |
| `go generate ./...` | re-run **Wire** after changing `internal/di/provider.go` |
| `gofmt -w .` | format code in the standard Go style |
| `docker compose down` | stop the database (data kept) |
| `docker compose down -v` | stop it **and delete all local data** |

### Settings (`.env`)

| Variable | Meaning | Local value |
|---|---|---|
| `ENV` | `local` loads `.env`; `prod` reads real environment variables only | `local` |
| `DEBUG` | `true` = more detailed logs | `true` |
| `HTTP_PORT` | API port | `8080` |
| `METRIC_PORT` | metrics port | `2112` |
| `DB_HOST`, `DB_PORT`, `DB_USERNAME`, `DB_PASSWORD`, `DB_NAME`, `DB_SSLMODE` | database connection | see `docker-compose.yml` |

In production these come from `/srv/smart-dropbox/secrets/backend.env` on the VPS (managed by the
infra teammate), never from the repository.

---

## 2. System architecture

```mermaid
flowchart LR
    subgraph Box["Dropbox (dropbox-001)"]
        ESP["ESP32-S3<br/>ultrasonic, solenoid lock"]
        PI["Raspberry Pi (gateway)<br/>camera, LCD"]
        ESP -- USB serial --> PI
    end

    BROKER[("MQTT broker<br/>TLS :8883")]
    API["Backend (this repo)<br/>api.captainistz.me"]
    DB[("TimescaleDB<br/>users, parcels, logs,<br/>sensor history")]
    FE["Frontend (Next.js)<br/>cloud.captainistz.me"]
    NOTI["Notification service<br/>(LINE — teammate)"]

    PI -- "sensors, events, status" --> BROKER
    PI -- "HTTPS: verify QR" --> API
    BROKER -- subscribe --> API
    API -- "commands" --> BROKER
    API -- "alerts" --> BROKER
    BROKER -- "alerts" --> NOTI
    API <--> DB
    FE -- "HTTPS + WebSocket" --> API
```

**Why two ways of talking to the box?**

- **HTTP** when the Pi needs an immediate yes/no answer — verifying a scanned QR code.
- **MQTT** for everything that flows continuously or one-way — sensor readings, events,
  online/offline status, commands to the box, and alerts. MQTT keeps one connection open, works
  behind any home router, and tells us automatically when the box goes offline ("last will").

**Why one database?** TimescaleDB *is* PostgreSQL with time-series features added, so normal
tables (users, parcels) and time-series tables (sensor readings) live in one database. Updating a
parcel's status and making sure a QR code can only be used once need a normal relational
database; a pure time-series database like InfluxDB cannot guarantee that.

---

## 3. Code architecture

### Layers

Every feature is split into the same layers. A request goes **down** through them and the answer
comes back **up**:

```mermaid
flowchart TB
    R["Router<br/>which URL → which handler"] --> H
    H["Handler<br/>read request, send JSON response"] --> S
    S["Service<br/>business rules<br/>(e.g. 'a QR code works only once')"] --> RE
    RE["Repository<br/>SQL / database access"] --> DB[(Database)]
```

Why split it? Each piece is small, and you can change one layer (e.g. the database) without touching
the others. The rule: **a layer only calls the layer directly below it.**

### Folder map

```
main.go                          start everything, wait for Ctrl+C, shut down cleanly
internal/
  config/                        reads settings from .env / environment variables
  logger/                        log format and level
  di/                            Wire dependency injection — builds the whole app at startup
    provider.go                    list of "providers" (constructor functions) — EDIT THIS
    wire_gen.go                    generated by `go generate` — DO NOT EDIT
  adapters/
    primary/                     things that call INTO the backend
      http/                        Fiber web server
        router.go                    URL → handler table
        handlers/                    one file per feature
        dto/                         JSON request/response shapes
      metric/                      Prometheus /metrics server
    secondary/                   things the backend calls OUT to
      gorm/                        database connection
  services/                      business logic
  repositories/                  database queries
docker-compose.yml               local TimescaleDB
Dockerfile                       how the production image is built
.github/workflows/deploy.yml     test → build image → deploy to VPS on every push to main
```

### What happens at startup

1. `main.go` calls `di.InitializeApp()`.
2. **Wire** (generated code in `wire_gen.go`) creates every part in the right order:
   config → logger → database connection → repositories → services → handlers → router →
   HTTP server and metrics server. Each part receives what it needs as a parameter — nothing is
   global. This is called **dependency injection**.
3. Two **goroutines** (Go's lightweight background tasks) start the API server (`:8080`) and the
   metrics server (`:2112`).
4. `main` waits. On Ctrl+C (or `SIGTERM` from Docker) it runs the cleanup functions: close the
   servers, then close the database connection.

### What happens on a request — example `GET /readyz`

1. **Router** matches `/readyz` → `GeneralHandler.Readiness`.
2. **Handler** calls `generalService.Readiness(ctx)`.
3. **Service** calls `generalRepository.Readiness(ctx)`.
4. **Repository** pings Postgres.
5. Back up: no error → handler returns `{status: "ok"}` → `handlerWrapper` sends
   `{"data":{"status":"ok"}}`. An error → handler returns `503` → the **error handler** in
   `fiber.go` sends `{"message":"database is not reachable"}`.

**Response format used by every endpoint**

```json
// success                          // error
{ "data": { ... } }                 { "message": "what went wrong" }
```

### Adding a new feature (the recipe)

1. `dto/` — define the JSON shapes.
2. `repositories/` — database queries (interface + implementation).
3. `services/` — the rules.
4. `handlers/` — read the request, call the service.
5. `router.go` — add the URL.
6. `di/provider.go` — add the new constructors, then run `go generate ./...`.

---

## 4. How it will work (planned)

### Parcel lifecycle

```mermaid
stateDiagram-v2
    [*] --> pending: resident creates parcel (gets QR)
    pending --> delivered: courier scans QR, parcel detected
    pending --> cancelled: resident cancels
    pending --> expired: not delivered in time
    delivered --> picked_up: owner takes it out
    picked_up --> [*]
```

A QR code holds the **parcel ID**. It is accepted only while the parcel is `pending`, and the
database marks it used in a single atomic step, so the same code can never open the box twice.

> **Open question:** how the owner opens the secure floor for pick-up (app button → MQTT command,
> owner QR code, or physical key).

### Delivery, step by step

```mermaid
sequenceDiagram
    participant R as Resident (frontend)
    participant API as Backend
    participant Pi as Raspberry Pi
    participant B as MQTT broker

    R->>API: POST /parcels
    API-->>R: parcel ID → shown as QR
    Pi->>API: POST /device/parcels/verify (scanned ID)
    API-->>Pi: OK (parcel → in progress) / rejected
    Pi->>B: events: door opened, door closed, parcel detected
    B->>API: events
    API->>API: parcel → delivered, write log
    API->>B: alerts: "parcel delivered"
    Note over B: notification service (LINE) picks up alerts
```

### Planned MQTT topics

| Topic | Direction | Purpose |
|---|---|---|
| `dropbox/{box_id}/sensors/{node\|gateway}/{sensor}` | box → backend | sensor readings, stored as time-series (`node` = ESP32, `gateway` = Pi) |
| `dropbox/{box_id}/events` | box → backend | door opened/closed, parcel detected, tamper, QR rejected |
| `dropbox/{box_id}/status` | box → backend | `online` / `offline` (MQTT "last will", retained) |
| `dropbox/{box_id}/commands` | backend → box | e.g. unlock for pick-up |
| `dropbox/{box_id}/alerts` | backend → notification service | delivered, no parcel found, tamper |

### Planned HTTP API (`/api/v1`)

| Frontend page | Endpoints |
|---|---|
| Login / user menu | `POST /auth/register`, `POST /auth/login`, `GET /me` |
| Dashboard | `GET /dashboard`, `GET /dashboard/sensors?sensor=&from=&to=`, `WS /ws` (live) |
| Parcel | `POST /parcels`, `GET /parcels`, `GET /parcels/:id`, `DELETE /parcels/:id` |
| Logs | `GET /logs?type=&from=&to=` |
| Dropbox | `GET /dropboxes`, `GET /dropboxes/:id` |
| Pi only (box token) | `POST /device/parcels/verify` |

**Out of scope for this repo:** LINE notifications and AI image analysis (handled by teammates).

---

## Roadmap

- [x] Local dev setup (`docker-compose.yml`, `.env`)
- [x] Database connection, real health checks, metrics server, JSON errors
- [ ] Database tables (migrations) + enable TimescaleDB
- [ ] Users and login
- [ ] Parcels + QR verification
- [ ] MQTT: receive sensors/events/status, publish alerts/commands
- [ ] Logs, dashboard, live WebSocket
- [ ] API + MQTT contract document for the frontend and Pi developers

## Deployment

Every push to `main` runs tests, builds a Docker image, and deploys it to the VPS.

> **Before pushing:** the backend now connects to the database at startup and **exits if it
> can't**. The production database must exist and its `DB_*` settings must be in the VPS secrets
> file first, or the live API will go down.
