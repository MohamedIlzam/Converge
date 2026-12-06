# API reference

Routes share the `/api` prefix. JSON mutations accept `Content-Type: application/json`. Authenticated requests use the `converge_session` cookie. An error response contains an `error` string. Private resources outside the caller's access use HTTP 404. Team actions require a verified email and return HTTP 403 until it is verified.

## Identity and projects

| Method and path | Access | Request and result |
| --- | --- | --- |
| `GET /health` | Public | PostgreSQL readiness |
| `POST /auth/register` | Public | `email`, `password`, `name`, `university`, `skills` → profile and session |
| `POST /auth/login` | Public | `email`, `password` → profile and session |
| `POST /auth/logout` | Session optional | Revokes the current session when present |
| `POST /auth/email/request` | Student | Sends a verification link. Rate-limited responses include `Retry-After`. |
| `POST /auth/email/verify` | Student who requested the link | `token` → verified profile |
| `GET /me` | Student | Current profile |
| `PUT /me` | Student | `name`, `university`, `skills` → updated profile |
| `GET /projects` | Public | Filter using optional `q`, `category`, and `before`. Returns up to 25 open public projects. Use the last ID as `before` for the next page. |
| `POST /projects` | Student | `title`, `description`, `category`, `skills`, `visibility`, `joinMode` → project ID |
| `GET /projects/mine` | Student | Memberships, invitations, and applications |
| `GET /projects/{id}` | Public or private participant | Project details and the viewer's relationship |
| `POST /projects/{id}/join` | Student with project access | Optional `note` in a JSON object → `status` |
| `POST /projects/{id}/invitations` | Lead | Registered account `email`. Response is the same for an ineligible or unknown email. |
| `GET /projects/{id}/applications` | Lead | Applications for the project |
| `PUT /projects/{id}/applications/{studentId}` | Lead | `decision` of `accepted` or `declined` |

`category` is `passion`, `hackathon`, or `startup`. `visibility` is `public` or `private`. `joinMode` is `instant` or `approval`.

## Workspace

The paths below follow `/api/projects/{id}/workspace`. Members can open a completed project's workspace and message history.

| Method and path | Access | Request and result |
| --- | --- | --- |
| `GET /` | Member | Lists members, tasks, milestones, and links |
| `GET /messages` | Member | Returns the 50 most recent messages in chronological order. Pass the oldest message ID as `before` to load earlier history. |
| `POST /messages` | Member | `body` |
| `POST /tasks` | Member | `title`, optional `dueDate`, optional `assigneeId`, optional `milestoneId`, optional `requiredSkill` |
| `PUT /tasks/{taskId}` | Lead, assignee, or member if unassigned | `done` |
| `PUT /tasks/{taskId}/assignee` | Lead | `assigneeId` of a team member, or null to clear |
| `POST /milestones` | Lead | `title`, optional `dueDate` |
| `PUT /milestones/{milestoneId}` | Lead | `done` |
| `POST /links` | Member | `title` and HTTP or HTTPS `url` |

Dates use ISO calendar format `YYYY-MM-DD`. Due dates are evaluated in Sri Lanka time.
