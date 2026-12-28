# TURGUNOV-TECHNOLOGIES-TASK-2 — Live Queue Backend (Go)

Backend for the «Живая Очередь» system using Go + Gin + Gorilla WebSocket, PostgreSQL, Redis, Docker.

## Stack
- Go 1.24.5+
- Gin (HTTP API)
- Gorilla WebSocket (real-time)
- PostgreSQL (DB)
- Redis (pub/sub)
- Docker

## Key Features
- Live queue with estimated wait time
- Master actions: call, start, reject (swap), complete
- Auto no-show after timeout
- Payments on completion
- WebSocket events: `queue_updated`, `client_called`
- JWT auth for master/admin
- Strict typing via Go structs

## Quickstart (Docker)
1. Start services:
   ```bash
   export JWT_SECRET=$(openssl rand -hex 32)
   docker compose up -d --build
   ```
2. Apply migration:
   ```bash
   docker compose exec -T db psql -U queue -d queue < migrations/001_init.sql
   ```
3. Add sample data (example):
   ```bash
   docker compose exec -T db psql -U queue -d queue <<'SQL'
   INSERT INTO branches (name, address, working_hours) VALUES
     ('Main Branch', 'City, Street 1', '10:00-20:00');
   INSERT INTO masters (branch_id, name, status) VALUES
     (1, 'Ivan', 'active'),
     (1, 'Olga', 'active');
   SQL
   ```
4. Open http://localhost:8080 for the visitor ticket and staff desk. Keep the same JWT_SECRET in the token helper shell.

## Local Development
1. Set env vars (see `env.example`).
2. Apply migration:
   ```bash
   psql "${DATABASE_URL}" -f migrations/001_init.sql
   ```
3. Run:
   ```bash
   go run ./cmd/server
   ```

## JWT Tokens
Use helper:
```bash
go run ./cmd/token -role=master -master-id=1 -branch-id=1
```
Admin token:
```bash
go run ./cmd/token -role=admin
```
Provide token via `Authorization: Bearer <token>`.

## API
### Public
- `GET /branches`
- `GET /branches/{id}/masters`
- `POST /queue/join`
  ```json
  {"branch_id":1,"master_id":1,"client_name":"Alex","client_phone":"+100000000","service_duration_min":30}
  ```
- `GET /queue/status/{id}`

### Master (JWT)
- `GET /master/queue`
- `POST /queue/{id}/call`
- `POST /queue/{id}/start`
- `POST /queue/{id}/reject`
- `POST /queue/{id}/complete`
  ```json
  {"amount":25.00,"method":"card"}
  ```

### Admin (JWT)
- `GET /admin/stats/retention`
- `GET /admin/stats/daily?date=YYYY-MM-DD`

## WebSocket
Connect to:
- `GET /ws/branch/{id}`

Events:
- `queue_updated` — payload: `{ "queue": [...] }`
- `client_called` — payload: `{ "queue_entry_id":1, "client_name":"Alex", "master_name":"Ivan", "position":2 }`

## Business Rules
- Estimated wait time = sum of service durations ahead in queue.
- Call → `called`, if not started in 15 min → `no_show` (auto).
- Reject swaps with next `waiting` once. Second reject → `rejected`.
- Complete requires payment; updates client `last_visit_date`.
- No external SMS integrations.

## Data Model (Main Tables)
- `branches`, `masters`, `clients`, `queue_entries`, `payments`, `master_actions`

## Configuration
See `env.example`:
- `DATABASE_URL`
- `REDIS_URL`
- `JWT_SECRET`
- `NO_SHOW_MINUTES`
- `CALL_TIMEOUT_CHECK_INTERVAL_SECONDS`

## Browser workflow

The server embeds the UI in `cmd/server/web`. Choose a branch and specialist,
join the queue and keep the ticket number. The ticket follows branch
WebSocket updates with a 15-second fallback refresh. Closing the ticket view
does not cancel a booking. The ticket number is stored in session storage.

Use a master JWT in **Staff desk** to call, start, skip or complete a visit.
An admin JWT opens daily totals and retention. Tokens stay in page memory.
Public status and branch events omit names and phone numbers. Ticket status
is public by number. Serve over HTTPS outside localhost.

Run `go test -race ./...`. Set `QUEUE_TEST_URL` to a separate migrated
PostgreSQL test database to run the concurrent join, swap and completion
test. It inserts sample clients. Apply the initial migration only once.
