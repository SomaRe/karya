# Karya Design Specification

## Purpose

Karya is a local project tracker for a single human and AI agents. It is a Go single binary with a CLI and an MCP endpoint as its agent write interfaces and an embedded web UI where the user browses, creates and edits. One `karya serve` process can act as the shared server for every device.

## Data Model

```
Project -> Epic -> Ticket -> Note
```

- A **Project** is the top-level unit of work. Its key is uppercase alphanumeric, such as `KARYA` or `APP2`.
- An **Epic** is a finite piece of related work in one project. It has a name, a slug that is fixed after creation, a markdown description stating the goal and what finished means, a status (`open` or `done`), and `progress` counts of its tickets (`total`, `done`, `cancelled`, `open`; `open` is backlog + in-progress + review). Returning to the same part of a product with a new goal is a new Epic.
- Every Project has a built-in `misc` Epic, created with the project, for small work that belongs to no larger effort. It cannot be deleted, renamed or marked done; its description can be edited.
- A **Ticket** is a unit of work and belongs to exactly one Epic. Its key is `<PROJECT_KEY>-<number>`, such as `KARYA-42`.
- A Ticket may have one parent Ticket in the same project. Parenting is assigned only when creating the child; child statuses do not roll up automatically.
- A **Note** is an append-only observation with a Karya-generated UTC timestamp and optional unauthenticated actor label.

Tickets have these constrained fields:

| Field | Default | Allowed values |
| --- | --- | --- |
| `status` | `backlog` | `backlog`, `in-progress`, `review`, `done`, `cancelled` |
| `priority` | `medium` | `low`, `medium`, `high` |
| `type` | `task` | `task`, `bug`, `spike` |

Tickets expose a revision value. An update that supplies `--revision` succeeds only when that value matches the ticket's current revision; otherwise it reports a conflict.

Cancellation requires a nonblank reason. The current reason is stored on the Ticket and a cancellation Note is appended in the same transaction. Leaving `cancelled` clears the current reason but does not remove historical Notes. Epic movement preserves the Ticket key and requires revision protection. Epics have no revision.

An Epic can be marked `done` only when none of its Tickets is in `backlog`, `in-progress` or `review`. Tickets cannot be created in, moved into, or reopened inside a done Epic; the Epic must be reopened first. An Epic can be deleted only when it has no Tickets. Creating a Ticket without an Epic is an error that lists the project's open Epic slugs. Appending an ordinary Note does not mutate the Ticket revision.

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
epic    create | update | list | get | delete
ticket  create | list | get | update | delete
ticket note add | list
```

`karya use <PROJECT_KEY>` associates the canonical current directory with a validated project. Epic and Ticket commands use the nearest associated ancestor when `--project` is omitted. An explicit `--project <PROJECT_KEY>` overrides directory context for that invocation without mutating it. If neither exists, the command explains how to provide one.

`epic list` hides done Epics unless given `--all` (or `--status done`). `epic create` takes `--slug` and `--description`; `epic update` takes `--name`, `--description` and `--status open|done`. `ticket create` requires `--epic`; `ticket list` and `ticket update` accept `--epic`.

Every command that returns a resource or collection supports `--json`. This is the stable machine-readable interface for agents. The CLI is the supported local write surface for agents.

`karya docs` prints the embedded agent guide without opening the database. It
is the first command an unfamiliar agent should run.

Example workflow:

```bash
karya project create "Karya" --key KARYA
karya use KARYA
karya epic create "Architecture" --description "Goal: a SQLite store. Done when storage is migrated."
karya ticket create "Add SQLite storage" --epic architecture --priority high
karya ticket get KARYA-42 --json
karya ticket update KARYA-42 --status in-progress --revision 3
karya epic update architecture --status done   # refused while tickets are open
```

## Web UI and API

`karya serve [--port 8787]` serves the embedded UI locally. The UI and HTTP API are the user's surface: they expose project, Area, Ticket, parent, cancellation, and Note data, and let the user create projects, Areas, Tickets and Notes and edit a Ticket's title, description, Area, type, priority, flag and status. Writes go through the same service methods as the CLI and MCP. Ticket edits require the revision that was read, and a conflict is shown rather than overwritten. Every write accepts only same-origin JSON requests, because the Tailscale listener has no authentication and the public hostname's Cloudflare Access cookie is ambient. Nothing can be deleted. `--listen host:port` (repeatable) replaces the default `127.0.0.1:<port>` binding. Every request (UI, API and `/mcp`) must carry a `Host` that is a listen address, a localhost name for a loopback listener, or an `--allowed-host` name; anything else gets 421, so a DNS-rebinding page can't use a browser to reach the unauthenticated listeners.

## MCP Endpoint

With `--mcp-token-file`, `karya serve` also serves MCP over streamable HTTP at `/mcp` in stateless mode. Every request must carry `Authorization: Bearer <token>` matching a line of the token file (mode `600`, tokens of at least 32 characters, compared in constant time). Because every request is token-checked, the SDK's localhost DNS-rebinding guard is disabled so a local reverse proxy such as cloudflared can forward requests.

Tools wrap the service layer one to one, so they share its validation, revision checks, and cancellation rules: `list_projects`, `create_project`, `list_epics` (open epics; `include_done` adds done ones), `get_epic`, `create_epic` (with `description`), `update_epic` (`name`, `description`, `status`), `list_tickets` (`epic` filter), `get_ticket` (ticket plus notes), `create_ticket` (`epic` required), `update_ticket` (revision required; `epic` moves the ticket), `add_note`, and `list_notes`. The server instructions tell an agent to list the project's epics before creating tickets, to pick one or create one with a goal description, to use `misc` only for small unrelated work, not to create an epic for one or two tickets, and to mark an epic done when its work is finished. Ticket tools default the project to the ticket key's prefix. No tool deletes anything; deletion remains an explicit CLI action.

## Agent Safety

Agents must use CLI commands or MCP tools for writes, never the HTTP API, and must never open or modify `karya.db` directly. Before any mutation, an agent discovers the target project and lists or gets the relevant Epic or Ticket. Before creating a Ticket, an agent lists the project's Epics and picks the right open one or creates one with a description; `misc` is only for small unrelated work. Deletes and other destructive actions require explicit user direction. Agents should use `--json` for discovery and use the revision returned by a ticket read when updating a ticket.
