# Karya — CLAUDE.md

## Product Contract

Karya is a project tracker for a single human and AI agents. Its architecture is SQLite at `~/.config/karya/karya.db`, a CLI write interface, an embedded web UI and HTTP API through which the user browses, creates and edits (and deletes only images), and an optional bearer-token MCP endpoint (`karya serve --mcp-token-file`) through which agents on other devices share one server. There is no migration from, or backward compatibility with, the former filesystem/Markdown store. Working-directory project contexts are stored in SQLite and create no repository files.

## Build and Test

- Language: Go, distributed as a single `karya` binary.
- Build: `make build` produces `./karya`.
- Test: `make test` runs `go test ./...`.
- Clean: `make clean` removes the built binary.
- Install: `make install` installs `/usr/local/bin/karya` and requires appropriate privileges.
- Go binary on this machine: `/usr/local/go/bin/go`.
- Web UI: `make web` runs `npm ci` and `vite build` in `web/`, writing into `cmd/web/`. Commit the rebuilt `cmd/web/` with the `web/` change. `cd web && npm run check` type-checks it.

Run `make test` after Go changes. After `web/` changes, run `npm run check`, `make web`, `make build`, and look at the pages headless against a copy of the database (`sqlite3 ~/.config/karya/karya.db ".backup <copy>"`, then `karya serve --db <copy> --port <port>`). Documentation-only changes do not require a build or test run.

## Target Model

```
Project -> Epic -> Ticket -> Note
```

- An epic is a finite piece of related work in one project: name, fixed slug, markdown description (goal and what finished means), status `open`/`done`, ticket `progress`. Every ticket belongs to exactly one epic.
- Every project has a built-in `misc` epic (small work that belongs to no larger effort); it cannot be deleted, renamed or marked done.
- An epic can be marked done only when none of its tickets is in backlog, in-progress or review. Nothing can be created in, moved into or reopened inside a done epic; a new goal in the same part of a product is a new epic.

- Project keys are uppercase alphanumeric, for example `KARYA`.
- Project status: `active` (default), `experiment`, `stable`, `paused`, `abandoned`, with an optional note. Set by the user, never computed; it only affects how the project is shown.
- Ticket keys are `<PROJECT_KEY>-<number>`, for example `KARYA-42`.
- Ticket status: `backlog`, `in-progress`, `review`, `done`, `cancelled`.
- Ticket priority: `low`, `medium`, `high`.
- Ticket type: `task`, `bug`, `spike`.
- Ticket updates may use `--revision` for optimistic conflict protection.

Run `karya use <PROJECT_KEY>` to associate a project root. Epic and Ticket operations use the nearest associated ancestor unless `--project <PROJECT_KEY>` explicitly overrides it for one command. Commands that return a resource or collection support `--json`. Tickets support creation-only parents, revision-safe epic moves, cancellation reasons, and append-only timestamped Notes through `ticket note add/list`.

## Agent Rules

- Never write to, query for mutation through, or otherwise modify `~/.config/karya/karya.db` directly. Use the CLI.
- Before any mutation, discover the project and list or get the relevant Epic or Ticket. Before creating a ticket, list the project's epics and pick the right open one or create one with a description; use `misc` only for small unrelated work. Use `--json` for machine-readable discovery.
- Before updating a ticket, get it and pass its observed revision with `--revision` when conflict protection is needed.
- Do not run `delete` or another destructive action without explicit user authorization.
- The UI and HTTP API are for the user; agents never write through them. Writes (create project, epic, ticket and note; edit a project's status, an epic or a ticket) are listed in `writeRoute` in `internal/api/write.go`. Every write route must read its body through `decodeWrite` (same-origin check, JSON Content-Type, unknown fields rejected); the two image routes in `internal/api/files.go` carry no JSON and have an equivalent guard. Ticket edits must require `revision`. Images are the only thing with a delete route. Ticket text must not load anything from another site: `renderMarkdown` and the Content-Security-Policy in `static.go` see to that. `api.HostGuard` (wrapping the whole server in `cmd/serve.go`) must stay: it answers only Karya's own Host names, which is what stops DNS rebinding.
- MCP tools must wrap service methods without bypassing their validation, and must not include delete tools. In the web UI, every loading effect must read `changes.version`, report failures through `loadFailed` and show no sign of loading when it only reloads what is already shown: reloads happen at any moment (`web/src/lib/live.svelte.ts`). `/mcp` must always require a bearer token; `/upload/` accepts only the single-use addresses `upload_attachment` hands out.

## Target Layout

The implementation uses this layout:

```text
karya/
├── main.go                    # entry point
├── Makefile                   # build, test, install, clean
├── cmd/                       # Cobra root, project, epic, ticket, and serve commands
├── cmd/web/                   # built UI (output of `make web`, committed, embedded; never edit by hand)
├── web/                       # UI source: Svelte 5 + Vite + TS, Tailwind v4, shadcn-svelte
└── internal/
    ├── api/                   # web API handlers: reads in handler.go, writes (no deletes) in write.go
    ├── mcpserver/             # MCP tools and bearer-token auth for /mcp
    ├── domain/                # validated entities and enums
    ├── service/               # key-based application operations
    └── sqlite/                # database access and schema migrations
```

Do not retain a filesystem migration or compatibility layer in the target layout.
