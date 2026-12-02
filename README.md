# StudyHub

An open-source management platform for small learning communities that live on
Discord, Telegram or other chat apps: a lightweight alternative to a full LMS.

**Status: early prototype.** Go API, PostgreSQL storage, React + TypeScript web app.

## Run with Docker

```bash
export POSTGRES_PASSWORD=$(openssl rand -hex 16)
export STUDYHUB_ADMIN_TOKEN=$(openssl rand -hex 32)
echo "Admin token: $STUDYHUB_ADMIN_TOKEN"
docker compose up --build
```

Open <http://127.0.0.1:8080> and sign in with the admin token. Save both values:
the password is needed again for the same database volume, and the admin token
is only read when the database has no users.

## Run without Docker

Requires Go 1.24+, a C compiler, the PostgreSQL client library (`libpq-dev` on
Debian/Ubuntu), a PostgreSQL 16 server and Node 22. Developed on Linux; macOS
and Windows are untested, so use Docker there.

```bash
(cd web && npm install && npm run build)
export DATABASE_URL="host=127.0.0.1 user=studyhub password=... dbname=studyhub"
export STUDYHUB_ADMIN_TOKEN=$(openssl rand -hex 32)
go run ./cmd/studyhub
```

Migrations run at startup. `./scripts/demo.sh` creates sample records through
the API (needs `curl`, `jq` and the admin token).

| Variable | Meaning |
|---|---|
| `DATABASE_URL` | Required. PostgreSQL connection string |
| `STUDYHUB_ADMIN_TOKEN` | 24+ characters. Required on an empty database |
| `STUDYHUB_ADDR` | Listen address, default `127.0.0.1:8080` |
| `STUDYHUB_WEB_DIR` | Built frontend, default `web/dist` |
| `DISCORD_WEBHOOK_URL` | Optional. Reminds about assignments due within 24 h. Treat it as a secret |

## API

Send `Authorization: Bearer <token>`. Creating a user returns their token once.

| Endpoint | Who | Body |
|---|---|---|
| `POST /users` | admin | `name`, `role`, `discord_id?` |
| `POST /courses` | admin | `title` |
| `POST /courses/{id}/groups` | admin | `name` |
| `POST /groups/{id}/members` | admin | `user_id` |
| `POST /groups/{id}/assignments` | group mentor, admin | `title`, `due_at` (RFC 3339) |
| `PUT /assignments/{id}/submission` | group student | `content` |
| `GET /me/assignments` | student | |
| `GET /groups/{id}/pending` | group mentor, admin | |
| `POST /submissions/{id}/review` | group mentor, admin | `version`, `status`, `feedback` |
| `POST /groups/{id}/sessions` | group mentor, admin | `title`, `held_at` |
| `POST /sessions/{id}/attendance` | group mentor, admin | `student_id` |
| `GET /students/{id}/progress` | self, their mentor, admin | |
| `GET /admin/report?inactive_days=14` | admin | |
| `GET /me`, `GET /groups` | signed in | |
| `GET /users`, `GET /courses` | admin | |
| `GET /groups/{id}/members`, `GET /groups/{id}/sessions` | group mentor, admin | |
| `GET /sessions/{id}/attendance` | group mentor, admin | |
| `GET /healthz` | anyone | |

## Rules

- One submission per student per assignment. Resubmitting raises its version.
- Late submissions are accepted and flagged. Approved ones are locked.
- A review names the version it read, so unseen changes cannot be approved.
- "Inactive" means no submission or attendance in the window; people who joined
  inside the window are not counted.

## Layout

```
cmd/studyhub       startup and shutdown
internal/core      business rules and SQL
internal/pq        small database/sql driver over libpq
internal/api       REST handlers, authentication, static files
internal/reminder  background worker and Discord webhook
migrations         PostgreSQL schema
web                React + TypeScript app
```

## About the database driver

`internal/pq` is a stopgap that avoids third-party Go modules. Before real use,
replace it with [pgx](https://github.com/jackc/pgx): change the driver import,
the `sql.Open` name, and the error and NUL checks in `dbErr`.

## Roadmap

1. Switch to `pgx`; move routing to Gin.
2. Token rotation and revocation, rate limiting, Discord OAuth login.
3. Edit and delete endpoints, member removal, pagination and search.
4. Discord bot with slash commands.
5. WebSocket live updates.
6. CSV report export, Telegram notifier, Kubernetes manifests.
7. Frontend tests and a Spanish/English interface.

## Known limits

- No TLS: put a reverse proxy in front before exposing it.
- Lists are not paginated, which will be slow with thousands of members.
- Reminders go to one channel. A crash while sending can lose one.
- Reports count current group members only.

## Test

```bash
./scripts/test.sh          # Go tests with a temporary PostgreSQL (needs Docker)
cd web && npm run typecheck
```

Without `STUDYHUB_TEST_DATABASE_URL`, `go test ./...` skips database tests.
