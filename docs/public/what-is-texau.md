# What is TexAu

TexAu is a B2B data enrichment and automation platform with a spreadsheet-like workspace. You build tables, add enrichment and AI columns, and run them on your rows.

## Core ideas

- A workbook holds tables. A table has rows and columns.
- A column can hold your input, call a data provider, run an AI prompt, or compute a formula.
- A waterfall column tries several providers in order. If one fails, it tries the next.
- A template is a ready-made table. You create a table from it and fill in the inputs. See the [templates list](templates.md).
- Runs stream results into the table in real time with Server-Sent Events.
- Incoming webhooks, schedules and CRM syncs can feed and run a table.

## Roles

A workspace member has one of four roles: OWNER, ADMIN, EDITOR or VIEWER. Viewers read. Editors change tables, rows and cells. Admins manage members and integrations. Owners have full control.

## Open source and Cloud

The public repository contains the self-hosted edition. TexAu operates Cloud separately.

| Area | Open source | Cloud |
|---|---|---|
| Sign-in | Local accounts. The first user is admin. | Clerk |
| Billing | None. Every workspace gets the self-host plan. | Stripe plans and credits |
| Copilot | Not included | Included |
| Enrichment keys | You connect your own RichAPI key per workspace | Platform keys |
| Joining by email domain | Not supported. Use invites. | Supported |
| Hosting | Docker Compose on your own machine | Managed by TexAu |

The web app is Next.js 16. The backend and the workflow engine are Go services. They talk through RabbitMQ and gRPC.

## Where to go next

- [Getting started](getting-started.md)
- [Self-hosting guide](self-hosting.md)
- [System architecture](architecture/system-architecture.md)
