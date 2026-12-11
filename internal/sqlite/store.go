// Package sqlite provides Karya's authoritative local SQLite store.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/somare/karya/internal/domain"
	_ "modernc.org/sqlite"
)

var (
	ErrNotFound      = errors.New("not found")
	ErrConflict      = errors.New("conflict")
	ErrAlreadyExists = errors.New("already exists")
)

// RuleError reports a violated epic rule. It matches its Kind sentinel and
// ErrConflict, so callers can handle it specifically or as any conflict.
type RuleError struct {
	Kind    error
	Message string
}

func (e *RuleError) Error() string { return e.Message }

func (e *RuleError) Is(target error) bool { return target == e.Kind || target == ErrConflict }

var (
	// ErrEpicDone: a ticket was created in, or moved or reopened into, a done epic.
	ErrEpicDone = errors.New("epic is done")
	// ErrEpicReserved: the built-in misc epic was created, deleted, renamed or marked done.
	ErrEpicReserved = errors.New("epic is reserved")
	// ErrEpicOpenTickets: an epic with backlog, in-progress or review tickets was marked done.
	ErrEpicOpenTickets = errors.New("epic has open tickets")
	// ErrEpicHasTickets: an epic that still has tickets was deleted.
	ErrEpicHasTickets = errors.New("epic has tickets")
)

const schemaVersion = 6

// Store is a SQLite-backed Karya data store.
type Store struct {
	db       *sql.DB
	path     string
	filesDir string
	watch    changeWatch
}

// Open creates or opens a SQLite database and migrates it to the latest schema.
func Open(path string) (*Store, error) {
	dir := filepath.Dir(path)
	if _, err := os.Stat(dir); err != nil {
		if !os.IsNotExist(err) {
			return nil, fmt.Errorf("stat database directory: %w", err)
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("create database directory: %w", err)
		}
		if err := os.Chmod(dir, 0o700); err != nil {
			return nil, fmt.Errorf("protect database directory: %w", err)
		}
	}

	db, err := sql.Open("sqlite", databaseURI(path))
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	db.SetMaxOpenConns(1)

	store := &Store{db: db, path: path, filesDir: filepath.Join(dir, "files")}
	if err := store.configureAndMigrate(context.Background()); err != nil {
		db.Close()
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		db.Close()
		return nil, fmt.Errorf("protect database file: %w", err)
	}
	return store, nil
}

func databaseURI(path string) string {
	return (&url.URL{Scheme: "file", Path: filepath.ToSlash(path)}).String()
}

// Close closes the underlying database connections.
func (s *Store) Close() error {
	s.watch.mu.Lock()
	s.watch.close()
	s.watch.mu.Unlock()
	return s.db.Close()
}

func (s *Store) configureAndMigrate(ctx context.Context) error {
	for _, pragma := range []string{
		"PRAGMA foreign_keys = ON",
		"PRAGMA journal_mode = WAL",
		"PRAGMA busy_timeout = 5000",
	} {
		if _, err := s.db.ExecContext(ctx, pragma); err != nil {
			return fmt.Errorf("configure database: %w", err)
		}
	}

	conn, err := beginImmediate(ctx, s.db)
	if err != nil {
		return fmt.Errorf("begin migration: %w", err)
	}
	defer conn.Close()
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(ctx, "ROLLBACK")
		}
	}()

	var version int
	if err := conn.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	if version > schemaVersion {
		return fmt.Errorf("database schema version %d is newer than supported version %d", version, schemaVersion)
	}
	if version == 0 {
		for _, statement := range schemaV1 {
			if _, err := conn.ExecContext(ctx, statement); err != nil {
				return fmt.Errorf("apply schema version 1: %w", err)
			}
		}
		if _, err := conn.ExecContext(ctx, "PRAGMA user_version = 1"); err != nil {
			return fmt.Errorf("set schema version: %w", err)
		}
		version = 1
	}
	if version == 1 {
		for _, statement := range schemaV2 {
			if _, err := conn.ExecContext(ctx, statement); err != nil {
				return fmt.Errorf("apply schema version 2: %w", err)
			}
		}
		if _, err := conn.ExecContext(ctx, "PRAGMA user_version = 2"); err != nil {
			return fmt.Errorf("set schema version: %w", err)
		}
		version = 2
	}
	if version == 2 {
		for _, statement := range schemaV3 {
			if _, err := conn.ExecContext(ctx, statement); err != nil {
				return fmt.Errorf("apply schema version 3: %w", err)
			}
		}
		if _, err := conn.ExecContext(ctx, "PRAGMA user_version = 3"); err != nil {
			return fmt.Errorf("set schema version: %w", err)
		}
		version = 3
	}
	if version == 3 {
		for _, statement := range schemaV4 {
			if _, err := conn.ExecContext(ctx, statement); err != nil {
				return fmt.Errorf("apply schema version 4: %w", err)
			}
		}
		if err := checkMigration(ctx, conn); err != nil {
			return err
		}
		if _, err := conn.ExecContext(ctx, "PRAGMA user_version = 4"); err != nil {
			return fmt.Errorf("set schema version: %w", err)
		}
		version = 4
	}
	if version == 4 {
		for _, statement := range schemaV5 {
			if _, err := conn.ExecContext(ctx, statement); err != nil {
				return fmt.Errorf("apply schema version 5: %w", err)
			}
		}
		if _, err := conn.ExecContext(ctx, "PRAGMA user_version = 5"); err != nil {
			return fmt.Errorf("set schema version: %w", err)
		}
		version = 5
	}
	if version == 5 {
		for _, statement := range schemaV6 {
			if _, err := conn.ExecContext(ctx, statement); err != nil {
				return fmt.Errorf("apply schema version 6: %w", err)
			}
		}
		if _, err := conn.ExecContext(ctx, "PRAGMA user_version = 6"); err != nil {
			return fmt.Errorf("set schema version: %w", err)
		}
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return fmt.Errorf("commit migration: %w", err)
	}
	committed = true
	return nil
}

var schemaV1 = []string{
	`CREATE TABLE IF NOT EXISTS projects (
		id INTEGER PRIMARY KEY,
		key TEXT NOT NULL UNIQUE,
		name TEXT NOT NULL,
		next_ticket_number INTEGER NOT NULL DEFAULT 1,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS areas (
		id INTEGER PRIMARY KEY,
		project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE RESTRICT,
		name TEXT NOT NULL,
		slug TEXT NOT NULL,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		UNIQUE(project_id, slug)
	)`,
	`CREATE TABLE IF NOT EXISTS tickets (
		id INTEGER PRIMARY KEY,
		project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE RESTRICT,
		area_id INTEGER NULL REFERENCES areas(id) ON DELETE RESTRICT,
		number INTEGER NOT NULL,
		key TEXT NOT NULL UNIQUE,
		title TEXT NOT NULL,
		description TEXT NOT NULL DEFAULT '',
		type TEXT NOT NULL,
		status TEXT NOT NULL,
		priority TEXT NOT NULL,
		flagged INTEGER NOT NULL DEFAULT 0 CHECK(flagged IN (0, 1)),
		revision INTEGER NOT NULL DEFAULT 1,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		UNIQUE(project_id, number)
	)`,
}

var schemaV2 = []string{
	`ALTER TABLE tickets ADD COLUMN parent_id INTEGER NULL REFERENCES tickets(id) ON DELETE RESTRICT`,
	`ALTER TABLE tickets ADD COLUMN cancellation_reason TEXT NULL`,
	`UPDATE tickets SET type = 'task' WHERE type = 'scope'`,
	`CREATE INDEX tickets_parent_id_idx ON tickets(parent_id)`,
	`CREATE TABLE ticket_notes (
		id INTEGER PRIMARY KEY,
		ticket_id INTEGER NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
		kind TEXT NOT NULL CHECK(kind IN ('note', 'cancellation')),
		body TEXT NOT NULL CHECK(length(trim(body)) > 0),
		actor TEXT NULL CHECK(actor IS NULL OR length(trim(actor)) > 0),
		created_at TEXT NOT NULL
	)`,
	`CREATE INDEX ticket_notes_ticket_created_idx ON ticket_notes(ticket_id, created_at, id)`,
}

var schemaV3 = []string{
	`CREATE TABLE project_contexts (
		path TEXT PRIMARY KEY,
		project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE
	)`,
	`CREATE INDEX project_contexts_project_id_idx ON project_contexts(project_id)`,
}

// schemaV4 turns areas into epics. Areas are renamed in place (rows, ids and
// foreign keys survive), every project gets its misc epic, area-less tickets
// move into it, and triggers make the database itself refuse a NULL epic_id.
// Triggers are used instead of rebuilding tickets because dropping the table
// would cascade-delete ticket_notes while foreign keys are on, and foreign
// keys cannot be switched off inside the migration transaction.
var schemaV4 = []string{
	`ALTER TABLE areas RENAME TO epics`,
	`ALTER TABLE epics ADD COLUMN description TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE epics ADD COLUMN status TEXT NOT NULL DEFAULT 'open' CHECK(status IN ('open', 'done'))`,
	`ALTER TABLE tickets RENAME COLUMN area_id TO epic_id`,
	`INSERT INTO epics (project_id, name, slug, description, status, created_at, updated_at)
		SELECT p.id, 'Misc', 'misc', '', 'open', strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
		FROM projects p
		WHERE NOT EXISTS (SELECT 1 FROM epics e WHERE e.project_id = p.id AND e.slug = 'misc')`,
	`UPDATE tickets SET epic_id = (SELECT e.id FROM epics e WHERE e.project_id = tickets.project_id AND e.slug = 'misc') WHERE epic_id IS NULL`,
	`CREATE INDEX tickets_epic_id_idx ON tickets(epic_id)`,
	`CREATE TRIGGER tickets_epic_required_insert BEFORE INSERT ON tickets WHEN NEW.epic_id IS NULL
		BEGIN SELECT RAISE(ABORT, 'ticket epic_id must not be null'); END`,
	`CREATE TRIGGER tickets_epic_required_update BEFORE UPDATE OF epic_id ON tickets WHEN NEW.epic_id IS NULL
		BEGIN SELECT RAISE(ABORT, 'ticket epic_id must not be null'); END`,
}

// schemaV5 gives projects a status with a note. Existing projects are active.
var schemaV5 = []string{
	`ALTER TABLE projects ADD COLUMN status TEXT NOT NULL DEFAULT 'active' CHECK(status IN ('active', 'experiment', 'stable', 'paused', 'abandoned'))`,
	`ALTER TABLE projects ADD COLUMN status_note TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE projects ADD COLUMN status_changed_at TEXT NULL`,
}

// checkMigration verifies the migrated data inside the migration transaction,
// so a bad migration rolls back instead of being committed.
func checkMigration(ctx context.Context, conn *sql.Conn) error {
	var orphans int
	if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM tickets WHERE epic_id IS NULL`).Scan(&orphans); err != nil {
		return fmt.Errorf("verify schema version 4: %w", err)
	}
	if orphans != 0 {
		return fmt.Errorf("verify schema version 4: %d tickets have no epic", orphans)
	}
	rows, err := conn.QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		return fmt.Errorf("verify schema version 4: %w", err)
	}
	defer rows.Close()
	if rows.Next() {
		return errors.New("verify schema version 4: foreign key check failed")
	}
	return rows.Err()
}

func (s *Store) CreateProject(ctx context.Context, project domain.Project) (domain.Project, error) {
	project.Normalize()
	if err := project.Validate(); err != nil {
		return domain.Project{}, err
	}
	project.Status, project.StatusNote, project.StatusChangedAt = domain.ProjectStatusActive, "", nil
	now := timestamp(time.Now())
	conn, err := beginImmediate(ctx, s.db)
	if err != nil {
		return domain.Project{}, fmt.Errorf("begin project creation: %w", err)
	}
	defer conn.Close()
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(ctx, "ROLLBACK")
		}
	}()
	result, err := conn.ExecContext(ctx, `INSERT INTO projects (key, name, created_at, updated_at) VALUES (?, ?, ?, ?)`, project.Key, project.Name, now, now)
	if err != nil {
		return domain.Project{}, classifyError(err)
	}
	project.ID, err = result.LastInsertId()
	if err != nil {
		return domain.Project{}, fmt.Errorf("read project ID: %w", err)
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO epics (project_id, name, slug, description, status, created_at, updated_at) VALUES (?, ?, ?, '', 'open', ?, ?)`, project.ID, domain.MiscEpicName, domain.MiscEpicSlug, now, now); err != nil {
		return domain.Project{}, classifyError(err)
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return domain.Project{}, fmt.Errorf("commit project creation: %w", err)
	}
	committed = true
	return project, nil
}

func (s *Store) ListProjects(ctx context.Context) ([]domain.Project, error) {
	rows, err := s.db.QueryContext(ctx, projectSelect+` ORDER BY key ASC`)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	defer rows.Close()

	projects := make([]domain.Project, 0)
	for rows.Next() {
		project, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		projects = append(projects, project)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate projects: %w", err)
	}
	return projects, nil
}

func (s *Store) GetProject(ctx context.Context, key string) (domain.Project, error) {
	project, err := scanProject(s.db.QueryRowContext(ctx, projectSelect+` WHERE key = ?`, domain.NormalizeProjectKey(key)))
	if err != nil {
		return domain.Project{}, notFound(err, "project")
	}
	return project, nil
}

// ProjectUpdate lists the project fields to change; nil leaves a field alone.
type ProjectUpdate struct {
	Status     *domain.ProjectStatus
	StatusNote *string
}

// UpdateProject changes a project's status and its note. A note explains the
// status it was written for, so changing the status without giving a note
// clears the old one.
func (s *Store) UpdateProject(ctx context.Context, key string, update ProjectUpdate) (domain.Project, error) {
	key = domain.NormalizeProjectKey(key)
	now := timestamp(time.Now())
	result, err := s.db.ExecContext(ctx, `UPDATE projects SET
		status_note = CASE WHEN ?2 IS NOT NULL THEN ?2 WHEN ?1 <> status THEN '' ELSE status_note END,
		status_changed_at = CASE WHEN ?1 <> status THEN ?3 ELSE status_changed_at END,
		status = COALESCE(?1, status),
		updated_at = ?3
		WHERE key = ?4`, update.Status, update.StatusNote, now, key)
	if err != nil {
		return domain.Project{}, classifyError(err)
	}
	if err := requireAffected(result, "project"); err != nil {
		return domain.Project{}, err
	}
	return s.GetProject(ctx, key)
}

// DeleteProject removes a project. The built-in misc epic goes with it, but a
// project that still has tickets or other epics is refused (ErrConflict).
func (s *Store) DeleteProject(ctx context.Context, key string) error {
	conn, err := beginImmediate(ctx, s.db)
	if err != nil {
		return fmt.Errorf("begin project deletion: %w", err)
	}
	defer conn.Close()
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(ctx, "ROLLBACK")
		}
	}()

	key = domain.NormalizeProjectKey(key)
	if _, err := conn.ExecContext(ctx, `DELETE FROM epics WHERE slug = ? AND project_id = (SELECT id FROM projects WHERE key = ?)`, domain.MiscEpicSlug, key); err != nil {
		return classifyError(err)
	}
	result, err := conn.ExecContext(ctx, `DELETE FROM projects WHERE key = ?`, key)
	if err != nil {
		return classifyError(err)
	}
	if err := requireAffected(result, "project"); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return fmt.Errorf("commit project deletion: %w", err)
	}
	committed = true
	return nil
}

func (s *Store) SetProjectContext(ctx context.Context, projectContext domain.ProjectContext) error {
	if projectContext.ProjectID <= 0 {
		return errors.New("project context project ID must be positive")
	}
	if strings.TrimSpace(projectContext.Path) == "" {
		return errors.New("project context path is required")
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO project_contexts (path, project_id) VALUES (?, ?)
		ON CONFLICT(path) DO UPDATE SET project_id = excluded.project_id`, projectContext.Path, projectContext.ProjectID)
	if err != nil {
		return classifyError(err)
	}
	return nil
}

func (s *Store) GetProjectContext(ctx context.Context, path string) (domain.ProjectContext, error) {
	var projectContext domain.ProjectContext
	err := s.db.QueryRowContext(ctx, `SELECT c.project_id, p.key, c.path
		FROM project_contexts c JOIN projects p ON p.id = c.project_id
		WHERE c.path = ?`, path).Scan(&projectContext.ProjectID, &projectContext.ProjectKey, &projectContext.Path)
	if err != nil {
		return domain.ProjectContext{}, notFound(err, "project context")
	}
	return projectContext, nil
}

const epicSelect = `SELECT e.id, e.project_id, e.name, e.slug, e.description, e.status, e.created_at, e.updated_at,
	COUNT(t.id),
	COALESCE(SUM(t.status = 'done'), 0),
	COALESCE(SUM(t.status = 'cancelled'), 0),
	COALESCE(SUM(t.status IN ('backlog', 'in-progress', 'review')), 0)
	FROM epics e LEFT JOIN tickets t ON t.epic_id = e.id`

const epicGroup = ` GROUP BY e.id`

// CreateEpic adds an epic to a project. The misc slug is reserved: every
// project already has that epic from creation.
func (s *Store) CreateEpic(ctx context.Context, epic domain.Epic) (domain.Epic, error) {
	if err := epic.Normalize(); err != nil {
		return domain.Epic{}, err
	}
	epic.Status = domain.EpicStatusOpen
	if err := epic.Validate(); err != nil {
		return domain.Epic{}, err
	}
	if epic.Slug == domain.MiscEpicSlug {
		return domain.Epic{}, &RuleError{Kind: ErrEpicReserved, Message: "epic slug misc is reserved: every project already has a built-in Misc epic"}
	}
	now := timestamp(time.Now())
	result, err := s.db.ExecContext(ctx, `INSERT INTO epics (project_id, name, slug, description, status, created_at, updated_at) VALUES (?, ?, ?, ?, 'open', ?, ?)`, epic.ProjectID, epic.Name, epic.Slug, epic.Description, now, now)
	if err != nil {
		return domain.Epic{}, classifyError(err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return domain.Epic{}, fmt.Errorf("read epic ID: %w", err)
	}
	return scanEpic(s.db.QueryRowContext(ctx, epicSelect+` WHERE e.id = ?`+epicGroup, id))
}

func (s *Store) ListEpics(ctx context.Context, projectID int64) ([]domain.Epic, error) {
	rows, err := s.db.QueryContext(ctx, epicSelect+` WHERE e.project_id = ?`+epicGroup+` ORDER BY e.slug ASC`, projectID)
	if err != nil {
		return nil, fmt.Errorf("list epics: %w", err)
	}
	defer rows.Close()

	epics := make([]domain.Epic, 0)
	for rows.Next() {
		epic, err := scanEpic(rows)
		if err != nil {
			return nil, err
		}
		epics = append(epics, epic)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate epics: %w", err)
	}
	return epics, nil
}

func (s *Store) GetEpic(ctx context.Context, projectID int64, slug string) (domain.Epic, error) {
	epic, err := scanEpic(s.db.QueryRowContext(ctx, epicSelect+` WHERE e.project_id = ? AND e.slug = ?`+epicGroup, projectID, slug))
	if err != nil {
		return domain.Epic{}, notFound(err, "epic")
	}
	return epic, nil
}

// EpicUpdate lists the epic fields UpdateEpic may change; nil fields are kept.
type EpicUpdate struct {
	Name        *string
	Description *string
	Status      *domain.EpicStatus
}

// UpdateEpic changes an epic's name, description or status. The slug is fixed.
// The misc epic's description may change, but it cannot be renamed or marked
// done, and an epic with open tickets cannot be marked done.
func (s *Store) UpdateEpic(ctx context.Context, projectID int64, slug string, update EpicUpdate) (domain.Epic, error) {
	conn, err := beginImmediate(ctx, s.db)
	if err != nil {
		return domain.Epic{}, fmt.Errorf("begin epic update: %w", err)
	}
	defer conn.Close()
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(ctx, "ROLLBACK")
		}
	}()

	epic, err := scanEpic(conn.QueryRowContext(ctx, epicSelect+` WHERE e.project_id = ? AND e.slug = ?`+epicGroup, projectID, slug))
	if err != nil {
		return domain.Epic{}, notFound(err, "epic")
	}
	if update.Name != nil {
		name := domain.NormalizeName(*update.Name)
		if name == "" {
			return domain.Epic{}, errors.New("epic name is required")
		}
		if epic.IsMisc() && name != epic.Name {
			return domain.Epic{}, &RuleError{Kind: ErrEpicReserved, Message: "the Misc epic is built in and cannot be renamed"}
		}
		epic.Name = name
	}
	if update.Description != nil {
		epic.Description = *update.Description
	}
	if update.Status != nil {
		status := domain.EpicStatus(strings.ToLower(strings.TrimSpace(string(*update.Status))))
		if !status.Valid() {
			return domain.Epic{}, fmt.Errorf("invalid epic status %q", status)
		}
		if status == domain.EpicStatusDone && epic.Status != domain.EpicStatusDone {
			if epic.IsMisc() {
				return domain.Epic{}, &RuleError{Kind: ErrEpicReserved, Message: "the Misc epic is built in and cannot be marked done"}
			}
			if epic.Progress.Open > 0 {
				return domain.Epic{}, &RuleError{Kind: ErrEpicOpenTickets, Message: fmt.Sprintf("epic %s still has %d open ticket(s) (backlog, in-progress or review); finish or cancel them, or move them to another epic, before marking it done", epic.Slug, epic.Progress.Open)}
			}
		}
		epic.Status = status
	}
	if _, err := conn.ExecContext(ctx, `UPDATE epics SET name = ?, description = ?, status = ?, updated_at = ? WHERE id = ?`, epic.Name, epic.Description, epic.Status, timestamp(time.Now()), epic.ID); err != nil {
		return domain.Epic{}, classifyError(err)
	}
	updated, err := scanEpic(conn.QueryRowContext(ctx, epicSelect+` WHERE e.id = ?`+epicGroup, epic.ID))
	if err != nil {
		return domain.Epic{}, fmt.Errorf("read updated epic: %w", err)
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return domain.Epic{}, fmt.Errorf("commit epic update: %w", err)
	}
	committed = true
	return updated, nil
}

// DeleteEpic removes an empty epic. The misc epic and epics that still have
// tickets cannot be deleted.
func (s *Store) DeleteEpic(ctx context.Context, projectID int64, slug string) error {
	conn, err := beginImmediate(ctx, s.db)
	if err != nil {
		return fmt.Errorf("begin epic deletion: %w", err)
	}
	defer conn.Close()
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(ctx, "ROLLBACK")
		}
	}()

	epic, err := scanEpic(conn.QueryRowContext(ctx, epicSelect+` WHERE e.project_id = ? AND e.slug = ?`+epicGroup, projectID, slug))
	if err != nil {
		return notFound(err, "epic")
	}
	if epic.IsMisc() {
		return &RuleError{Kind: ErrEpicReserved, Message: "the Misc epic is built in and cannot be deleted"}
	}
	if epic.Progress.Total > 0 {
		return &RuleError{Kind: ErrEpicHasTickets, Message: fmt.Sprintf("epic %s still has %d ticket(s); move or delete them before deleting the epic", epic.Slug, epic.Progress.Total)}
	}
	if _, err := conn.ExecContext(ctx, `DELETE FROM epics WHERE id = ?`, epic.ID); err != nil {
		return classifyError(err)
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return fmt.Errorf("commit epic deletion: %w", err)
	}
	committed = true
	return nil
}

// checkTicketEpic verifies, inside a transaction, that epicID is an epic of
// projectID that is open.
func checkTicketEpic(ctx context.Context, conn *sql.Conn, projectID, epicID int64) error {
	var epicProject int64
	var slug string
	var status domain.EpicStatus
	if err := conn.QueryRowContext(ctx, `SELECT project_id, slug, status FROM epics WHERE id = ?`, epicID).Scan(&epicProject, &slug, &status); err != nil {
		return notFound(err, "epic")
	}
	if epicProject != projectID {
		return fmt.Errorf("epic belongs to another project: %w", ErrConflict)
	}
	if status == domain.EpicStatusDone {
		return epicDoneError(slug)
	}
	return nil
}

func epicDoneError(slug string) error {
	return &RuleError{Kind: ErrEpicDone, Message: fmt.Sprintf("epic %s is done: reopen it or use another epic", slug)}
}

func (s *Store) CreateTicket(ctx context.Context, project domain.Project, epicID int64, parentID *int64, title, description string, ticketType domain.TicketType, priority domain.Priority) (domain.Ticket, error) {
	project.Normalize()
	if project.ID <= 0 {
		return domain.Ticket{}, fmt.Errorf("project ID must be positive")
	}
	if err := project.Validate(); err != nil {
		return domain.Ticket{}, err
	}
	ticket := domain.Ticket{
		ProjectID: project.ID, EpicID: epicID, ParentID: parentID, Title: title, Description: description,
		Type: ticketType, Status: domain.StatusBacklog, Priority: priority,
	}
	ticket.Normalize()

	conn, err := beginImmediate(ctx, s.db)
	if err != nil {
		return domain.Ticket{}, fmt.Errorf("begin ticket creation: %w", err)
	}
	defer conn.Close()
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(ctx, "ROLLBACK")
		}
	}()

	var storedKey string
	var number int64
	if err := conn.QueryRowContext(ctx, `SELECT key, next_ticket_number FROM projects WHERE id = ?`, project.ID).Scan(&storedKey, &number); err != nil {
		return domain.Ticket{}, notFound(err, "project")
	}
	if storedKey != project.Key {
		return domain.Ticket{}, fmt.Errorf("project key changed: %w", ErrConflict)
	}
	if err := checkTicketEpic(ctx, conn, project.ID, epicID); err != nil {
		return domain.Ticket{}, err
	}
	if parentID != nil {
		var parentProjectID int64
		var parentKey string
		if err := conn.QueryRowContext(ctx, `SELECT project_id, key FROM tickets WHERE id = ?`, *parentID).Scan(&parentProjectID, &parentKey); err != nil {
			return domain.Ticket{}, notFound(err, "parent ticket")
		}
		if parentProjectID != project.ID {
			return domain.Ticket{}, fmt.Errorf("parent ticket belongs to another project: %w", ErrConflict)
		}
		ticket.ParentKey = &parentKey
	}
	if err := conn.QueryRowContext(ctx, `UPDATE projects SET next_ticket_number = next_ticket_number + 1, updated_at = ? WHERE id = ? AND key = ? RETURNING next_ticket_number - 1`, timestamp(time.Now()), project.ID, project.Key).Scan(&number); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			var currentKey string
			err = conn.QueryRowContext(ctx, `SELECT key FROM projects WHERE id = ?`, project.ID).Scan(&currentKey)
			if errors.Is(err, sql.ErrNoRows) {
				return domain.Ticket{}, fmt.Errorf("project: %w", ErrNotFound)
			}
			if err != nil {
				return domain.Ticket{}, fmt.Errorf("check project allocation: %w", err)
			}
			return domain.Ticket{}, fmt.Errorf("project key changed: %w", ErrConflict)
		}
		return domain.Ticket{}, classifyError(err)
	}

	now := time.Now().UTC()
	ticket.Number = number
	ticket.Key = fmt.Sprintf("%s-%d", project.Key, number)
	ticket.Revision = 1
	ticket.CreatedAt = now
	ticket.UpdatedAt = now
	if err := ticket.Validate(); err != nil {
		return domain.Ticket{}, err
	}
	result, err := conn.ExecContext(ctx, `INSERT INTO tickets (project_id, epic_id, parent_id, number, key, title, description, type, status, cancellation_reason, priority, flagged, revision, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ticket.ProjectID, ticket.EpicID, ticket.ParentID, ticket.Number, ticket.Key, ticket.Title, ticket.Description, ticket.Type, ticket.Status, ticket.CancellationReason, ticket.Priority, boolInt(ticket.Flagged), ticket.Revision, timestamp(now), timestamp(now))
	if err != nil {
		return domain.Ticket{}, classifyError(err)
	}
	ticket.ID, err = result.LastInsertId()
	if err != nil {
		return domain.Ticket{}, fmt.Errorf("read ticket ID: %w", err)
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return domain.Ticket{}, fmt.Errorf("commit ticket creation: %w", err)
	}
	committed = true
	return ticket, nil
}

type TicketFilter struct {
	EpicSlug  string
	ParentKey string
	Status    domain.Status
	Type      domain.TicketType
	Priority  domain.Priority
	Search    string
	Flagged   *bool
}

func (s *Store) ListTickets(ctx context.Context, projectID int64, filter TicketFilter) ([]domain.Ticket, error) {
	query := ticketSelect
	args := make([]any, 0, 7)
	if filter.EpicSlug != "" {
		query += ` JOIN epics e ON e.id = t.epic_id`
	}
	query += ` WHERE t.project_id = ?`
	args = append(args, projectID)
	if filter.EpicSlug != "" {
		query += ` AND e.slug = ?`
		args = append(args, filter.EpicSlug)
	}
	if filter.ParentKey != "" {
		query += ` AND p.key = ?`
		args = append(args, filter.ParentKey)
	}
	if filter.Status != "" {
		query += ` AND t.status = ?`
		args = append(args, filter.Status)
	}
	if filter.Type != "" {
		query += ` AND t.type = ?`
		args = append(args, filter.Type)
	}
	if filter.Priority != "" {
		query += ` AND t.priority = ?`
		args = append(args, filter.Priority)
	}
	if filter.Search != "" {
		query += ` AND instr(lower(t.title), lower(?)) > 0`
		args = append(args, filter.Search)
	}
	if filter.Flagged != nil {
		query += ` AND t.flagged = ?`
		args = append(args, boolInt(*filter.Flagged))
	}
	query += ` ORDER BY CASE t.priority WHEN 'high' THEN 0 WHEN 'medium' THEN 1 ELSE 2 END, t.number ASC`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list tickets: %w", err)
	}
	defer rows.Close()

	tickets := make([]domain.Ticket, 0)
	for rows.Next() {
		ticket, err := scanTicket(rows)
		if err != nil {
			return nil, err
		}
		tickets = append(tickets, ticket)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tickets: %w", err)
	}
	return tickets, nil
}

func (s *Store) GetTicket(ctx context.Context, projectID int64, key string) (domain.Ticket, error) {
	ticket, err := scanTicket(s.db.QueryRowContext(ctx, ticketSelect+` WHERE t.project_id = ? AND t.key = ?`, projectID, strings.ToUpper(strings.TrimSpace(key))))
	if err != nil {
		return domain.Ticket{}, notFound(err, "ticket")
	}
	return ticket, nil
}

func (s *Store) UpdateTicket(ctx context.Context, ticket domain.Ticket, expectedRevision *int64) (domain.Ticket, error) {
	ticket.Normalize()
	if ticket.ProjectID <= 0 || ticket.ID <= 0 {
		return domain.Ticket{}, fmt.Errorf("invalid ticket")
	}

	conn, err := beginImmediate(ctx, s.db)
	if err != nil {
		return domain.Ticket{}, fmt.Errorf("begin ticket update: %w", err)
	}
	defer conn.Close()
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(ctx, "ROLLBACK")
		}
	}()

	stored, err := scanTicket(conn.QueryRowContext(ctx, ticketSelect+` WHERE t.id = ? AND t.project_id = ? AND t.key = ?`, ticket.ID, ticket.ProjectID, ticket.Key))
	if err != nil {
		return domain.Ticket{}, notFound(err, "ticket")
	}
	// Immutable fields come from the stored record, so callers need only supply
	// the fields this method changes.
	previousStatus := stored.Status
	previousReason := stored.CancellationReason
	previousEpicID := stored.EpicID
	stored.EpicID = ticket.EpicID
	stored.Title = ticket.Title
	stored.Description = ticket.Description
	stored.Type = ticket.Type
	stored.Status = ticket.Status
	stored.CancellationReason = ticket.CancellationReason
	stored.Priority = ticket.Priority
	stored.Flagged = ticket.Flagged
	stored.Normalize()
	if err := stored.Validate(); err != nil {
		return domain.Ticket{}, err
	}
	// A done epic takes no new work: moving into it, or reopening one of its
	// closed tickets, is refused. Closing or editing tickets there is fine.
	reopening := (previousStatus == domain.StatusDone || previousStatus == domain.StatusCancelled) && stored.Status != previousStatus && stored.Status != domain.StatusDone && stored.Status != domain.StatusCancelled
	if stored.EpicID != previousEpicID || reopening {
		if err := checkTicketEpic(ctx, conn, stored.ProjectID, stored.EpicID); err != nil {
			return domain.Ticket{}, err
		}
	}

	now := time.Now().UTC()
	query := `UPDATE tickets SET epic_id = ?, title = ?, description = ?, type = ?, status = ?, cancellation_reason = ?, priority = ?, flagged = ?, revision = revision + 1, updated_at = ? WHERE id = ? AND project_id = ? AND key = ?`
	args := []any{stored.EpicID, stored.Title, stored.Description, stored.Type, stored.Status, stored.CancellationReason, stored.Priority, boolInt(stored.Flagged), timestamp(now), stored.ID, stored.ProjectID, stored.Key}
	if expectedRevision != nil {
		query += ` AND revision = ?`
		args = append(args, *expectedRevision)
	}
	result, err := conn.ExecContext(ctx, query, args...)
	if err != nil {
		return domain.Ticket{}, classifyError(err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return domain.Ticket{}, fmt.Errorf("read ticket update result: %w", err)
	}
	if affected == 0 {
		return domain.Ticket{}, fmt.Errorf("ticket revision: %w", ErrConflict)
	}
	if stored.Status == domain.StatusCancelled && (previousStatus != domain.StatusCancelled || !equalOptionalString(previousReason, stored.CancellationReason)) {
		if _, err := conn.ExecContext(ctx, `INSERT INTO ticket_notes (ticket_id, kind, body, actor, created_at) VALUES (?, ?, ?, NULL, ?)`, stored.ID, domain.NoteKindCancellation, *stored.CancellationReason, timestamp(now)); err != nil {
			return domain.Ticket{}, classifyError(err)
		}
	}

	updated, err := scanTicket(conn.QueryRowContext(ctx, ticketSelect+` WHERE t.id = ?`, stored.ID))
	if err != nil {
		return domain.Ticket{}, fmt.Errorf("read updated ticket: %w", err)
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return domain.Ticket{}, fmt.Errorf("commit ticket update: %w", err)
	}
	committed = true
	return updated, nil
}

func (s *Store) AddTicketNote(ctx context.Context, projectID int64, key string, note domain.TicketNote) (domain.TicketNote, error) {
	note.Normalize()
	note.CreatedAt = time.Now().UTC()
	row := s.db.QueryRowContext(ctx, `INSERT INTO ticket_notes (ticket_id, kind, body, actor, created_at)
		SELECT id, ?, ?, ?, ? FROM tickets WHERE project_id = ? AND key = ?
		RETURNING id, ticket_id, kind, body, actor, created_at`, note.Kind, note.Body, note.Actor, timestamp(note.CreatedAt), projectID, strings.ToUpper(strings.TrimSpace(key)))
	created, err := scanTicketNote(row)
	if err != nil {
		return domain.TicketNote{}, notFound(err, "ticket")
	}
	if err := created.Validate(); err != nil {
		return domain.TicketNote{}, err
	}
	return created, nil
}

func (s *Store) ListTicketNotes(ctx context.Context, projectID int64, key string) ([]domain.TicketNote, error) {
	if _, err := s.GetTicket(ctx, projectID, key); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT n.id, n.ticket_id, n.kind, n.body, n.actor, n.created_at
		FROM ticket_notes n JOIN tickets t ON t.id = n.ticket_id
		WHERE t.project_id = ? AND t.key = ? ORDER BY n.created_at ASC, n.id ASC`, projectID, strings.ToUpper(strings.TrimSpace(key)))
	if err != nil {
		return nil, fmt.Errorf("list ticket notes: %w", err)
	}
	defer rows.Close()

	notes := make([]domain.TicketNote, 0)
	for rows.Next() {
		note, err := scanTicketNote(rows)
		if err != nil {
			return nil, err
		}
		notes = append(notes, note)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate ticket notes: %w", err)
	}
	return notes, nil
}

func (s *Store) DeleteTicket(ctx context.Context, projectID int64, key string) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM tickets WHERE project_id = ? AND key = ?`, projectID, strings.ToUpper(strings.TrimSpace(key)))
	if err != nil {
		return classifyError(err)
	}
	return requireAffected(result, "ticket")
}

const ticketSelect = `SELECT t.id, t.project_id, t.epic_id, t.parent_id, p.key, t.number, t.key, t.title, t.description, t.type, t.status, t.cancellation_reason, t.priority, t.flagged, t.revision, t.created_at, t.updated_at FROM tickets t LEFT JOIN tickets p ON p.id = t.parent_id`

type rowScanner interface {
	Scan(...any) error
}

const projectSelect = `SELECT id, key, name, status, status_note, status_changed_at FROM projects`

func scanProject(row rowScanner) (domain.Project, error) {
	var project domain.Project
	var changedAt sql.NullString
	if err := row.Scan(&project.ID, &project.Key, &project.Name, &project.Status, &project.StatusNote, &changedAt); err != nil {
		return domain.Project{}, fmt.Errorf("scan project: %w", err)
	}
	if changedAt.Valid {
		at, err := time.Parse(time.RFC3339Nano, changedAt.String)
		if err != nil {
			return domain.Project{}, fmt.Errorf("parse project status time: %w", err)
		}
		project.StatusChangedAt = &at
	}
	return project, nil
}

func scanEpic(row rowScanner) (domain.Epic, error) {
	var epic domain.Epic
	var createdAt, updatedAt string
	if err := row.Scan(&epic.ID, &epic.ProjectID, &epic.Name, &epic.Slug, &epic.Description, &epic.Status, &createdAt, &updatedAt,
		&epic.Progress.Total, &epic.Progress.Done, &epic.Progress.Cancelled, &epic.Progress.Open); err != nil {
		return domain.Epic{}, fmt.Errorf("scan epic: %w", err)
	}
	var err error
	if epic.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt); err != nil {
		return domain.Epic{}, fmt.Errorf("parse epic creation time: %w", err)
	}
	if epic.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedAt); err != nil {
		return domain.Epic{}, fmt.Errorf("parse epic update time: %w", err)
	}
	epic.CreatedAt = epic.CreatedAt.UTC()
	epic.UpdatedAt = epic.UpdatedAt.UTC()
	return epic, nil
}

func scanTicket(row rowScanner) (domain.Ticket, error) {
	var ticket domain.Ticket
	var parentID sql.NullInt64
	var parentKey, cancellationReason sql.NullString
	var flagged int
	var createdAt, updatedAt string
	if err := row.Scan(&ticket.ID, &ticket.ProjectID, &ticket.EpicID, &parentID, &parentKey, &ticket.Number, &ticket.Key, &ticket.Title, &ticket.Description, &ticket.Type, &ticket.Status, &cancellationReason, &ticket.Priority, &flagged, &ticket.Revision, &createdAt, &updatedAt); err != nil {
		return domain.Ticket{}, fmt.Errorf("scan ticket: %w", err)
	}
	if parentID.Valid {
		ticket.ParentID = &parentID.Int64
	}
	if parentKey.Valid {
		ticket.ParentKey = &parentKey.String
	}
	if cancellationReason.Valid {
		ticket.CancellationReason = &cancellationReason.String
	}
	if flagged != 0 && flagged != 1 {
		return domain.Ticket{}, fmt.Errorf("scan ticket: invalid flagged value %d", flagged)
	}
	var err error
	ticket.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return domain.Ticket{}, fmt.Errorf("parse ticket creation time: %w", err)
	}
	ticket.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedAt)
	if err != nil {
		return domain.Ticket{}, fmt.Errorf("parse ticket update time: %w", err)
	}
	ticket.CreatedAt = ticket.CreatedAt.UTC()
	ticket.UpdatedAt = ticket.UpdatedAt.UTC()
	ticket.Flagged = flagged == 1
	return ticket, nil
}

func scanTicketNote(row rowScanner) (domain.TicketNote, error) {
	var note domain.TicketNote
	var actor sql.NullString
	var createdAt string
	if err := row.Scan(&note.ID, &note.TicketID, &note.Kind, &note.Body, &actor, &createdAt); err != nil {
		return domain.TicketNote{}, fmt.Errorf("scan ticket note: %w", err)
	}
	if actor.Valid {
		note.Actor = &actor.String
	}
	parsed, err := time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return domain.TicketNote{}, fmt.Errorf("parse note creation time: %w", err)
	}
	note.CreatedAt = parsed.UTC()
	return note, nil
}

func equalOptionalString(left, right *string) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

func timestamp(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func beginImmediate(ctx context.Context, db *sql.DB) (*sql.Conn, error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

func notFound(err error, entity string) error {
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%s: %w", entity, ErrNotFound)
	}
	return err
}

func requireAffected(result sql.Result, entity string) error {
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read %s deletion result: %w", entity, err)
	}
	if affected == 0 {
		return fmt.Errorf("%s: %w", entity, ErrNotFound)
	}
	return nil
}

func classifyError(err error) error {
	message := strings.ToLower(err.Error())
	switch {
	case strings.Contains(message, "unique constraint failed"):
		return fmt.Errorf("database uniqueness constraint: %w", ErrAlreadyExists)
	case strings.Contains(message, "foreign key constraint failed"):
		return fmt.Errorf("database foreign key constraint: %w", ErrConflict)
	default:
		return err
	}
}
