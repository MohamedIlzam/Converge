# Architecture and rollout

## Running MVP slice

The web app uses Next.js and TypeScript. The Go API uses Chi and pgx with PostgreSQL. Identity, project formation, and workspace endpoints run in one process and one database for the initial slice. Shared transactions enforce changes such as approving an application and adding a membership. A per-student row lock prevents concurrent approvals, joins, and project creation from exceeding that student's active project limit.

The creator is the lead. Only the lead can invite teammates, review applications, and manage milestones. An invitation applies to an existing account and counts as approval from the lead. The invited student still chooses whether to join. Public discovery excludes private projects, and private project details require membership or an invitation. Chat, tasks, milestones, and links require membership in every project. Leads, assignees, and members working on unassigned tasks can change task completion. Group chat and the task board refresh by polling while visible.

Passwords use bcrypt. A seven-day opaque session lives in an HTTP-only cookie, and PostgreSQL stores its digest. The API checks browser mutation origins against `APP_ORIGIN`. Secure cookies default to enabled. The local environment example disables them for HTTP on the loopback interface. Email addresses and universities are self-reported at this stage. Keep local accounts within a trusted pilot until email verification and gateway rate limits are in place.

Nexus currently uses structured task data and deterministic rules. It posts a check-in after an explicit mention or when someone chats in a room with overdue tasks or members who have been quiet in chat for seven days. Per-room cooldowns keep reminders infrequent. For an unassigned task with a required skill, Nexus suggests a member with a matching profile skill and the lowest active task count in that project. The lead confirms or chooses the assignee. Nexus has no authority over membership.

## Intended MVP architecture

| Component | Planned responsibility |
| --- | --- |
| WSO2 API Platform Gateway | Public API routing, request limits, and telemetry. Validate forwarding behavior, browser origins, cookies, and eventual WebSocket upgrades before switching from the local Next.js proxy. |
| Identity service | Accounts, student profiles and university verification. Evaluate signed service credentials when service boundaries require them. |
| Project service | Discovery, team membership, applications, and invitations. |
| Chat service | Member-only group messages and WebSocket delivery. |
| Workflow service | Tasks, milestones, scheduled follow-ups and durable timers via Temporal. |
| Nexus AI service | Python, FastAPI and LangGraph for targeted check-ins and skill-based task suggestions that require human confirmation. |
| WSO2 AI Gateway | Govern outbound model calls. Verify provider compatibility, token limits, telemetry and supported guardrails with synthetic data. |
| NATS JetStream | Cross-service domain events with transactional outbox publishing and idempotent consumers. |

The service split, gateway integrations, Temporal, JetStream, and LLM integration are pending. The Nexus rollout first needs repeatable evaluation of reminder timing, project isolation, and task suggestions. The team lead retains authority over inactive membership and assignment approval. OAuth and university verification are also pending. The MVP scope excludes direct messages, file uploads, Kafka, and Kubernetes.
