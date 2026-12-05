# Karya

Karya is a project tracker for one person and their AI agents. It uses a SQLite-backed CLI, an embedded web UI (browsing and editing), and an optional token-protected MCP endpoint so agents on other devices can share one tracker. Project-scoped CLI commands can resolve a persisted working-directory context.

## Architecture

- Database: `~/.config/karya/karya.db`
- Hierarchy: `Project -> Area -> Ticket`
- Project keys: uppercase alphanumeric, for example `KARYA` or `APP2`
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

Every command that returns a resource or collection accepts `--json` for machine-readable output. Run `karya use <PROJECT_KEY>` from a project root to associate its canonical path with that project. Karya stores the association in its SQLite database outside the repository and creates no repository file. Area and Ticket commands resolve the nearest associated ancestor; `--project <PROJECT_KEY>` remains an explicit one-command override and does not change saved context. Without either scope, Karya returns an actionable error. Use `--db <path>` to override the database location, including its contexts, in a test environment.

```text
karya project create <name> --key <PROJECT_KEY> [--json]
karya project list [--json]
karya project get <PROJECT_KEY> [--json]
karya project delete <PROJECT_KEY> --yes
karya use <PROJECT_KEY> [--json]

karya area create <name> [--project <PROJECT_KEY>] [--slug <slug>] [--json]
karya area list [--project <PROJECT_KEY>] [--json]
karya area get <area> [--project <PROJECT_KEY>] [--json]
karya area delete <area> [--project <PROJECT_KEY>] --yes

karya ticket create <title> [--project <PROJECT_KEY>] [--area <area>] [--parent <TICKET_KEY>] \
  [--description <text>] [--type task|bug|spike] [--priority low|medium|high] [--json]
karya ticket list [--project <PROJECT_KEY>] [--area <area>] [--parent <TICKET_KEY>] [--status <status>] \
  [--type <type>] [--priority <priority>] [--search <text>] [--flagged=true|false] [--json]
karya ticket get <TICKET_KEY> [--project <PROJECT_KEY>] [--json]
karya ticket update <TICKET_KEY> [--project <PROJECT_KEY>] [--title <title>] [--description <text>] \
  [--area <area>] [--type <type>] [--priority <priority>] [--status <status>] \
  [--reason <text>] [--flagged=true|false] [--revision <revision>] [--json]
karya ticket note add <TICKET_KEY> <body> [--project <PROJECT_KEY>] [--actor <label>] [--json]
karya ticket note list <TICKET_KEY> [--project <PROJECT_KEY>] [--json]
karya ticket delete <TICKET_KEY> [--project <PROJECT_KEY>] --yes
```

`ticket update --revision <revision>` provides optimistic conflict protection. Supply the revision returned by a preceding `ticket get` or `ticket list`; the update must fail if the ticket has changed since that revision was read.

`cancelled` requires `--reason`; Karya stores the current reason and appends a timestamped cancellation Note. A child created with `--parent` remains queryable through `ticket list --parent`. Move a Ticket with `ticket update --area <slug> --revision <revision>` or clear its Area with `--area=""`. Notes are append-only, receive Karya-generated UTC timestamps, and may have an optional unauthenticated actor label.

## Usage Examples

```bash
# Create and inspect a project.
karya project create "Karya" --key KARYA
karya project get KARYA --json

# Associate this project root once, then use contextual scope.
karya use KARYA --json
karya area create "Architecture"
karya ticket create "Add SQLite storage" --area architecture \
  --type task --priority high
karya ticket list --status backlog --json

# Read before updating, then protect the update with the observed revision.
karya ticket get KARYA-42 --json
karya ticket update KARYA-42 --status in-progress --revision 3

# Override context for one command without changing it.
karya ticket list --project OTHER --json
```

## Web UI

`karya serve [--port 8787]` binds to `127.0.0.1`. The embedded UI and HTTP API are for the user: browsing, creating and editing. Nothing can be deleted through them.

The UI is a Svelte 5 + Vite + TypeScript app in `web/`, styled with Tailwind v4 and shadcn-svelte (components copied into `web/src/lib/components/ui/`). It builds into `cmd/web/`, which the Go binary embeds, so the server needs no Node at runtime. The built files are committed, so `go build` alone produces a working binary.

```bash
make web            # npm ci + vite build into cmd/web/ (needs Node 22+)
make build          # go build, embedding whatever is in cmd/web/

# Frontend development: run the API on :8787, then Vite on :5173 with /api proxied to it.
karya serve &
cd web && npm run dev
cd web && npm run check   # svelte-check + tsc
```

Views: Home (`#/`) shows every project with its open/active/flagged counts, then flagged, in-progress and in-review tickets across projects and the most recently updated ones. A project (`#/KARYA`) has a list view and a board (`?view=board`, columns backlog / in-progress / review / done, cancelled collapsed) where dragging a card to another column changes its status (dropping on Cancelled asks for a reason); the last view chosen is remembered. Routes are hash-based (`#/KARYA/KARYA-6` opens a ticket, `#/_/KARYA-6` opens it over Home, filters go in the query such as `?status=all&area=ui`), so the Go side stays a plain static file server. Never edit `cmd/web/` by hand; change `web/` and rebuild.

The server keeps the embedded UI in memory, gzipped once at startup, and sends it compressed to clients that accept gzip. Vite's content-hashed `/assets/*` are cached for a year (`immutable`); `index.html` and other unhashed files are revalidated on every load (`no-cache` plus a content `ETag`, so an unchanged page costs a 304). After the first visit, a reload transfers a few hundred bytes.

Editing: the ticket panel edits the title (click it) and the markdown description (with a preview), has pickers for status, priority, type and area, a flag toggle, and a form for adding notes (Ctrl/Cmd+Enter submits). "New ticket" in a project's header creates a ticket, optionally under a parent; the + beside Projects in the sidebar creates a project; areas are created from any area picker. Every ticket edit sends the revision on screen, so a change made elsewhere in the meantime is reported and reloaded instead of overwritten. Unsaved panel text survives closing the panel, not reloading the page; if the field it edits has changed since, replacing it takes an explicit choice.

**Command palette** (⌘K / Ctrl+K, or the search button in the header): jump to a project by key or name, or to a ticket by key or title across all projects (typing an exact key such as `karya-7` puts it first), switch view, pick a theme, or open the shortcut list. Tickets load when it first opens and are cached, then reloaded after a change made in the page (or in the background if the copy is over 30 seconds old). Its entries are data in `web/src/lib/commands.svelte.ts`.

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
- Tools: `list_projects`, `create_project`, `list_areas`, `create_area`, `list_tickets`, `get_ticket` (with notes), `create_ticket`, `update_ticket` (requires `revision`), `add_note`, `list_notes`. Ticket tools infer the project from the ticket key. There are no delete tools; deletes stay a CLI action on the server.
- The web UI is unauthenticated. Expose it beyond localhost or a private network only behind an access proxy such as Cloudflare Access.

## HTTP API

Reads are `GET|HEAD` on `/api/v1/projects`, `/api/v1/projects/{KEY}`, `/api/v1/projects/{KEY}/areas`, `/api/v1/tickets?project=P`, `/api/v1/tickets/{KEY}?project=P` and `/api/v1/tickets/{KEY}/notes?project=P`. Ticket routes require the `project` query parameter.

The web UI writes through these routes. They wrap the same service methods as the CLI and MCP:

| Route | JSON body | Success |
| --- | --- | --- |
| `POST /api/v1/projects` | `key`, `name` | 201, project |
| `POST /api/v1/projects/{KEY}/areas` | `name`, `slug?` | 201, area |
| `POST /api/v1/tickets?project=P` | `title`, `description?`, `area?`, `type?`, `priority?`, `parent?` | 201, ticket |
| `PATCH /api/v1/tickets/{KEY}?project=P` | `revision`, and at least one of `title`, `description`, `area` (slug; `""` clears), `type`, `priority`, `flagged`, `status`; `reason` with `cancelled` only | 200, ticket |
| `POST /api/v1/tickets/{KEY}/notes?project=P` | `body`, `actor?` (default `web`) | 201, note |

Every write must be same-origin: `Sec-Fetch-Site` must be `same-origin` or `none` (without it, an `Origin`, if sent, must match the host), else 403. This matters because the Tailscale address has no login and the public one relies on a Cloudflare Access cookie. The body must be `application/json` (415), one object of at most 256 KB (413), with no unknown fields (400). Other errors are 400 for invalid input, 404 for something that doesn't exist, and 409 for a stale `revision` or a duplicate key or slug. There are no delete routes, and every other method answers 405.

## Agent Workflow

Agents use the CLI, not SQLite or the web API, to mutate tracker data:

1. Run `karya docs` to print the complete guide for the installed binary.
2. Discover the project with `karya project list --json` or `karya project get <key> --json`.
3. Select the project root with `karya use <key> --json` when it has no context yet.
4. Before creating or changing an Area or Ticket, list or get the relevant project-scoped records with `--json`.
5. For ticket updates, read the ticket first and pass its revision with `--revision`; re-read and reconsider after a conflict rather than blindly retrying.
6. Run `delete` only when the user explicitly requests a destructive operation.

## Development

```bash
make build
make test
make clean
```
