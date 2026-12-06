# Converge

Converge helps Sri Lankan university students find teammates and collaborate across campuses on passion projects, hackathons, and startups. Nexus is the team's coordinator.

## What you can do

- Browse, search, and filter open public projects as a guest.
- Register with email and password, update your university and skills, and publish a project as its lead.
- Set a project to public or invitation-only and choose instant joining or application review.
- Accept invitations through **My projects**. Leads can review applications and invite registered accounts.
- Open a member-only workspace with group chat, tasks, milestones, and external links. Nexus responds to `@Nexus` with a task check-in and follows up on overdue work and inactive chat members during active conversations. The lead can approve a skill-based task assignment suggestion.

## Run locally

Required tools are Go 1.26.11 or newer, Node.js 24 or newer, and Docker Compose for the included PostgreSQL instance. An existing PostgreSQL database also works.

```sh
docker compose up -d --wait postgres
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

Open [http://localhost:3000](http://localhost:3000). The API applies embedded SQL migrations at startup. Next.js forwards same-origin `/api` requests to the Go server. Set `API_UPSTREAM` before starting development or building the application when the API uses a different address.

Change `ACTIVE_PROJECT_LIMIT` on the API to configure the maximum active teams per student. The default is three, including projects the student leads. Project windows start at publication and default to 14 days for hackathons, 60 for passion projects, and 90 for startups. The workspace becomes read-only when the project ends, and the team stops counting toward each member's active limit.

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

Run the browser tests with PostgreSQL, the API, and the web server already running. They create test accounts and projects. The Go integration tests use disposable schemas and skip when `TEST_DATABASE_URL` is absent. GitHub Actions runs both suites on pull requests.

See [architecture and rollout](docs/architecture.md) and the [API reference](docs/api.md).
