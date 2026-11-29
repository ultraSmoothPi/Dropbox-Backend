# Smart Dropbox Backend

Go API for the Smart Dropbox dashboard. It provides JWT authentication, account registration with avatar uploads, MQTT message ingestion, and a live debug stream.

## Local development

Requirements: Go 1.27+ and Docker Compose.

```sh
cp .env.example .env
docker compose up -d
go run .
```

The API listens on `http://localhost:8080`. SeaweedFS runs in Compose for avatar storage. MQTT ingestion is disabled when `MQTT_BROKER_URL` is empty.

| Endpoint | Purpose |
|---|---|
| `GET /livez` | Process liveness |
| `GET /readyz` | Database readiness |
| `POST /api/v1/auth/register` | Create account using multipart fields `username`, `email`, `password`, `avatar` |
| `POST /api/v1/auth/login` | Authenticate and set the JWT session cookie |
| `POST /api/v1/auth/logout` | Clear the session cookie |
| `GET /api/v1/auth/session` | Return the authenticated user |
| `PATCH /api/v1/auth/profile` | Update the authenticated user's username and/or avatar (multipart) |
| `GET /api/v1/debug/messages?limit=&topic=&search=` | Query stored MQTT messages |
| `GET /api/v1/debug/messages/stream` | Receive live messages over SSE |

Debug endpoints require the JWT session cookie or a bearer token. Registration accepts JPEG, PNG, and GIF avatars up to 5 MB. Passwords are stored as bcrypt hashes.

## Layers

```text
primary adapters (HTTP, MQTT)
          ↓
       services
          ↓
     repositories
          ↓
secondary adapters (GORM/Postgres, SeaweedFS)
```

HTTP and MQTT adapters call services. Services own validation and application logic. Repositories operate on models and map to GORM DAO structs or SeaweedFS storage. DTOs define HTTP request and response formats. GORM schemas live under `internal/adapters/secondary/gorm/dao`.

`internal/di/provider.go` defines Wire providers; `wire_gen.go` is generated. After changing providers, run:

```sh
go generate ./internal/di
go build ./...
```

## Configuration

See `.env.example` for database, JWT, SeaweedFS, HTTP, and optional MQTT settings. Production must set `JWT_SECRET` to a stable random value of at least 32 characters and run behind HTTPS.
