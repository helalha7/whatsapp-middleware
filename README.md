# WhatsApp Middleware

**Turn WhatsApp conversations into actions in the systems businesses already use.**

## Project Overview

WhatsApp Middleware is for service businesses that receive requests on
WhatsApp and handle those requests in systems they already use. The goal is
for a customer to ask for something in a chat, supply any missing details
through natural follow-ups, and get a response based on what actually
happened in the business's system.

### Example: booking an appointment

1. A customer asks Nar Barber, **“Do you do beard trims?”** The assistant
   answers using the shop's saved service catalog.
2. The customer follows up: **“Can I book one Friday morning?”** Gemini uses
   the active chat session to understand what “one” refers to and asks for
   any missing details. The middleware checks the booking system and offers
   available times.
3. The customer chooses a time. The middleware validates the request and
   creates the appointment through the booking API. The assistant confirms
   it on WhatsApp only after the booking system confirms success.

### Example: checking a repair status

A customer asks a repair shop, **“Is my laptop ready?”** The assistant asks
for the repair reference if it hasn't already been shared. The middleware
looks up the request in the shop's existing repair system, and the assistant
tells the customer the status recorded there.

### What each part owns

| Part                          | Responsibility                                                                                                                           |
| ----------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------- |
| **Gemini**                    | Understand follow-ups, ask for missing details, and call tools to look up information or request an action.                              |
| **WhatsApp Middleware**       | Manage tenant-scoped business information, chat history, and the owner's inbox. Validate requests and call the appropriate business API. |
| **Existing business systems** | Own the operational records, such as appointment availability, confirmed bookings, and repair statuses.                                  |

### What works today

- The Go service receives and verifies WhatsApp webhooks, checks for duplicate
  deliveries, and hands new messages to background workers.
- When Gemini is configured, the current preview classifies the latest customer
  message in the active chat session and replies with the intent label.
  Otherwise, the service echoes text.
- Tenant owners can manage their profile, service catalog, and custom service
  hours through the API and review their conversations in the web inbox.

Weekly business hours and connections for external business actions are still
planned. Booking and repair-status lookup illustrate the idea; the first set
of supported actions and integrations is still open.

See the [OpenAPI specification](docs/openapi.yaml) for the current endpoints and
example requests, or import the [Postman collection](docs/whatsapp-middleware.postman_collection.json).

## Message Flow

The diagram shows the message path that runs today.

```text
Meta webhook
    ↓
Signature verification and normalization
    ↓
Receipt idempotency check
    ↓
Buffered in-memory queues, partitioned by WhatsApp customer ID
    ↓
One worker per queue
    ↓
Messaging processor
    ├── Tenant and access-token lookup
    ├── Conversation upsert
    ├── Active chat-session selection
    ├── Inbound message persistence and session activity update
    ├── Active chat-session history lookup
    ├── Gemini intent preview using session history, or echo
    ├── WhatsApp sender
    └── Outbound message persistence
            ↓
      WhatsApp text reply
```

## Package Responsibilities

| Package                  | Responsibility                                                                |
| ------------------------ | ----------------------------------------------------------------------------- |
| `cmd`                    | Configuration, dependency wiring, server and worker lifecycle                 |
| `internal/listener`      | Meta verification, signature validation, payload parsing and normalization    |
| `internal/event`         | Normalized inbound event types                                                |
| `internal/data`          | Shared persistence errors, MySQL inspection and list pagination primitives    |
| `internal/account`       | Account persistence, username validation, and password hashing                |
| `internal/token`         | Issue, look up, and revoke bearer tokens                                      |
| `internal/idempotency`   | Deduplicates inbound webhook handoff; it does not track processing completion |
| `internal/conversation`  | Persists customer conversations and serves the tenant inbox                   |
| `internal/chatsession`   | Starts or continues inactivity-based chatbot sessions                         |
| `internal/message`       | Persists messages, updates conversation activity, and serves transcripts      |
| `internal/queue`         | Generic buffered in-memory queues and routing by key                          |
| `internal/worker`        | Generic concurrent worker pool                                                |
| `internal/messaging`     | Coordinates inbound message processing and responses                          |
| `internal/ai`            | Shared Gemini client and customer replies using the tenant's business profile |
| `internal/ai/classifier` | Classifies customer intent from chat history and returns the preview reply    |
| `internal/sender`        | Sends messages through the WhatsApp Cloud API                                 |
| `internal/tenant`        | Tenant model, persistence and HTTP endpoints                                  |
| `internal/business`      | Tenant-owned business profile validation, persistence and HTTP endpoints      |
| `internal/service`       | Tenant-scoped service catalog and custom hours persistence                    |
| `internal/httpx`         | Shared HTTP, JSON and query-parameter helpers                                 |

## Business Information and Planned Service Replies

### Business profile API

Apply the [business information migration](migrations/20261212155815_create_business_information_table.sql)
before using these endpoints.

A tenant owner creates their profile after signing in. The business name is
independent of the tenant name: for example, a tenant named `Helal Hammoud`
can create a business profile named `Nar Barber`.

| Endpoint                      | Behavior                                                                           |
| ----------------------------- | ---------------------------------------------------------------------------------- |
| `GET /v1/tenants/me/business` | Read the signed-in owner's profile. Returns `404` until a profile is created.      |
| `PUT /v1/tenants/me/business` | Create or replace the profile. Returns `201` on creation and `200` on replacement. |

Both endpoints require a tenant-owner bearer token. A `PUT` requires `name`.
Omitted optional fields are cleared, and an omitted `timezone` defaults to
`Asia/Jerusalem`. Send latitude and longitude together or omit both to clear
the pin.

```bash
curl --request PUT http://localhost:8080/v1/tenants/me/business \
  --header 'Authorization: Bearer YOUR_TENANT_OWNER_TOKEN' \
  --json '{"name":"Nar Barber","timezone":"Asia/Jerusalem"}'
```

### Service catalog API

Apply the [services migration](migrations/20261214144527_create_services_and_service_hours_tables.sql)
before using these tenant-owner endpoints.

| Endpoint | Behavior |
| --- | --- |
| `GET /v1/tenants/me/services` | List active and retired services. |
| `POST /v1/tenants/me/services` | Create an active service with version `1`. |
| `GET /v1/tenants/me/services/{serviceId}` | Read service details and the current version. |
| `PATCH /v1/tenants/me/services/{serviceId}` | Update supplied fields. Set `is_active` to `false` to retire the service. |
| `GET /v1/tenants/me/services/{serviceId}/hours` | Read the custom intervals and the current service version. |
| `PUT /v1/tenants/me/services/{serviceId}/hours` | Replace the custom schedule. Send `intervals: []` to clear it. |

Send prices as ILS decimal strings, for example `"45.00"`. Both detail edits and
schedule replacements require the current `version` and return the next version.
A stale edit returns `409`; a service outside the signed-in tenant returns
`404`. For hours, send Sunday as `0` and use local `HH:MM` or `HH:MM:SS` times.
Separate or adjacent intervals on the same day are allowed; overlapping ranges
such as Sunday `08:00–15:00` and `09:00–12:00` are rejected with `422`.

### Gemini intent preview

Add a [Gemini API key](https://aistudio.google.com/app/apikey) to your local `.env`
and run the service:

```dotenv
GEMINI_API_KEY=your-key
```

```bash
go run ./cmd
```

With the Meta webhook configured, send **“Do you take walk-ins?”** to a
registered tenant's WhatsApp number. The reply is the plain text
`business_question`. Follow up with **“What about Saturday?”** in the same
session to try the conversation context. The middleware resolves the tenant
from the verified webhook's WhatsApp Business Account ID.

`internal/ai/classifier` uses active chat history to select one of
`business_question`, `appointment`, `human_support`, `greeting`, or
`unsupported_request`. Requests for a person, problem reports, and requests to
open a ticket all map to `human_support`. The preview sends and saves the label
as the reply. Executing a workflow based on that label is still planned.

Run the evaluation with synthetic chats and your existing Gemini key:

```bash
RUN_GEMINI_EVAL=1 go test ./internal/ai/classifier -run '^TestLiveGeminiIntents$' -count=1 -v
```

### Business database schema

The `business_information` migration uses the same signed `BIGINT` as `tenants.id`.

```sql
CREATE TABLE business_information (
    tenant_id BIGINT PRIMARY KEY,
    name VARCHAR(120) NOT NULL,
    description TEXT NULL,
    address VARCHAR(255) NULL,
    timezone VARCHAR(64) NOT NULL DEFAULT 'Asia/Jerusalem',
    walk_in_policy VARCHAR(500) NULL,
    latitude DECIMAL(8,6) NULL,
    longitude DECIMAL(9,6) NULL,

    FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE,
    CHECK (
        (latitude IS NULL AND longitude IS NULL)
        OR (
            latitude IS NOT NULL AND longitude IS NOT NULL
            AND latitude BETWEEN -90 AND 90
            AND longitude BETWEEN -180 AND 180
        )
    )
);
```

`business_information.tenant_id` is both the primary key and a foreign key, so
each tenant can have at most one profile. Deleting a tenant deletes its profile.

The `business_hours` table is planned:

```sql
CREATE TABLE business_hours (
    tenant_id BIGINT NOT NULL,
    day_of_week TINYINT UNSIGNED NOT NULL,
    opens_at TIME NOT NULL,
    closes_at TIME NOT NULL,

    PRIMARY KEY (tenant_id, day_of_week, opens_at),
    FOREIGN KEY (tenant_id) REFERENCES business_information(tenant_id),
    CHECK (day_of_week BETWEEN 0 AND 6),
    CHECK (opens_at < closes_at)
);
```

The service catalog migration creates these tables:

```sql
CREATE TABLE services (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    tenant_id BIGINT NOT NULL,
    name VARCHAR(120) NOT NULL,
    description VARCHAR(500) NULL,
    duration_minutes SMALLINT UNSIGNED NOT NULL,
    price DECIMAL(10,2) NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    version INT NOT NULL DEFAULT 1,

    FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE,
    CHECK (duration_minutes > 0),
    CHECK (price >= 0),
    CHECK (version > 0)
);

CREATE TABLE service_hours (
    service_id BIGINT NOT NULL,
    day_of_week TINYINT UNSIGNED NOT NULL,
    opens_at TIME NOT NULL,
    closes_at TIME NOT NULL,

    PRIMARY KEY (service_id, day_of_week, opens_at),
    FOREIGN KEY (service_id) REFERENCES services(id) ON DELETE CASCADE,
    CHECK (day_of_week BETWEEN 0 AND 6),
    CHECK (opens_at >= '00:00:00' AND opens_at < closes_at AND closes_at <= '24:00:00')
);
```

Each service has its own ID and shares its tenant's `tenant_id` with that tenant's other services.
Service edits and replacements of custom hours share the service's `version`.
The store checks and advances it in the same transaction as a schedule replacement.

Use `0` for Sunday through `6` for Saturday in both hours tables, matching Go's `time.Weekday`. Store local times in the business profile's timezone. Multiple rows for one day represent separate opening intervals.

Store prices directly in shekels. For example, a haircut that costs ₪60.00 has `price = 60.00`. The Go store represents prices as decimal strings so it can preserve the exact amount. Scope service reads and updates by `tenant_id`. Return active services to the workflow and set `is_active` to false when retiring a service so existing bookings can still reference its ID.

### Service opening hours

- A business is closed on days with no `business_hours` rows.
- A service with no `service_hours` rows follows the business's weekly hours.
- Once a service has its own hours, those rows define its full weekly schedule. A day omitted from that schedule is unavailable for that service.
- The effective hours are the overlap between the service's schedule and the business's hours. For example, if the shop opens Friday from 09:00 to 14:00 and beard trims run Friday from 10:00 to 12:00, beard trims are available from 10:00 to 12:00.
- Scope service hours reads and updates through `services.tenant_id`. For appointment booking, the full service duration must fit within an effective opening interval.

### Planned business location form

The business settings form has a street address and an optional `map_pin` field. The owner can paste a `latitude, longitude` pair or click **Use my current location** while at the shop entrance. The browser requests permission and fills the same field using `navigator.geolocation.getCurrentPosition()`. The owner reviews the value and submits the form explicitly. Manual entry is available when location permission is denied or setup happens remotely.

On save, the middleware validates that both coordinates are present and finite when a pin is provided. Latitude must be between −90 and 90, and longitude between −180 and 180. Store them separately in `business_information.latitude DECIMAL(8,6)` and `business_information.longitude DECIMAL(9,6)`. Clearing the pin sets both columns to `NULL`. The street address remains a separate field and provides the text fallback.

### Planned WhatsApp replies

- Add `get_services` to retrieve active services with their prices, durations, and effective weekly hours.
- Extend `get_business_information` to include weekly business hours.
- When the customer asks where the business is, `internal/messaging` requests a location reply if both coordinates are available. The reply uses the business name, address, and coordinates from the tenant's business profile. When the pin is missing, send the street address as text if available. If neither is configured, tell the customer the location is unavailable.
- `internal/sender` exposes `SendLocationMessage` alongside `SendTextMessage`. It serializes the native WhatsApp `location` payload and sends it through the existing WhatsApp messages endpoint. Record the outbound reply in the active chat session with its message type.

## Requirements

- Go version declared in `go.mod`
- MySQL
- [Goose](https://github.com/pressly/goose) for migrations
- A Meta app with WhatsApp Cloud API credentials

Install Goose if needed:

```bash
go install github.com/pressly/goose/v3/cmd/goose@latest
```

## Configuration

Copy the example environment file:

```bash
cp .env.example .env
```

Configure these values:

| Variable                  | Description                                                        |
| ------------------------- | ------------------------------------------------------------------ |
| `verify_token`            | Token chosen for Meta webhook verification                         |
| `app_secret`              | Meta application secret used to verify webhook signatures          |
| `db_dsn`                  | MySQL DSN used by the service                                      |
| `ai_session_idle_timeout` | Inactivity before a new chat session starts; defaults to `10m`     |
| `GEMINI_API_KEY`          | Enables intent preview replies when set; leave blank for echo mode |
| `GEMINI_MODEL`            | Gemini model to use; defaults to `gemini-3.5-flash-lite`           |

Do not commit `.env` or real access tokens.

## Database Setup

Create the database, then run all migrations using the same DSN configured for the application:

```bash
GOOSE_DRIVER=mysql \
GOOSE_DBSTRING="user:password@tcp(localhost:3306)/whatsapp_middleware?parseTime=true" \
GOOSE_MIGRATION_DIR=migrations \
goose up
```

Check migration status:

```bash
GOOSE_DRIVER=mysql \
GOOSE_DBSTRING="user:password@tcp(localhost:3306)/whatsapp_middleware?parseTime=true" \
GOOSE_MIGRATION_DIR=migrations \
goose status
```

Migration filenames use Goose timestamp versions so developers can create
migrations concurrently without colliding on the next sequence number. Create
new migrations without the sequential `-s` option:

```bash
goose -dir migrations create add_example_table sql
```

Never rename or modify a migration after it has been applied to a shared
environment.

## Run the Service

Development mode loads `.env` automatically:

```bash
go run ./cmd
```

The server listens on port `8080`.

For production mode, provide environment variables externally:

```bash
go run ./cmd -env=production
```

## Run the Frontend

With the Go API running, use Node.js 24 or newer:

```bash
cd web
npm ci
npm run dev
```

Open <http://localhost:3000> and sign in with an existing middleware account.
Tenant owners land in the read-only inbox and platform admins see the tenant
list. The Next.js server talks to the API at `http://127.0.0.1:8080` by default.
Set `API_BASE_URL` in `web/.env.local` or the server environment if the API is
running elsewhere. Use `npm run typecheck` and `npm run build` to check the web app.

The frontend keeps the bearer token in an `HttpOnly` cookie and uses
`GET /v1/accounts/me` on the server to restore the session. For deployment,
serve the frontend over HTTPS so the production session cookie can be sent.

## Tenant Administration

Tenant endpoints manage WhatsApp business data. The separate `accounts` table
stores unique usernames and bcrypt password hashes, with at most one account
linked to each tenant. Stop the service before applying the migration that
moves existing credentials into `accounts`, then restart with the updated code.

Tenant routes require a bearer token from `POST /v1/tokens`. A platform admin
registers the WhatsApp business and its login account before it can receive
webhook messages:

```bash
curl --request POST http://localhost:8080/v1/tenants \
  --header 'Content-Type: application/json' \
  --header 'Authorization: Bearer YOUR_ADMIN_TOKEN' \
  --data '{
    "name": "Demo Business",
    "waba_id": "YOUR_WABA_ID",
    "phone_number_id": "YOUR_PHONE_NUMBER_ID",
    "display_phone_number": "YOUR_DISPLAY_PHONE_NUMBER",
    "access_token": "YOUR_ACCESS_TOKEN",
    "username": "YOUR_TENANT_USERNAME",
    "password": "YOUR_TENANT_PASSWORD"
  }'
```

The `waba_id` must match `entry[].id` in incoming Meta webhook payloads.
Use a unique, case-insensitive username of 5–64 printable ASCII characters and
a password of at least 8 characters and at most 72 bytes.

| Endpoint                  | Access         | Behavior                                                                                                                                                                                 |
| ------------------------- | -------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `POST /v1/tenants`        | Platform admin | Create a tenant and its owner account.                                                                                                                                                   |
| `GET /v1/tenants`         | Platform admin | List tenants and pagination metadata. Use `page` (default `1`), `page_size` (default `20`, max `100`), and `sort` (`id`, `created_at`, or `name`; prefix with `-` for descending order). |
| `GET /v1/tenants/{id}`    | Platform admin | Get one tenant by ID.                                                                                                                                                                    |
| `PATCH /v1/tenants/{id}`  | Platform admin | Update `name`, WhatsApp IDs, the display phone number, or the access token.                                                                                                              |
| `DELETE /v1/tenants/{id}` | Platform admin | Return `204` after deleting the tenant, its account, business profile, conversations, chat sessions, messages, and inbound receipts.                                                     |
| `GET /v1/tenants/me`      | Tenant owner   | Get the tenant linked to the signed-in account.                                                                                                                                          |
| `PATCH /v1/tenants/me`    | Tenant owner   | Update that tenant's `name`. The request body accepts only `name`.                                                                                                                       |

Missing, invalid, expired, or revoked tokens receive `401`. An authenticated
account with the wrong role receives `403`. The `/me` routes get the tenant ID
from the account, and `PATCH /v1/tenants/me` rejects extra fields with `400`.

## Account Tokens

`POST /v1/tokens` signs in a platform admin or tenant owner:

```bash
curl http://localhost:8080/v1/tokens \
  --json '{"username":"YOUR_USERNAME","password":"YOUR_PASSWORD"}'
```

Success returns `201` with `token` and `expires_at`. Tokens expire after eight
hours, and the database stores only their hashes. `GET /v1/accounts/me` returns
the current account's `username`, `role`, and `tenant_id` (`null` for platform
admins). Both roles can use this endpoint with their bearer token. To revoke a
token:

```bash
curl --request DELETE http://localhost:8080/v1/tokens/current \
  --header 'Authorization: Bearer YOUR_TOKEN'
```

## Tenant Inbox

Use a tenant-owner bearer token to read the conversations and messages that
belong to the signed-in tenant.

| Endpoint                                                     | Behavior                                                                                                                          |
| ------------------------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------- |
| `GET /v1/tenants/me/conversations`                           | List conversation summaries by most recent activity, including customer details and up to 160 characters from the latest message. |
| `GET /v1/tenants/me/conversations/{conversationId}`          | Read a conversation's customer details and timestamps.                                                                            |
| `GET /v1/tenants/me/conversations/{conversationId}/messages` | Read the latest messages across all chat sessions in the conversation, oldest to newest within the page.                          |

Both list endpoints accept `limit` (default `20`, maximum `100`) and `cursor`.
Pass the returned `next_cursor` as `cursor` on the next request. A `null`
cursor means there are no more results. Prepend older message pages to the
transcript. A conversation outside the signed-in tenant returns `404`; an
empty conversation returns `200` with an empty message list.

## Chat Sessions

Inbound and outbound messages are assigned to the same chat session. Both
directions update session activity, and a new session begins after the
configured inactivity timeout. Gemini uses the active session's history in
order through the newest customer message. Messages from older sessions are
excluded. Echo mode uses only the active session's inbound text.

Messages from the same WhatsApp customer go to the same worker. Within one
running instance, that worker processes them in queue order and saves each
reply before starting the next message. Different workers run concurrently.

## Configure the Meta Webhook

Configure the callback URL as:

```text
https://YOUR_PUBLIC_HOST/v1/webhooks
```

Use the same value configured as `verify_token`, subscribe to the `messages` field, and ensure Meta can reach the service over HTTPS.

Webhook notifications must include a valid `X-Hub-Signature-256` generated with the configured Meta app secret.
Malformed notifications for supported message types are rejected, while unrelated changes and unsupported message types are deliberately acknowledged and ignored.

## Test and Validate

```bash
go fmt ./...
go test ./...
go vet ./...
goose -dir migrations validate
```

## Current Limitations

- The queues are in memory and messages are lost if the process exits before processing them.
- Processing failures are logged but not retried.
- Only text messages currently receive a response.
- Interactive messages are normalized but currently ignored by the messaging processor.
- Processing order follows queue insertion; Meta deliveries that arrive out of order are not reordered.
- Tenant access tokens are stored in MySQL as plaintext.

See [TECHNICAL_ROADMAP.md](TECHNICAL_ROADMAP.md) for prioritized production work and completion criteria.
