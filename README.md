# Converge

Converge helps Sri Lankan university students find teammates and collaborate across campuses on passion projects, hackathons, and startups. Nexus is the team's coordinator.

## What you can do

- Browse, search, and filter open public projects as a guest.
- Register with email and password, confirm ownership using an emailed link, and publish a project as its lead.
- Set a project to public or invitation-only and choose instant joining or application review.
- Accept invitations through **My projects**. Leads can review applications and invite registered accounts.
- Open a member-only workspace with group chat, tasks, milestones, and external links. Nexus responds to `@Nexus` and the Temporal worker checks daily for deadlines and inactivity. The lead can approve a skill-based task assignment suggestion.

## Run locally

Required tools are Go 1.26.11 or newer, Node.js 24 or newer, and Docker Compose for the included PostgreSQL instance. An existing PostgreSQL database also works.

```sh
docker compose up -d --wait
cp .env.example .env
set -a
. ./.env
set +a
go run ./cmd/api
```

In a second terminal:

```sh
cd apps/web
npm ci
npm run dev
```

Open [http://localhost:3000](http://localhost:3000). Use **Send verification email** after registration and open the link from [Mailpit](http://localhost:8025) in the same browser. The API applies embedded SQL migrations at startup. Next.js forwards same-origin `/api` requests to the Go server. Set `API_UPSTREAM` before starting development or building the application when the API uses a different address.

Change `ACTIVE_PROJECT_LIMIT` on the API to configure the maximum active teams per student. The default is three, including projects the student leads. Project windows start at publication and default to 14 days for hackathons, 60 for passion projects, and 90 for startups. The workspace becomes read-only when the project ends, and the team stops counting toward each member's active limit.

## Run the Nexus worker

Install the Temporal CLI and start the development service in its own terminal:

```sh
temporal server start-dev --db-filename .temporal-dev.db
```

Load `.env` as shown above and start the worker:

```sh
go run ./cmd/nexus-worker
```

The worker registers a daily 09:00 Asia/Colombo schedule. A local smoke test can trigger it immediately for an active project with an unfinished task due by tomorrow:

```sh
temporal schedule trigger --schedule-id converge-nexus-daily-check-in
```

## Verification

```sh
# Load .env as shown above. Use a disposable development or CI database.
TEST_DATABASE_URL="$DATABASE_URL" go test -race -v ./...
go vet ./...

cd apps/web
npm run build
npx playwright install chromium
npm test
```

Run the browser tests with PostgreSQL, Mailpit, Temporal, the API, the Nexus worker, and the web server already running. They verify two email links and trigger the Temporal schedule for a test project. Use a clean local database and inbox for repeatable test runs. The Go integration tests use disposable schemas and skip when `TEST_DATABASE_URL` is absent. GitHub Actions runs both suites on pull requests.

See [architecture and rollout](docs/architecture.md) and the [API reference](docs/api.md).
