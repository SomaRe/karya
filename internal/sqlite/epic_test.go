package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/somare/karya/internal/domain"
)

// v3Fixture builds a version 3 database with data covering the migration: an
// area with tickets, area-less tickets, a parent/child pair, notes, a
// cancelled ticket, a project that already has a "misc" area and a project
// with no areas at all.
func v3Fixture(t *testing.T, path string) {
	t.Helper()
	db, err := sql.Open("sqlite", databaseURI(path))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	if _, err := db.ExecContext(ctx, "PRAGMA foreign_keys = ON"); err != nil {
		t.Fatal(err)
	}
	for _, statements := range [][]string{schemaV1, schemaV2, schemaV3} {
		for _, statement := range statements {
			if _, err := db.ExecContext(ctx, statement); err != nil {
				t.Fatal(err)
			}
		}
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	exec(`INSERT INTO projects (id, key, name, next_ticket_number, created_at, updated_at) VALUES (1, 'APP', 'Application', 5, '2026-01-01T00:00:00Z', '2026-02-01T00:00:00Z'), (2, 'BARE', 'Bare', 2, '2026-01-02T00:00:00Z', '2026-01-02T00:00:00Z'), (3, 'EMPTY', 'Empty', 1, '2026-01-03T00:00:00Z', '2026-01-03T00:00:00Z')`)
	exec(`INSERT INTO areas (id, project_id, name, slug, created_at, updated_at) VALUES (10, 1, 'API Work', 'api', '2026-01-05T00:00:00Z', '2026-01-06T00:00:00Z'), (11, 1, 'Old Misc', 'misc', '2026-01-05T00:00:00Z', '2026-01-05T00:00:00Z')`)
	exec(`INSERT INTO tickets (id, project_id, area_id, parent_id, number, key, title, description, type, status, cancellation_reason, priority, flagged, revision, created_at, updated_at) VALUES
		(100, 1, 10, NULL, 1, 'APP-1', 'In area', 'd1', 'bug', 'in-progress', NULL, 'high', 1, 3, '2026-03-01T00:00:00Z', '2026-03-02T00:00:00Z'),
		(101, 1, NULL, NULL, 2, 'APP-2', 'Parent no area', '', 'task', 'backlog', NULL, 'medium', 0, 1, '2026-03-03T00:00:00Z', '2026-03-03T00:00:00Z'),
		(102, 1, NULL, 101, 3, 'APP-3', 'Child no area', 'd3', 'spike', 'cancelled', 'nope', 'low', 0, 2, '2026-03-04T00:00:00Z', '2026-03-05T00:00:00Z'),
		(103, 1, 11, NULL, 4, 'APP-4', 'In old misc', '', 'task', 'done', NULL, 'medium', 0, 4, '2026-03-06T00:00:00Z', '2026-03-07T00:00:00Z'),
		(200, 2, NULL, NULL, 1, 'BARE-1', 'Bare ticket', '', 'task', 'review', NULL, 'medium', 0, 1, '2026-03-08T00:00:00Z', '2026-03-08T00:00:00Z')`)
	exec(`INSERT INTO ticket_notes (id, ticket_id, kind, body, actor, created_at) VALUES
		(1, 100, 'note', 'first', 'agent', '2026-03-02T01:00:00Z'),
		(2, 102, 'cancellation', 'nope', NULL, '2026-03-05T00:00:00Z'),
		(3, 102, 'note', 'later', NULL, '2026-03-05T01:00:00Z')`)
	exec(`INSERT INTO project_contexts (path, project_id) VALUES ('/work/app', 1)`)
	exec(`PRAGMA user_version = 3`)
}

func dump(t *testing.T, db *sql.DB, query string) []string {
	t.Helper()
	rows, err := db.Query(query)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	var out []string
	for rows.Next() {
		values := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range values {
			ptrs[i] = &values[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		var parts []string
		for _, v := range values {
			switch x := v.(type) {
			case nil:
				parts = append(parts, "NULL")
			case []byte:
				parts = append(parts, string(x))
			case string:
				parts = append(parts, x)
			default:
				parts = append(parts, fmt.Sprint(x))
			}
		}
		out = append(out, strings.Join(parts, "|"))
	}
	return out
}

func equalLines(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

const ticketDump = `SELECT id, project_id, parent_id, number, key, title, description, type, status, cancellation_reason, priority, flagged, revision, created_at, updated_at FROM tickets ORDER BY id`

func TestMigrationV3ToV4PreservesData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "karya.db")
	v3Fixture(t, path)

	raw, err := sql.Open("sqlite", databaseURI(path))
	if err != nil {
		t.Fatal(err)
	}
	ticketsBefore := dump(t, raw, ticketDump)
	notesBefore := dump(t, raw, `SELECT id, ticket_id, kind, body, actor, created_at FROM ticket_notes ORDER BY id`)
	projectsBefore := dump(t, raw, `SELECT id, key, name, next_ticket_number, created_at, updated_at FROM projects ORDER BY id`)
	contextsBefore := dump(t, raw, `SELECT * FROM project_contexts`)
	areasBefore := dump(t, raw, `SELECT id, project_id, name, slug, created_at, updated_at FROM areas ORDER BY id`)
	raw.Close()

	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	db := store.db

	if got := dump(t, db, ticketDump); !equalLines(got, ticketsBefore) {
		t.Fatalf("tickets changed:\nbefore %q\nafter  %q", ticketsBefore, got)
	}
	if got := dump(t, db, `SELECT id, ticket_id, kind, body, actor, created_at FROM ticket_notes ORDER BY id`); !equalLines(got, notesBefore) {
		t.Fatalf("notes changed:\nbefore %q\nafter  %q", notesBefore, got)
	}
	if got := dump(t, db, `SELECT id, key, name, next_ticket_number, created_at, updated_at FROM projects ORDER BY id`); !equalLines(got, projectsBefore) {
		t.Fatalf("projects changed:\nbefore %q\nafter  %q", projectsBefore, got)
	}
	// Schema version 5 makes every existing project active.
	if got := dump(t, db, `SELECT DISTINCT status, status_note, status_changed_at FROM projects`); !equalLines(got, []string{"active||NULL"}) {
		t.Fatalf("project statuses = %q", got)
	}
	if got := dump(t, db, `SELECT * FROM project_contexts`); !equalLines(got, contextsBefore) {
		t.Fatalf("project contexts changed: %q vs %q", contextsBefore, got)
	}
	// Former areas keep id, name, slug and timestamps; they become open epics
	// with empty descriptions.
	if got := dump(t, db, `SELECT id, project_id, name, slug, created_at, updated_at FROM epics WHERE id IN (10, 11) ORDER BY id`); !equalLines(got, areasBefore) {
		t.Fatalf("former areas changed:\nbefore %q\nafter  %q", areasBefore, got)
	}
	if got := dump(t, db, `SELECT COUNT(*) FROM epics WHERE description != '' OR status != 'open'`); got[0] != "0" {
		t.Fatalf("migrated epics not open/empty: %q", got)
	}

	// epic membership: area tickets stay, area-less tickets go to misc.
	want := []string{"APP-1|api", "APP-2|misc", "APP-3|misc", "APP-4|misc", "BARE-1|misc"}
	if got := dump(t, db, `SELECT t.key, e.slug FROM tickets t JOIN epics e ON e.id = t.epic_id ORDER BY t.id`); !equalLines(got, want) {
		t.Fatalf("epic membership = %q, want %q", got, want)
	}
	// Existing misc area is reused (not duplicated); other projects get one.
	if got := dump(t, db, `SELECT project_id, id, name FROM epics WHERE slug = 'misc' ORDER BY project_id`); len(got) != 3 || got[0] != "1|11|Old Misc" || !strings.HasPrefix(got[1], "2|") || !strings.HasPrefix(got[2], "3|") {
		t.Fatalf("misc epics = %q", got)
	}
	if got := dump(t, db, `SELECT COUNT(*) FROM tickets WHERE epic_id IS NULL`); got[0] != "0" {
		t.Fatalf("tickets without epic: %q", got)
	}
	if got := dump(t, db, `SELECT parent_id FROM tickets WHERE id = 102`); got[0] != "101" {
		t.Fatalf("parent link lost: %q", got)
	}
	checkIntegrity(t, db)

	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != schemaVersion {
		t.Fatalf("user_version = %d, %v", version, err)
	}

	// Reads through the store: progress and the cascade from ticket to notes
	// still work after the migration.
	ctx := context.Background()
	app, err := store.GetEpic(ctx, 1, "misc")
	if err != nil || app.Progress != (domain.EpicProgress{Total: 3, Done: 1, Cancelled: 1, Open: 1}) {
		t.Fatalf("misc progress = %+v, %v", app.Progress, err)
	}
	notes, err := store.ListTicketNotes(ctx, 1, "APP-3")
	if err != nil || len(notes) != 2 {
		t.Fatalf("notes = %+v, %v", notes, err)
	}
}

func checkIntegrity(t *testing.T, db *sql.DB) {
	t.Helper()
	if got := dump(t, db, `PRAGMA foreign_key_check`); len(got) != 0 {
		t.Fatalf("foreign_key_check: %q", got)
	}
	if got := dump(t, db, `PRAGMA integrity_check`); len(got) != 1 || got[0] != "ok" {
		t.Fatalf("integrity_check: %q", got)
	}
}

func TestMigratedAndFreshDatabasesHaveTheSameSchema(t *testing.T) {
	migratedPath := filepath.Join(t.TempDir(), "migrated.db")
	db, err := sql.Open("sqlite", databaseURI(migratedPath))
	if err != nil {
		t.Fatal(err)
	}
	for _, statements := range [][]string{schemaV1, schemaV2, schemaV3} {
		for _, statement := range statements {
			if _, err := db.Exec(statement); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := db.Exec(`PRAGMA user_version = 3`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	migrated, err := Open(migratedPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = migrated.Close() })
	fresh := testStore(t)

	const schemaQuery = `SELECT type, name, tbl_name, sql FROM sqlite_master WHERE name NOT LIKE 'sqlite_%' ORDER BY type, name`
	a, b := dump(t, migrated.db, schemaQuery), dump(t, fresh.db, schemaQuery)
	if !equalLines(a, b) {
		t.Fatalf("schemas differ:\nmigrated %q\nfresh    %q", a, b)
	}

	// Same behaviour: a new project gets misc, tickets need an epic.
	for _, store := range []*Store{migrated, fresh} {
		project := createProject(t, store, "NEW", "New")
		misc, err := store.GetEpic(context.Background(), project.ID, domain.MiscEpicSlug)
		if err != nil || misc.Name != "Misc" || misc.Status != domain.EpicStatusOpen {
			t.Fatalf("misc = %+v, %v", misc, err)
		}
	}
}

func TestDatabaseRefusesNullEpicOnInsertAndUpdate(t *testing.T) {
	for name, open := range map[string]func(t *testing.T) *Store{
		"fresh": testStore,
		"migrated": func(t *testing.T) *Store {
			path := filepath.Join(t.TempDir(), "karya.db")
			v3Fixture(t, path)
			store, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = store.Close() })
			return store
		},
	} {
		t.Run(name, func(t *testing.T) {
			store := open(t)
			ctx := context.Background()
			project := createProject(t, store, "NULLT", "Null test")
			misc, _ := store.GetEpic(ctx, project.ID, domain.MiscEpicSlug)
			ticket := createTicket(t, store, project, misc.ID, "ok", domain.TicketTypeTask, domain.PriorityLow)

			_, err := store.db.ExecContext(ctx, `INSERT INTO tickets (project_id, epic_id, number, key, title, type, status, priority, created_at, updated_at) VALUES (?, NULL, 99, 'NULLT-99', 't', 'task', 'backlog', 'low', 'x', 'x')`, project.ID)
			if err == nil || !strings.Contains(err.Error(), "epic_id must not be null") {
				t.Fatalf("NULL insert error = %v", err)
			}
			_, err = store.db.ExecContext(ctx, `UPDATE tickets SET epic_id = NULL WHERE id = ?`, ticket.ID)
			if err == nil || !strings.Contains(err.Error(), "epic_id must not be null") {
				t.Fatalf("NULL update error = %v", err)
			}
			if got, err := store.GetTicket(ctx, project.ID, ticket.Key); err != nil || got.EpicID != misc.ID {
				t.Fatalf("ticket after refused update = %+v, %v", got, err)
			}
			// A normal epic move is still allowed.
			other, _ := store.CreateEpic(ctx, domain.Epic{ProjectID: project.ID, Name: "Other"})
			if _, err := store.db.ExecContext(ctx, `UPDATE tickets SET epic_id = ? WHERE id = ?`, other.ID, ticket.ID); err != nil {
				t.Fatal(err)
			}
			checkIntegrity(t, store.db)
		})
	}
}

func TestMigrationRollsBackWhenForeignKeysAreBroken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "karya.db")
	v3Fixture(t, path)
	db, err := sql.Open("sqlite", databaseURI(path))
	if err != nil {
		t.Fatal(err)
	}
	// foreign_keys is off on this connection, so a dangling reference can be planted.
	if _, err := db.Exec(`UPDATE tickets SET area_id = 999 WHERE id = 100`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if _, err := Open(path); err == nil {
		t.Fatal("Open succeeded on a database with a dangling area reference")
	}
	db, _ = sql.Open("sqlite", databaseURI(path))
	defer db.Close()
	var version int
	_ = db.QueryRow("PRAGMA user_version").Scan(&version)
	var tables []string
	tables = dump(t, db, `SELECT name FROM sqlite_master WHERE name = 'areas'`)
	if version != 3 || len(tables) != 1 {
		t.Fatalf("failed migration was not rolled back: version=%d tables=%v", version, tables)
	}
}

func TestProjectCreationMakesMiscEpic(t *testing.T) {
	store := testStore(t)
	ctx := context.Background()
	project := createProject(t, store, "APP", "Application")
	epics, err := store.ListEpics(ctx, project.ID)
	if err != nil || len(epics) != 1 {
		t.Fatalf("epics = %+v, %v", epics, err)
	}
	misc := epics[0]
	if misc.Slug != "misc" || misc.Name != "Misc" || misc.Status != domain.EpicStatusOpen || misc.Description != "" || misc.CreatedAt.IsZero() || misc.Progress != (domain.EpicProgress{}) {
		t.Fatalf("misc = %+v", misc)
	}
	// A duplicate project key leaves no stray epic behind.
	if _, err := store.CreateProject(ctx, domain.Project{Key: "APP", Name: "Dup"}); !errors.Is(err, ErrAlreadyExists) {
		t.Fatalf("duplicate project error = %v", err)
	}
	var count int
	if err := store.db.QueryRow(`SELECT COUNT(*) FROM epics`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("epics after duplicate project = %d, %v", count, err)
	}
}

func TestMiscEpicProtections(t *testing.T) {
	store := testStore(t)
	ctx := context.Background()
	project := createProject(t, store, "APP", "Application")

	if _, err := store.CreateEpic(ctx, domain.Epic{ProjectID: project.ID, Name: "Misc"}); !errors.Is(err, ErrEpicReserved) || !errors.Is(err, ErrConflict) || !strings.Contains(err.Error(), "reserved") {
		t.Fatalf("create misc error = %v", err)
	}
	if _, err := store.CreateEpic(ctx, domain.Epic{ProjectID: project.ID, Name: "Something", Slug: "MISC"}); !errors.Is(err, ErrEpicReserved) {
		t.Fatalf("create misc by slug error = %v", err)
	}
	if err := store.DeleteEpic(ctx, project.ID, "misc"); !errors.Is(err, ErrEpicReserved) {
		t.Fatalf("delete misc error = %v", err)
	}
	renamed := "Other name"
	if _, err := store.UpdateEpic(ctx, project.ID, "misc", EpicUpdate{Name: &renamed}); !errors.Is(err, ErrEpicReserved) {
		t.Fatalf("rename misc error = %v", err)
	}
	done := domain.EpicStatusDone
	if _, err := store.UpdateEpic(ctx, project.ID, "misc", EpicUpdate{Status: &done}); !errors.Is(err, ErrEpicReserved) {
		t.Fatalf("done misc error = %v", err)
	}
	// Description edits, and "renaming" to its current name, are fine.
	desc := "Odds and ends."
	same := "Misc"
	got, err := store.UpdateEpic(ctx, project.ID, "misc", EpicUpdate{Description: &desc, Name: &same})
	if err != nil || got.Description != desc || got.Name != "Misc" {
		t.Fatalf("misc description update = %+v, %v", got, err)
	}
}

func TestEpicDoneReopenAndTicketRules(t *testing.T) {
	store := testStore(t)
	ctx := context.Background()
	project := createProject(t, store, "APP", "Application")
	epic, err := store.CreateEpic(ctx, domain.Epic{ProjectID: project.ID, Name: "Feature", Description: "Ship it"})
	if err != nil {
		t.Fatal(err)
	}
	if epic.Status != domain.EpicStatusOpen || epic.Description != "Ship it" {
		t.Fatalf("epic = %+v", epic)
	}
	done := domain.EpicStatusDone
	open := domain.EpicStatusOpen

	// Empty epic can be marked done and reopened.
	got, err := store.UpdateEpic(ctx, project.ID, "feature", EpicUpdate{Status: &done})
	if err != nil || got.Status != domain.EpicStatusDone {
		t.Fatalf("mark empty epic done = %+v, %v", got, err)
	}
	if _, err := store.CreateTicket(ctx, project, epic.ID, nil, "Late", "", domain.TicketTypeTask, domain.PriorityLow); !errors.Is(err, ErrEpicDone) || !strings.Contains(err.Error(), "reopen it or use another epic") {
		t.Fatalf("create in done epic error = %v", err)
	}
	if got, err = store.UpdateEpic(ctx, project.ID, "feature", EpicUpdate{Status: &open}); err != nil || got.Status != domain.EpicStatusOpen {
		t.Fatalf("reopen = %+v, %v", got, err)
	}

	// Progress and open-ticket refusal.
	a := createTicket(t, store, project, epic.ID, "A", domain.TicketTypeTask, domain.PriorityMedium)
	b := createTicket(t, store, project, epic.ID, "B", domain.TicketTypeTask, domain.PriorityMedium)
	c := createTicket(t, store, project, epic.ID, "C", domain.TicketTypeTask, domain.PriorityMedium)
	d := createTicket(t, store, project, epic.ID, "D", domain.TicketTypeTask, domain.PriorityMedium)
	setStatus := func(ticket domain.Ticket, status domain.Status, reason string) domain.Ticket {
		t.Helper()
		ticket.Status = status
		if reason != "" {
			ticket.CancellationReason = &reason
		} else {
			ticket.CancellationReason = nil
		}
		updated, err := store.UpdateTicket(ctx, ticket, nil)
		if err != nil {
			t.Fatal(err)
		}
		return updated
	}
	a = setStatus(a, domain.StatusDone, "")
	b = setStatus(b, domain.StatusCancelled, "dropped")
	c = setStatus(c, domain.StatusInProgress, "")
	d = setStatus(d, domain.StatusReview, "")
	got, err = store.GetEpic(ctx, project.ID, "feature")
	if err != nil || got.Progress != (domain.EpicProgress{Total: 4, Done: 1, Cancelled: 1, Open: 2}) {
		t.Fatalf("progress = %+v, %v", got.Progress, err)
	}
	if _, err := store.UpdateEpic(ctx, project.ID, "feature", EpicUpdate{Status: &done}); !errors.Is(err, ErrEpicOpenTickets) || !strings.Contains(err.Error(), "2 open ticket") {
		t.Fatalf("done with open tickets error = %v", err)
	}
	if got, _ := store.GetEpic(ctx, project.ID, "feature"); got.Status != domain.EpicStatusOpen {
		t.Fatalf("epic status changed despite refusal: %+v", got)
	}
	if err := store.DeleteEpic(ctx, project.ID, "feature"); !errors.Is(err, ErrEpicHasTickets) {
		t.Fatalf("delete epic with tickets error = %v", err)
	}

	// Moving the open tickets to misc lets the epic finish.
	misc, _ := store.GetEpic(ctx, project.ID, "misc")
	c.EpicID, d.EpicID = misc.ID, misc.ID
	if _, err := store.UpdateTicket(ctx, c, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpdateTicket(ctx, d, nil); err != nil {
		t.Fatal(err)
	}
	if got, err = store.UpdateEpic(ctx, project.ID, "feature", EpicUpdate{Status: &done}); err != nil || got.Status != domain.EpicStatusDone || got.Progress.Open != 0 {
		t.Fatalf("mark done = %+v, %v", got, err)
	}

	// Nothing moves into a done epic, and its closed tickets cannot be reopened.
	c.EpicID = epic.ID
	c.Status = domain.StatusBacklog
	if _, err := store.UpdateTicket(ctx, c, nil); !errors.Is(err, ErrEpicDone) {
		t.Fatalf("move into done epic error = %v", err)
	}
	a.Status = domain.StatusBacklog
	if _, err := store.UpdateTicket(ctx, a, nil); !errors.Is(err, ErrEpicDone) {
		t.Fatalf("reopen ticket in done epic error = %v", err)
	}
	// Editing a closed ticket there is still fine.
	a.Status = domain.StatusDone
	a.Title = "A renamed"
	if updated, err := store.UpdateTicket(ctx, a, nil); err != nil || updated.Title != "A renamed" {
		t.Fatalf("edit in done epic = %+v, %v", updated, err)
	}
	_ = b
}

func TestUpdateEpicFields(t *testing.T) {
	store := testStore(t)
	ctx := context.Background()
	project := createProject(t, store, "APP", "Application")
	epic, _ := store.CreateEpic(ctx, domain.Epic{ProjectID: project.ID, Name: "Feature"})
	name, desc := "  New   name ", "## Goal\n"
	got, err := store.UpdateEpic(ctx, project.ID, "feature", EpicUpdate{Name: &name, Description: &desc})
	if err != nil || got.Name != "New name" || got.Slug != "feature" || got.Description != desc || got.ID != epic.ID || got.UpdatedAt.Before(epic.UpdatedAt) || !got.CreatedAt.Equal(epic.CreatedAt) {
		t.Fatalf("update = %+v, %v", got, err)
	}
	empty := " "
	if _, err := store.UpdateEpic(ctx, project.ID, "feature", EpicUpdate{Name: &empty}); err == nil {
		t.Fatal("blank name accepted")
	}
	bad := domain.EpicStatus("closed")
	if _, err := store.UpdateEpic(ctx, project.ID, "feature", EpicUpdate{Status: &bad}); err == nil {
		t.Fatal("invalid status accepted")
	}
	if _, err := store.UpdateEpic(ctx, project.ID, "missing", EpicUpdate{Name: &name}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing epic error = %v", err)
	}
	if err := store.DeleteEpic(ctx, project.ID, "feature"); err != nil {
		t.Fatal(err)
	}
}
