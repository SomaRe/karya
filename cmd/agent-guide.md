# Karya Agent Guide

Karya is a local SQLite tracker for one human and their AI agents:

```text
Project -> Epic -> Ticket -> Note
```

An Epic is a finite piece of related work in one project, such as "Sync engine
rewrite" or "Offline mode". Every Ticket belongs to exactly one Epic. A Ticket
may also have one parent Ticket in the same project. Notes are append-only
observations and decisions attached to a Ticket.

An Epic has a name, a slug (fixed after creation), a description stating the
goal and what finished means, a status (`open` or `done`), and `progress`
counts of its tickets. Every project has a built-in `misc` Epic for small work
that belongs to no larger effort; it cannot be deleted, renamed or marked
done (its description can be edited).

Use the CLI, or the MCP tools when `karya serve` exposes them, for every
mutation. Never read or write `~/.config/karya/karya.db` directly. The Web UI
and HTTP API are for the user (they can browse, create and edit there); agents
never write through them.

## Required Agent Workflow

1. Run `karya docs` when unfamiliar with the installed Karya version.
2. Discover the project with `karya project list --json` or `project get`.
3. From the project root, run `karya use PROJECT --json` once to select it.
4. Before creating or changing data, list or get the relevant project-scoped
   Epics and Tickets with `--json`.
5. Before creating a Ticket, run `epic list --json` and pick the Epic the work
   belongs to. If none fits and the work is a real effort of its own, create
   one (see Epics below).
6. Immediately before a Ticket update, get it and retain its `revision`.
7. Pass that revision to `ticket update --revision`. On a conflict, re-read the
   Ticket and reconsider the update; never blindly retry stale intent.
8. When all the work in an Epic is finished, mark the Epic done.
9. Never delete anything unless the user explicitly authorizes that exact
   destructive action. Deletions require `--yes`.

Use `--json` for agent-consumed output. JSON is written to stdout and errors to
stderr. Human table output is not a stable machine interface. Project keys are
uppercase alphanumeric, such as `KARYA`; Ticket keys use `KARYA-42`; Epic names
resolve to lowercase ASCII slugs such as `sync-engine`.

`karya use PROJECT` stores the canonical current directory's association in
the Karya SQLite database under the user configuration directory. It creates
no `.karya`, configuration, or other file in the selected directory. Commands
run there or below it use the nearest associated ancestor. An explicit
`--project PROJECT` always overrides that context for one invocation without
changing the saved association. Without either, Karya reports how to pass
`--project` or run `karya use`.

## Values And Semantics

```text
status:   backlog | in-progress | review | done | cancelled
priority: low | medium | high
type:     task | bug | spike
```

A project also has a status the user sets, with an optional `status_note`:
`active` (being worked on), `experiment` (trying it out), `stable` (works and
is in use; few changes expected), `paused` (the user plans to come back) or
`abandoned` (stopped). Don't start work in a paused or abandoned project unless
the user asks, and change a status only when they ask. It does not affect the
project's Epics or Tickets.

A Ticket can have images. They show together on the Ticket; to show one inside
a description or Note as well, refer to it by name: `![alt](attachment:NAME)`.
Names are unique within a Ticket, and characters other than letters, digits,
`.`, `_` and `-` become hyphens. Images from other addresses are not displayed.
When a Ticket has images that matter to the work, look at them.

Ticket creation defaults to `backlog`, `medium`, and `task`. Use `spike` only
when the primary output is knowledge. Scoping and refinement are normal parts
of every Ticket, not a Ticket type.

Cancelling requires a reason:

```bash
karya ticket update KARYA-42 --project KARYA --status cancelled \
  --reason "Superseded by smaller child tickets" --revision 3 --json
```

The current `cancellation_reason` is structured Ticket data. Karya also appends
a timestamped `cancellation` Note atomically. Reopening with another status
clears the current reason but preserves that Note as history.

## Complete Command Surface

```bash
# Projects
karya project create "Karya" --key KARYA --json
karya project list --json
karya project get KARYA --json
karya project update KARYA --status stable --note "In daily use" --json
karya project delete KARYA --yes

# Select this directory, then use contextual project scope
karya use KARYA --json
karya epic create "Sync Engine" --description "Goal: ... Done when: ..." --json
karya epic list --json
karya epic get sync-engine --json
karya epic update sync-engine --status done --json
karya epic delete sync-engine --yes

# Tickets
# Images: PNG, JPEG, WebP or GIF, up to 10 MB. --attach also works on "note add".
karya ticket create "Login button overlaps" --epic misc --attach login.png \
  --description "On a phone: ![overlap](attachment:login.png)" --json
karya ticket attachment add KARYA-42 before.png after.png --json
karya ticket attachment list KARYA-42 --json    # includes each file's path, to open and look at
karya ticket attachment delete KARYA-42 before.png --yes
karya ticket create "Repair replay ordering" \
  --epic sync-engine --type bug --priority high --description "..." --json
karya ticket list --status backlog --json
karya ticket get KARYA-42 --json
karya ticket update KARYA-42 --status in-progress \
  --revision 1 --json
karya ticket delete KARYA-42 --yes

# Explicit one-command override
karya ticket list --project OTHER --json
```

`ticket create` requires `--epic`. `ticket list` accepts `--epic`, `--parent`, `--status`, `--type`, `--priority`,
`--search`, and `--flagged=true|false`. `ticket update` accepts `--title`,
`--description`, `--epic`, `--type`, `--status`, `--reason`, `--priority`,
`--flagged=true|false`, and `--revision`.

## Splitting Work

Parenting is deliberately small: a parent is selected only when creating a
child, must already exist, and must belong to the same project.

```bash
karya ticket create "Cache offline guidance" \
  --epic client --parent KARYA-42 --json
karya ticket create "Queue deferred submission" \
  --epic client --parent KARYA-42 --json
karya ticket list --parent KARYA-42 --json
```

The original can remain active as an umbrella or be cancelled with a reason.
Karya does not roll up child status automatically. A parent cannot be deleted
while children reference it.

## Epics

Pick the Epic before you create a Ticket:

1. `karya epic list --json` shows the project's open Epics with `description`
   and `progress`. Read the descriptions; reuse an Epic whose goal covers the
   work.
2. If none fits and the work is a real effort of its own, create one with a
   description stating the goal and what finished means:

```bash
karya epic create "Offline mode" \
  --description "Goal: the client works without a connection. Done when queued edits sync after reconnect." --json
```

3. Use `misc` only for small work that belongs to no larger effort. Do not
   create an Epic for one or two Tickets.

`ticket create` without `--epic` fails and lists the open Epic slugs.

`epic list` hides done Epics; add `--all` to include them or `--status done` to
see only those. `epic get` shows any Epic with its description and progress.
`epic update <slug>` changes `--name`, `--description` and `--status open|done`;
only the flags you pass change, and the slug never changes. It has no
revision, so get the Epic again before changing it.

When the work of an Epic is finished, mark it done:

```bash
karya epic update offline-mode --status done --json
```

That is refused while any of its Tickets is in `backlog`, `in-progress` or
`review`: finish or cancel them first. A done Epic takes no new Tickets, no
Ticket can be moved into it, and its Tickets cannot be reopened. If the goal is
the same, reopen it with `--status open`. Returning to the same part of the
product with a new goal means a new Epic.

`misc` cannot be marked done, renamed or deleted. An Epic can be deleted only
when it has no Tickets, and only with the user's explicit authorization.

## Moving Between Epics

Epic movement preserves the Ticket key and is revision-protected:

```bash
karya ticket update KARYA-42 \
  --epic client --revision 4 --json
```

No `--epic` means unchanged. A Ticket always has an Epic, so it cannot be
cleared. The target Epic must be open and belong to the Ticket's project. Read
the Ticket again after moving it because the revision increments.

## Append-Only Notes

Use Notes for findings, decisions, blockers, handoffs, and context that should
not be lost when the Ticket description changes:

```bash
karya ticket note add KARYA-42 \
  "Reproduced after acknowledgement persistence fails." \
  --actor agent-debug --json
karya ticket note list KARYA-42 --json
```

Each Note has `id`, `ticket_id`, `kind`, `body`, optional `actor`, and
`created_at`. Karya generates the UTC timestamp; callers cannot supply it.
`actor` is an optional label, not an authenticated identity. Omit it when the
agent has no stable identity. Notes cannot be edited or deleted individually,
and appending a Note does not change the Ticket revision. Notes are deleted if
the user explicitly deletes their Ticket.

## JSON And Concurrency

Ticket JSON includes stable `key`, `epic_id`, nullable `parent_key`,
nullable `cancellation_reason`, current `revision`, and UTC `created_at` and
`updated_at`. Optional values are JSON `null`; collections are `[]` when empty.

Epic JSON includes `id`, `name`, `slug`, `description`, `status`, `created_at`,
`updated_at` and `progress` (`total`, `done`, `cancelled`, `open`; `open` is
backlog + in-progress + review).

If an update fails with `ticket revision: conflict`, another writer changed the
Ticket. Fetch fresh JSON, compare the new state with the intended change, and
either adapt or stop. Do not simply substitute the new revision and replay.

Use `--db <path>` only for an explicitly isolated test database. The HTTP API's
write routes exist for the user's Web UI; agents use it, if at all, only to
read, with GET or HEAD:

```text
/api/v1/projects
/api/v1/projects/{key}
/api/v1/projects/{key}/epics
/api/v1/tickets?project=KEY
/api/v1/tickets/{ticket}?project=KEY
/api/v1/tickets/{ticket}/notes?project=KEY
```
