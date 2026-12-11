# Karya

Karya is a project tracker for one person and their AI agents. It uses a SQLite-backed CLI, an embedded web UI (browsing and editing), and an optional token-protected MCP endpoint so agents on other devices can share one tracker. Project-scoped CLI commands can resolve a persisted working-directory context.

## Architecture

- Database: `~/.config/karya/karya.db`
- Hierarchy: `Project -> Epic -> Ticket -> Note`. An epic is a finite piece of related work in one project, with a description (the goal and what finished means) and a status, `open` or `done`. Every ticket belongs to exactly one epic, and every project has a built-in `misc` epic for small work that belongs to no larger effort; it cannot be deleted, renamed or marked done.
- Project keys: uppercase alphanumeric, for example `KARYA` or `APP2`
- Project status, set by the user and never computed, with an optional note and the date it was set: `active` (default), `experiment`, `stable`, `paused`, `abandoned`. It affects only how the project is shown; its epics and tickets are untouched. Changing the status without a note clears the old note.
- Ticket keys: `<PROJECT_KEY>-<number>`, for example `KARYA-42`
- No migration or backward compatibility: the SQLite implementation does not read, import, or preserve the former filesystem layout.
- Agents write through the CLI or the MCP endpoint. The user can also create and edit in the web UI. Only the CLI deletes.

Ticket enums:

| Field | Values | Default |
| --- | --- | --- |
| `status` | `backlog`, `in-progress`, `review`, `done`, `cancelled` | `backlog` |
| `priority` | `low`, `medium`, `high` | `medium` |
| `type` | `task`, `bug`, `spike` | `task` |

## CLI Contract

Every command that returns a resource or collection accepts `--json` for machine-readable output. Run `karya use <PROJECT_KEY>` from a project root to associate its canonical path with that project. Karya stores the association in its SQLite database outside the repository and creates no repository file. Epic and Ticket commands resolve the nearest associated ancestor; `--project <PROJECT_KEY>` remains an explicit one-command override and does not change saved context. Without either scope, Karya returns an actionable error. Use `--db <path>` to override the database location, including its contexts, in a test environment.

```text
karya project create <name> --key <PROJECT_KEY> [--json]
karya project list [--json]
karya project get <PROJECT_KEY> [--json]
karya project update <PROJECT_KEY> [--status active|experiment|stable|paused|abandoned] [--note <text>] [--json]
karya project delete <PROJECT_KEY> --yes
karya use <PROJECT_KEY> [--json]

karya epic create <name> [--project <PROJECT_KEY>] [--slug <slug>] [--description <text>] [--json]
karya epic update <epic> [--project <PROJECT_KEY>] [--name <name>] [--description <text>] [--status open|done] [--json]
karya epic list [--project <PROJECT_KEY>] [--all | --status open|done] [--json]
karya epic get <epic> [--project <PROJECT_KEY>] [--json]
karya epic delete <epic> [--project <PROJECT_KEY>] --yes

karya ticket create <title> --epic <epic> [--project <PROJECT_KEY>] [--parent <TICKET_KEY>] \
  [--description <text>] [--type task|bug|spike] [--priority low|medium|high] [--json]
karya ticket list [--project <PROJECT_KEY>] [--epic <epic>] [--parent <TICKET_KEY>] [--status <status>] \
  [--type <type>] [--priority <priority>] [--search <text>] [--flagged=true|false] [--json]
karya ticket get <TICKET_KEY> [--project <PROJECT_KEY>] [--json]
karya ticket update <TICKET_KEY> [--project <PROJECT_KEY>] [--title <title>] [--description <text>] \
  [--epic <epic>] [--type <type>] [--priority <priority>] [--status <status>] \
  [--reason <text>] [--flagged=true|false] [--revision <revision>] [--json]
karya ticket note add <TICKET_KEY> <body> [--project <PROJECT_KEY>] [--actor <label>] [--json]
karya ticket note list <TICKET_KEY> [--project <PROJECT_KEY>] [--json]
karya ticket attachment add <TICKET_KEY> <FILE>... [--name <name>] [--actor <label>] [--project <PROJECT_KEY>] [--json]
karya ticket attachment list <TICKET_KEY> [--project <PROJECT_KEY>] [--json]
karya ticket attachment delete <TICKET_KEY> <name> [--project <PROJECT_KEY>] --yes
karya ticket delete <TICKET_KEY> [--project <PROJECT_KEY>] --yes
```

`ticket update --revision <revision>` provides optimistic conflict protection. Supply the revision returned by a preceding `ticket get` or `ticket list`; the update must fail if the ticket has changed since that revision was read.

`epic list` shows open epics only; `--all` adds done ones and `--status done` shows only those. An epic's slug is fixed when it is created. `epic update --status done` is refused while any of its tickets is in `backlog`, `in-progress` or `review`. Nothing can be created in, moved into or reopened inside a done epic: reopen the epic with `--status open` if the goal is the same, otherwise start a new epic. `ticket create` without `--epic` fails and lists the project's open epics. Every epic read returns `progress` (`total`, `done`, `cancelled`, `open`).

`cancelled` requires `--reason`; Karya stores the current reason and appends a timestamped cancellation Note. A child created with `--parent` remains queryable through `ticket list --parent`. Move a Ticket to another open epic with `ticket update --epic <slug> --revision <revision>`; a ticket always has an epic, so it cannot be cleared. Notes are append-only, receive Karya-generated UTC timestamps, and may have an optional unauthenticated actor label.

**Images.** A ticket can hold PNG, JPEG, WebP and GIF images of up to 10 MB (`ticket create` and `ticket note add` also take `--attach <file>`, repeatable). They show together on the ticket, and inside a description or note wherever its text says `![alt](attachment:NAME)`. Names are unique within a ticket, so that text can be written before the image is added. The files are in `files/` beside the database, one per image, and go when the image or its ticket is deleted.

## Usage Examples

```bash
# Create and inspect a project.
karya project create "Karya" --key KARYA
karya project get KARYA --json

# Associate this project root once, then use contextual scope.
karya use KARYA --json
karya epic create "Architecture" --description "Goal: a SQLite store. Done when storage is migrated."
karya ticket create "Add SQLite storage" --epic architecture \
  --type task --priority high
karya ticket list --status backlog --json

# Read before updating, then protect the update with the observed revision.
karya ticket get KARYA-42 --json
karya ticket update KARYA-42 --status in-progress --revision 3

# Override context for one command without changing it.
karya ticket list --project OTHER --json
```

## Web UI

`karya serve [--port 8787]` binds to `127.0.0.1`. The embedded UI and HTTP API are for the user: browsing, creating and editing. Only images can be deleted through them.

The UI is a Svelte 5 + Vite + TypeScript app in `web/`, styled with Tailwind v4 and shadcn-svelte (components copied into `web/src/lib/components/ui/`). It builds into `cmd/web/`, which the Go binary embeds, so the server needs no Node at runtime. The built files are committed, so `go build` alone produces a working binary.

```bash
make web            # npm ci + vite build into cmd/web/ (needs Node 22+)
make build          # go build, embedding whatever is in cmd/web/

# Frontend development: run the API on :8787, then Vite on :5173 with /api proxied to it.
karya serve &
cd web && npm run dev
cd web && npm run check   # svelte-check + tsc
```

Views: Home (`#/`) shows every project with its open/active/flagged counts, then flagged, in-progress and in-review tickets across projects and the most recently updated ones. A project (`#/KARYA`) has a list view and a board (`?view=board`, columns backlog / in-progress / review / done, cancelled collapsed) where dragging a card to another column changes its status (dropping on Cancelled asks for a reason); the last view chosen is remembered. A third view, Epics (`#/KARYA/epics`), lists the project's epics with a progress bar each (done out of total, cancelled left out), Misc last and done epics behind a "Show done" toggle. An epic page (`#/KARYA/epic/<slug>`) shows its status, progress and editable markdown description above its tickets as a list or board, with Rename, Mark done and Reopen (not for Misc); the server's refusal to mark an epic done while tickets are open is shown as a toast. The sidebar lists the current project's open epics; projects are grouped by status, each with a badge: active and experiment under Projects, then Stable, then an "Inactive" group (paused and abandoned) at the bottom, closed by default. On a desktop the sidebar's edge can be dragged to resize it (remembered in the browser, double-click resets it), or far left to close it. A project page starts with its status, note and date, and Edit changes them. Home leaves out the tickets and epics of inactive projects, whose cards sit behind a "Show inactive" toggle. Home has an "Active epics" section for open epics with work in progress or in review. Routes are hash-based (`#/KARYA/KARYA-6` opens a ticket, `#/_/KARYA-6` opens it over Home, filters go in the query such as `?status=all&epic=ui`), so the Go side stays a plain static file server. Never edit `cmd/web/` by hand; change `web/` and rebuild.

The server keeps the embedded UI in memory, gzipped once at startup, and sends it compressed to clients that accept gzip. Vite's content-hashed `/assets/*` are cached for a year (`immutable`); `index.html` and other unhashed files are revalidated on every load (`no-cache` plus a content `ETag`, so an unchanged page costs a 304). After the first visit, a reload transfers a few hundred bytes.

Editing: the ticket panel edits the title (click it) and the markdown description (with a preview), has pickers for status, priority, type and epic, a flag toggle, and a form for adding notes (Ctrl/Cmd+Enter submits). "New ticket" in a project's header creates a ticket, optionally under a parent; the + beside Projects in the sidebar creates a project; "New epic" in the Epics view (or the palette) creates an epic with a name and description. A new ticket needs an epic: the one on screen is preselected, otherwise Misc, and done epics aren't offered. Every ticket edit sends the revision on screen, so a change made elsewhere in the meantime is reported and reloaded instead of overwritten. An image dropped, pasted or picked while in a description or note editor goes into the text at the cursor; anywhere else on the ticket it only joins the Images strip under the description, which shows all of them. Clicking one opens it full size, where it can be removed. Photos are scaled to at most 2560 px in the browser and lose their location data. Text can show only Karya's own images: other image addresses become links, and the page's Content-Security-Policy blocks them. Unsaved panel text survives closing the panel, not reloading the page; if the field it edits has changed since, replacing it takes an explicit choice.

**Live updates:** changes made elsewhere (agents, the CLI, other devices) show up by themselves. While its tab is visible the page asks `/api/v1/changes` for a marker every 5 seconds, and at once on returning to the tab; when the marker differs it reloads what it shows, quietly. It waits while a card is dragged, a save is running or the command palette is open. Unsaved text is never touched, and if the server can't be reached the page keeps what it has and tries again.

**Command palette** (⌘K / Ctrl+K, or the search button in the header): jump to a project by key or name, or to a ticket by key or title across all projects (typing an exact key such as `karya-7` puts it first), switch view, pick a theme, or open the shortcut list. Tickets load when it first opens and are cached, then reloaded after a change (or in the background if the copy is over 30 seconds old). Its entries are data in `web/src/lib/commands.svelte.ts`.

**Keyboard shortcuts** (`?` lists them; the registry is `web/src/lib/shortcuts.svelte.ts`). They are off while typing in a field or while a dialog or menu is open, except ⌘K / Ctrl+K and Esc.

| Keys | Action |
| --- | --- |
| `/` | Focus the search filter (opens the palette on Home); Enter, or Esc on an empty box, leaves it |
| `g h`, `g l`, `g b` | Home, list view, board view |
| `j`, `k` | Select the next or previous ticket in the list or board (also on Home) |
| `Enter` | Open the selected ticket |
| `[`, `]` | Previous or next ticket while the panel is open, in the order of the list behind it |
| `Esc` | Close, or clear the selection |

**Theme:** light, dark or system (the default, which follows the system live), chosen at the bottom of the sidebar or in the palette and kept in the browser (`localStorage` `karya:theme`).

**Phones:** the sidebar becomes a drawer, filters sit behind a Filters button showing how many are active, the board scrolls sideways one column at a time, and tap targets are at least 40px.

## MCP Server

`karya serve` can also serve MCP (streamable HTTP) at `/mcp`, so agents on any device share one database:

```bash
openssl rand -hex 32 > ~/.config/karya/mcp-tokens && chmod 600 ~/.config/karya/mcp-tokens
karya serve --listen 127.0.0.1:8787 --listen 100.x.y.z:8787 \
  --mcp-token-file ~/.config/karya/mcp-tokens

# on each device
claude mcp add --transport http karya http://<server>:8787/mcp \
  --header "Authorization: Bearer <token>"
```

- `--listen host:port` may repeat; without it Karya listens on `127.0.0.1:<port>`.
- Requests are answered only when their `Host` is a listen address (or `localhost`/`127.0.0.1`/`[::1]` for a loopback listener); others get 421, which stops DNS-rebinding pages from reaching the unauthenticated listeners. Behind a tunnel or proxy, add the public name with `--allowed-host karya.example.com` (repeatable; a name without a port matches any port).
- `--mcp-token-file` enables `/mcp`. It holds one token per line (`#` comments allowed), each at least 32 characters, and must be mode `600`. Every MCP request needs `Authorization: Bearer <token>`; without the flag there is no MCP endpoint.
- Clients receive a complete usage guide as the MCP server instructions when they connect, so a device needs no other setup.
- Tools: `list_projects`, `create_project`, `update_project` (`status`, `status_note`), `list_epics` (open epics; `include_done` adds done ones), `get_epic`, `create_epic` (with `description`), `update_epic` (`name`, `description`, `status`), `list_tickets` (`epic` filter), `get_ticket` (with notes), `create_ticket` (`epic` required), `update_ticket` (requires `revision`; `epic` moves it), `add_note`, `list_notes`, `get_attachment` (shows an image), `upload_attachment` (returns a `curl` command with a single-use address under `/upload/`, valid 15 minutes, because an image is too large to send as a tool argument). Ticket tools infer the project from the ticket key. There are no delete tools; deletes stay a CLI action on the server.
- The web UI is unauthenticated. Expose it beyond localhost or a private network only behind an access proxy such as Cloudflare Access.

## HTTP API

Reads are `GET|HEAD` on `/api/v1/projects`, `/api/v1/projects/{KEY}`, `/api/v1/projects/{KEY}/epics`, `/api/v1/projects/{KEY}/epics/{SLUG}`, `/api/v1/epics` (every project's epics, each with `project_key`; `?status=open|done`), `/api/v1/tickets?project=P`, `/api/v1/tickets/{KEY}?project=P` `/api/v1/tickets/{KEY}/notes?project=P`, `/api/v1/tickets/{KEY}/attachments?project=P` and `/api/v1/files/{FILE}` (an image). Ticket routes require the `project` query parameter. `/api/v1/changes` returns `{"marker"}`, a string that differs after any change to the database, whoever made it; it can also differ when nothing changed (after a restart, say), and its content means nothing.

The web UI writes through these routes. They wrap the same service methods as the CLI and MCP:

| Route | JSON body | Success |
| --- | --- | --- |
| `POST /api/v1/projects` | `key`, `name` | 201, project |
| `PATCH /api/v1/projects/{KEY}` | at least one of `status`, `status_note` | 200, project |
| `POST /api/v1/projects/{KEY}/epics` | `name`, `slug?`, `description?` | 201, epic |
| `PATCH /api/v1/projects/{KEY}/epics/{SLUG}` | at least one of `name`, `description`, `status` (`open` or `done`) | 200, epic; 409 with the reason when a rule refuses it |
| `POST /api/v1/tickets?project=P` | `title`, `description?`, `epic`, `type?`, `priority?`, `parent?` | 201, ticket |
| `PATCH /api/v1/tickets/{KEY}?project=P` | `revision`, and at least one of `title`, `description`, `epic` (slug of an open epic), `type`, `priority`, `flagged`, `status`; `reason` with `cancelled` only | 200, ticket |
| `POST /api/v1/tickets/{KEY}/notes?project=P` | `body`, `actor?` (default `web`) | 201, note |
| `POST /api/v1/tickets/{KEY}/attachments?project=P&name=N` | not JSON: the image itself, with an `image/*` Content-Type, at most 10 MB | 201, attachment |
| `DELETE /api/v1/files/{FILE}` | none | 200, the removed attachment |

Every write must be same-origin: `Sec-Fetch-Site` must be `same-origin` or `none` (without it, an `Origin`, if sent, must match the host), else 403. This matters because the Tailscale address has no login and the public one relies on a Cloudflare Access cookie. The body must be `application/json` (415), one object of at most 256 KB (413), with no unknown fields (400). Other errors are 400 for invalid input, 404 for something that doesn't exist, and 409 for a stale `revision` or a duplicate key or slug. Images are the only thing with a delete route, and every other method answers 405.

## Agent Workflow

Agents use the CLI, not SQLite or the web API, to mutate tracker data:

1. Run `karya docs` to print the complete guide for the installed binary.
2. Discover the project with `karya project list --json` or `karya project get <key> --json`.
3. Select the project root with `karya use <key> --json` when it has no context yet.
4. Before creating a Ticket, list the project's epics and pick the right open one, or create one with a description stating the goal and what finished means. Use `misc` only for small unrelated work. Mark an epic done when its work is finished and none of its tickets are open.
5. Before creating or changing an Epic or Ticket, list or get the relevant project-scoped records with `--json`.
6. For ticket updates, read the ticket first and pass its revision with `--revision`; re-read and reconsider after a conflict rather than blindly retrying.
7. Run `delete` only when the user explicitly requests a destructive operation.

## Development

```bash
make build
make test
make clean
```
