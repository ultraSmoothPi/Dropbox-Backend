# Smart Dropbox Backend

Go API for the Smart Dropbox dashboard. It provides JWT authentication, account registration with avatar uploads, MQTT message ingestion, and a live debug stream.

## Local development

Requirements: Go 1.27+ and Docker Compose.

```sh
cp .env.example .env
docker compose up -d
go run .
```

The API listens on `http://localhost:8080`. SeaweedFS and TimescaleDB run in Compose. MQTT ingestion is disabled when `MQTT_BROKER_URL` is empty.

| Endpoint | Purpose |
|---|---|
| `GET /livez` | Process liveness |
| `GET /readyz` | Database readiness |
| `POST /api/v1/auth/register` | Create account using multipart fields `username`, `email`, `password`, `avatar` |
| `POST /api/v1/auth/login` | Authenticate and set the JWT session cookie |
| `POST /api/v1/auth/logout` | Clear the session cookie |
| `GET /api/v1/auth/session` | Return the authenticated user |
| `PATCH /api/v1/auth/profile` | Update the authenticated user's username and/or avatar (multipart) |
| `POST /api/v1/line/link` | Start LINE add-friend and account-link flow |
| `GET /api/v1/line/link` | Check whether LINE is linked |
| `DELETE /api/v1/line/link` | Unlink LINE |
| `POST /api/v1/line/webhook` | Receive signed LINE Messaging API events |
| `GET /api/v1/debug/messages?limit=&topic=&search=` | Query stored MQTT messages |
| `GET /api/v1/debug/messages/stream` | Receive live messages over SSE |
| `GET /api/v1/dropboxes` | List the authenticated user's drop boxes |
| `POST /api/v1/dropboxes` | Create a drop box |
| `POST /api/v1/dropboxes/:id/onboard` | Start device onboarding and return a claim token |
| `POST /api/v1/devices/claim` | Claim a device with a one-time token + CSR; returns the device certificate and `deviceApiToken` |
| `GET /api/v1/parcels` | List the authenticated user's parcels |
| `POST /api/v1/parcels` | Add a parcel (`{ "trackingId": "TRK-1001", "description": "", "carrier": "" }`) |
| `PATCH /api/v1/parcels/:id` | Change description/carrier any time; change tracking number only while waiting |
| `DELETE /api/v1/parcels/:id` | Delete a parcel while it is waiting |
| `POST /api/v1/gateway/parcels/check` | Read-only tracking-ID validation; returns `valid` and current status |
| `POST /api/v1/gateway/parcels/status` | Gateway sets `complete` or `fail` for a waiting parcel |

Debug, drop box and parcel endpoints require the JWT session cookie or a bearer token. Gateway endpoints require a claimed device token: send `Authorization: Bearer <deviceApiToken>` (issued once by `/api/v1/devices/claim`). Gateway checks do not modify data; status is changed only by the gateway status endpoint. Registration accepts JPEG, PNG, and GIF avatars up to 5 MB. Passwords are stored as bcrypt hashes.

LINE linking uses the Messaging API account-link feature. Set `LINE_CHANNEL_ACCESS_TOKEN`, `LINE_CHANNEL_SECRET`, and `LINE_BOT_BASIC_ID` in the backend environment. Set the channel webhook URL to `https://<api-host>/api/v1/line/webhook` and enable webhooks. The profile page provides an add-friend chat QR with a one-time code; after the user sends it, the bot sends the official LINE account-link URL. Webhook signatures are verified before processing. Users can unlink LINE from the profile page.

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


## Local intrusion detection test

Install the local webcam and QR dependencies, then run the simulator:

```sh
cd dropbox-iot
python3 -m venv .venv
. .venv/bin/activate
pip install '.[local]'
dropbox-iot --simulate-pi
```

The computer webcam scans the dashboard claim QR and then runs motion detection. The client connects to MQTT with mTLS and uploads event images when motion is detected. Set `DROPBOX_CAMERA_INDEX` to choose another camera. Move in front of the camera to trigger an event.

Local event uploads use a development-only device ID header when the API URL is loopback HTTP. The backend accepts it only with `ENV=local` and a loopback connection; production continues to require verified mTLS headers from the TLS proxy.
