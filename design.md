# Karya Design Specification

## Purpose

Karya is a local project tracker for a single human and AI agents. It is a Go single binary with a CLI and an MCP endpoint as its agent write interfaces and an embedded web UI where the user browses, creates and edits. One `karya serve` process can act as the shared server for every device.

## Data Model

```
Project -> optional Area -> Ticket -> Note
```

- A **Project** is the top-level unit of work. Its key is uppercase alphanumeric, such as `KARYA` or `APP2`.
- An **Area** groups tickets within one project.
- A **Ticket** is a unit of work. Its key is `<PROJECT_KEY>-<number>`, such as `KARYA-42`.
- A Ticket may have one parent Ticket in the same project. Parenting is assigned only when creating the child; child statuses do not roll up automatically.
- A **Note** is an append-only observation with a Karya-generated UTC timestamp and optional unauthenticated actor label.

Tickets have these constrained fields:

| Field | Default | Allowed values |
| --- | --- | --- |
| `status` | `backlog` | `backlog`, `in-progress`, `review`, `done`, `cancelled` |
| `priority` | `medium` | `low`, `medium`, `high` |
| `type` | `task` | `task`, `bug`, `spike` |

Tickets expose a revision value. An update that supplies `--revision` succeeds only when that value matches the ticket's current revision; otherwise it reports a conflict.

Cancellation requires a nonblank reason. The current reason is stored on the Ticket and a cancellation Note is appended in the same transaction. Leaving `cancelled` clears the current reason but does not remove historical Notes. Area movement preserves the Ticket key and requires revision protection. Appending an ordinary Note does not mutate the Ticket revision.

## Storage

All persistent application data, including directory-to-project contexts, is stored in SQLite at:

```text
~/.config/karya/karya.db
```

This replaces the former filesystem/Markdown design. Directory contexts use canonical paths and never create files in selected repositories. There is no migration path from the former layout and no backward compatibility layer: the SQLite implementation must not scan, import, or write the prior project folders, TOML config, YAML frontmatter, or `ticket.md` files.

## CLI Contract

The command groups are:

```text
project create | list | get | delete
use
area    create | list | get | delete
ticket  create | list | get | update | delete
ticket note add | list
```

`karya use <PROJECT_KEY>` associates the canonical current directory with a validated project. Area and Ticket commands use the nearest associated ancestor when `--project` is omitted. An explicit `--project <PROJECT_KEY>` overrides directory context for that invocation without mutating it. If neither exists, the command explains how to provide one.

Every command that returns a resource or collection supports `--json`. This is the stable machine-readable interface for agents. The CLI is the supported local write surface for agents.

`karya docs` prints the embedded agent guide without opening the database. It
is the first command an unfamiliar agent should run.

Example workflow:

```bash
karya project create "Karya" --key KARYA
karya use KARYA
karya area create "Architecture"
karya ticket create "Add SQLite storage" --area architecture --priority high
karya ticket get KARYA-42 --json
karya ticket update KARYA-42 --status in-progress --revision 3
```

## Web UI and API

`karya serve [--port 8787]` serves the embedded UI locally. The UI and HTTP API are the user's surface: they expose project, Epic, Ticket, parent, cancellation, and Note data, and let the user create projects, Epics, Tickets and Notes, edit a Ticket's title, description, Epic, type, priority, flag and status, and edit an Epic's name, description and status. Writes go through the same service methods as the CLI and MCP. Ticket edits require the revision that was read, and a conflict is shown rather than overwritten; Epic edits carry no revision and the store enforces their rules. Every write accepts only same-origin JSON requests, because the Tailscale listener has no authentication and the public hostname's Cloudflare Access cookie is ambient. Nothing can be deleted. `--listen host:port` (repeatable) replaces the default `127.0.0.1:<port>` binding. Every request (UI, API and `/mcp`) must carry a `Host` that is a listen address, a localhost name for a loopback listener, or an `--allowed-host` name; anything else gets 421, so a DNS-rebinding page can't use a browser to reach the unauthenticated listeners.

Epic routes (JSON, under `/api/v1`):

- `GET /projects/:key/epics` lists a project's epics; `GET /projects/:key/epics/:slug` returns one. `GET /epics[?status=open|done]` lists every project's epics, each with a `project_key`, for cross-project views. An Epic carries `name`, `slug` (fixed), `description` (markdown), `status` (`open` or `done`), timestamps and `progress` (`total`, `done`, `cancelled`, `open`). Ticket JSON carries `epic_id`, never null. Empty lists are `[]`.
- `POST /projects/:key/epics` takes `name`, optional `slug` and optional `description`; 201, 400 for bad input, 409 for a taken slug or the reserved `misc`.
- `PATCH /projects/:key/epics/:slug` takes any of `name`, `description` and `status` (`open` or `done`); 200 with the epic. 400 for bad input or an empty patch, 404 for an unknown project or epic, 409 with the service's message when a rule refuses: open tickets keep an epic from being marked done, and the built-in `misc` epic cannot be renamed or marked done (its description can be edited).
- Ticket create requires `epic` (400 listing the open epics otherwise); creating, moving or reopening a ticket in a done Epic is a 409 whose message says so. The PATCH ticket route returns that message instead of the stale-revision text.

The UI is a hash-routed Svelte app. A project has three views behind one switcher, list, board and Epics:

- `#/KARYA` and `?view=board`: the tickets, filterable by epic (`?epic=slug`). List or board is remembered; Epics is not.
- `#/KARYA/epics`: one row per epic with its status, a progress bar and "done / total" (cancelled tickets count in neither), and the first line of its description. Done epics are behind "Show done"; Misc is last. "New epic" asks for a name and a description (also a palette action).
- `#/KARYA/epic/<slug>` (and `.../<slug>/KARYA-6` with a ticket open): an epic's page with name, status, progress, description edited in place with the same write/preview editor as a ticket, Rename and Mark done / Reopen (neither for Misc; a refusal is shown as a toast with the server's message), and its tickets in the list or board. Its filters default to every status, since finished tickets are the progress.
- The ticket panel links to the ticket's epic and moves it to another open epic. The new-ticket dialog requires an epic: the one being viewed or filtered, else Misc; done epics are not offered. The sidebar lists the current project's open epics with their done/total, and Home lists "Active epics": open non-Misc epics with a ticket in progress or in review.
## MCP Endpoint

With `--mcp-token-file`, `karya serve` also serves MCP over streamable HTTP at `/mcp` in stateless mode. Every request must carry `Authorization: Bearer <token>` matching a line of the token file (mode `600`, tokens of at least 32 characters, compared in constant time). Because every request is token-checked, the SDK's localhost DNS-rebinding guard is disabled so a local reverse proxy such as cloudflared can forward requests.

Tools wrap the service layer one to one, so they share its validation, revision checks, and cancellation rules: `list_projects`, `create_project`, `list_areas`, `create_area`, `list_tickets`, `get_ticket` (ticket plus notes), `create_ticket`, `update_ticket` (revision required), `add_note`, and `list_notes`. Ticket tools default the project to the ticket key's prefix. No tool deletes anything; deletion remains an explicit CLI action.

## Agent Safety

Agents must use CLI commands or MCP tools for writes, never the HTTP API, and must never open or modify `karya.db` directly. Before any mutation, an agent discovers the target project and lists or gets the relevant Area or Ticket. Deletes and other destructive actions require explicit user direction. Agents should use `--json` for discovery and use the revision returned by a ticket read when updating a ticket.
