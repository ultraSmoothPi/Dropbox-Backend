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
| `GET /api/v1/line/config` | Return the public LIFF app ID |
| `POST /api/v1/line/link` | Start LINE add-friend and account-link flow |
| `POST /api/v1/line/link/complete` | Verify LIFF ID token and complete the one-time account link |
| `GET /api/v1/line/link` | Check whether LINE is linked |
| `DELETE /api/v1/line/link` | Unlink LINE |
| `POST /api/v1/line/webhook` | LINE Messaging API webhook (verified by `X-Line-Signature`) |
| `GET /api/v1/line/images/:token` | Signed, expiring image link used inside LINE notifications |
| `GET /api/v1/debug/messages?limit=&topic=&search=&channel=` | Query stored MQTT messages; channel can be status, logs, heartbeat, or ack |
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
| `PUT /api/v1/device/logs/:eventId/images/:index?kind=parcel` | Device uploads a log image over mTLS and receives its storage key |
| `GET /api/v1/logs?limit=` | List the authenticated user's device logs |
| `GET /api/v1/logs/stream` | Receive realtime device logs over SSE |
| `GET /api/v1/logs/:id/images/:index` | Read a log image (owner only) |

Debug, log, drop box and parcel endpoints require the JWT session cookie or a bearer token. Gateway endpoints require a claimed device token: send `Authorization: Bearer <deviceApiToken>` (issued once by `/api/v1/devices/claim`). Gateway checks do not modify data; status is changed only by the gateway status endpoint. Registration accepts JPEG, PNG, and GIF avatars up to 5 MB. Passwords are stored as bcrypt hashes.

## Device logs over MQTT

The box publishes JSON to `dropbox/{boxId}/logs` with QoS 1 and no retained
message. The backend validates the topic/box pair, stores a `device_logs` row,
and pushes it to the web over SSE. Images never travel over MQTT: the box uploads
them over HTTPS first and puts the returned storage key in `images[].key`.

```json
{
  "v": 1,
  "eventId": "0193a4f2-8c1e-7b02-9f6d-2a4b6c8d0e11",
  "boxId": "b1e4c0de-0000-0000-0000-000000000000",
  "seq": 1042,
  "type": "parcel.stored",
  "occurredAt": "2026-11-30T09:12:44.183Z",
  "severity": "info",
  "images": [
    { "key": "logs/<boxId>/<eventId>/parcel-00.jpg", "kind": "parcel", "contentType": "image/jpeg", "size": 184320, "sha256": "..." }
  ],
  "data": { "trackingId": "TH123456789", "parcelId": "..." }
}
```

Log types: `person.detected`, `parcel.unknown`, `parcel.stored`,
`parcel.rejected`, `box.tampered`, and the server-generated `box.offline`
(created from the device status/LWT; the box does not publish it). Person and
tamper logs link to the existing `intrusion_events` record through
`intrusionEventId`.

### Heartbeats and log acknowledgements

The box publishes `dropbox/{boxId}/heartbeat` after connecting and every
`DROPBOX_HEARTBEAT_SECONDS` (default 30). The payload is
`{"v":1,"boxId":"...","sentAt":"..."}` at QoS 0. The backend refreshes
`drop_boxes.last_seen_at` without changing the `status` field.

After a `logs` message is persisted, the backend publishes
`dropbox/{boxId}/logs/ack` at QoS 1:

```json
{ "v": 1, "boxId": "...", "eventId": "...", "status": "stored", "storedAt": "..." }
```

The box removes the matching event from its local outbox. The backend stores
both inbound messages and its own acks in `mqtt_messages`; the debug console
groups them into `Logs`, `Status`, `Heartbeat`, and `Ack` tabs.

The broker ACL must let each device write `dropbox/%u/logs`,
`dropbox/%u/status`, `dropbox/%u/heartbeat`, and read
`dropbox/%u/logs/ack` (with `use_identity_as_username true`, `%u` is the
certificate CN). The backend subscribes to `dropbox/+/logs`,
`dropbox/+/status`, and `dropbox/+/heartbeat`, and publishes
`dropbox/+/logs/ack`. Keep the broker `message_size_limit` small (for example
64 KB) because images never belong in MQTT.

### LINE LIFF account linking

The profile page creates a short-lived, one-time link code and opens
`https://liff.line.me/{LIFF_ID}/{code}`. LINE initially redirects to the LIFF
endpoint with the extra path in `liff.state`; the LIFF SDK restores that path
and opens `/line/link/{code}`. The app initializes LIFF on both endpoint URLs,
asks the user to add the Official Account, and sends the ID token and path code
to the backend. The backend verifies the ID token with LINE and consumes the
code once. It does not link accounts by sending a chat message, and no LINE
webhook is needed for account linking.

Set it up in LINE Developers:

1. Create a **LINE Login channel** under the same provider as the LINE Official
   Account's Messaging API channel. LINE user IDs are scoped to a provider.
2. In the LINE Login channel, link the Official Account as the bot/add-friend
   option. This must be the account whose Messaging API channel sends alerts.
3. Add a LIFF app to the LINE Login channel. Set **Size** to **Full** and
   **Endpoint URL** to `https://cloud.captainistz.me/line/link`. Enable the
   `openid` and `profile` scopes, then copy its LIFF ID. Full view is required
   for the in-app add-friend prompt and `profile` is required to check
   friendship status.
4. Configure the backend environment:

   ```env
   LINE_LOGIN_CHANNEL_ID=<LINE Login channel ID>
   LINE_LIFF_ID=<LIFF app ID>
   LINE_CHANNEL_ACCESS_TOKEN=<Messaging API channel access token>
   ```

   The access token is used for notification pushes and webhook replies.
   Account linking itself uses the Login channel ID and LIFF ID. See the next
   section for the webhook settings.
5. Rebuild and deploy both the backend and frontend. The profile page retrieves
   the LIFF ID from the backend, so no frontend LIFF environment variable is
   needed. Ensure the frontend serves both `/line/link` and
   `/line/link/{code}` over HTTPS at the configured hostname.
6. From **Profile**, choose **Add LINE** and scan/open the generated link in
   LINE. Authorize the LINE Login prompt and confirm adding the Official
   Account. The profile should then show LINE as connected; unlinking remains
   available there.

LINE requires the user to approve the add-friend prompt and grant the requested
`openid`/`profile` access. The LIFF flow combines these steps with account
linking, but cannot silently add the Official Account or bypass consent.

### LINE Official Account notifications and webhook

Every new `device_logs` row (the same rows the web timeline shows, including
the server-generated `box.offline`) is pushed to the box owner's linked LINE
account as a Thai Flex message: title, box name and location, time (ICT),
tracking number with the parcel's description and carrier, the event photo,
and buttons to the web (`/logs`, and `/parcels?trackingId=…` for unknown
parcels). Notes:

- Only newly inserted logs notify, so a QoS 1 redelivery never sends twice.
- `person.detected` and `box.tampered` arrive in bursts and are limited to one
  message per box per `LINE_ALERT_COOLDOWN` (default 5 minutes).
- Logs replayed from the box outbox more than 5 minutes late are marked
  "แจ้งย้อนหลัง".
- Pushes run in the background; a slow LINE API never delays the MQTT ack.
- When Gemini later rates an intrusion as suspicious, a short Thai follow-up
  with the AI summary is sent.
- LINE downloads images itself and cannot send the session cookie, so photos are
  served from `GET /api/v1/line/images/:token`. The token is an HMAC
  (`LINE_IMAGE_SIGNING_KEY`, falling back to `JWT_SECRET`) over the storage key
  and an expiry (`LINE_IMAGE_URL_TTL`, default 7 days), and only `logs/` and
  `events/` keys can be signed. Images are attached only when `PUBLIC_API_URL`
  is HTTPS, because LINE rejects plain HTTP.

The webhook (`POST /api/v1/line/webhook`) handles:

| Event | Action |
|---|---|
| `follow` | Welcome reply; unlinked users get the link-from-profile instructions |
| `unfollow` | Unlinks the LINE account (pushes to a blocked user would fail) |
| text / postback `พัสดุ` (`parcels`) | Lists waiting parcels |
| text / postback `ตู้` / `สถานะ` (`status`) | Lists boxes with online state and last seen |
| text / postback `ผูกบัญชี` (`link`) | Shows link status or how to link |
| anything else | Command help |

Postback data may use a `cmd=` prefix (`cmd=parcels`), which suits a rich menu.
Replies use the free reply API; only notifications use push quota.

Set it up in the Messaging API channel:

1. Copy the **Channel secret** to `LINE_CHANNEL_SECRET`.
2. Set **Webhook URL** to `https://api.captainistz.me/api/v1/line/webhook`,
   enable **Use webhook**, and press **Verify** (it sends an empty, signed
   event list and expects 200).
3. In LINE Official Account Manager, turn off **Auto-reply messages** and
   **Greeting message** so only the backend answers.
4. Set `PUBLIC_API_URL=https://api.captainistz.me` and
   `WEB_URL=https://cloud.captainistz.me`.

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
