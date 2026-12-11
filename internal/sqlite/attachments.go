package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/somare/karya/internal/domain"
)

// schemaV6 adds images on tickets. The table holds what is known about each
// image; the images themselves are files in FilesDir.
var schemaV6 = []string{
	`CREATE TABLE ticket_attachments (
		id INTEGER PRIMARY KEY,
		ticket_id INTEGER NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
		name TEXT NOT NULL,
		file TEXT NOT NULL UNIQUE,
		mime_type TEXT NOT NULL,
		size INTEGER NOT NULL,
		actor TEXT NULL,
		created_at TEXT NOT NULL,
		UNIQUE(ticket_id, name)
	)`,
}

// FilesDir is the folder beside the database that holds attached images.
func (s *Store) FilesDir() string { return s.filesDir }

const attachmentColumns = `id, ticket_id, name, file, mime_type, size, actor, created_at`

// AddAttachment records an image on a ticket. A name the ticket already uses
// is ErrAlreadyExists.
func (s *Store) AddAttachment(ctx context.Context, projectID int64, key string, a domain.Attachment) (domain.Attachment, error) {
	row := s.db.QueryRowContext(ctx, `INSERT INTO ticket_attachments (ticket_id, name, file, mime_type, size, actor, created_at)
		SELECT id, ?, ?, ?, ?, ?, ? FROM tickets WHERE project_id = ? AND key = ?
		RETURNING `+attachmentColumns, a.Name, a.File, a.MIMEType, a.Size, a.Actor, timestamp(time.Now()), projectID, strings.ToUpper(strings.TrimSpace(key)))
	created, err := scanAttachment(row)
	if err != nil {
		return domain.Attachment{}, classifyError(notFound(err, "ticket"))
	}
	return created, nil
}

// ListAttachments lists a ticket's images, oldest first.
func (s *Store) ListAttachments(ctx context.Context, projectID int64, key string) ([]domain.Attachment, error) {
	ticket, err := s.GetTicket(ctx, projectID, key)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+attachmentColumns+` FROM ticket_attachments WHERE ticket_id = ? ORDER BY created_at, id`, ticket.ID)
	if err != nil {
		return nil, fmt.Errorf("list attachments: %w", err)
	}
	defer rows.Close()
	list := make([]domain.Attachment, 0)
	for rows.Next() {
		a, err := scanAttachment(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	return list, rows.Err()
}

// GetAttachment finds an image by the name of its stored file.
func (s *Store) GetAttachment(ctx context.Context, file string) (domain.Attachment, error) {
	a, err := scanAttachment(s.db.QueryRowContext(ctx, `SELECT `+attachmentColumns+` FROM ticket_attachments WHERE file = ?`, file))
	return a, notFound(err, "image")
}

// DeleteAttachment forgets an image; removing its file is up to the caller.
func (s *Store) DeleteAttachment(ctx context.Context, file string) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM ticket_attachments WHERE file = ?`, file)
	if err != nil {
		return classifyError(err)
	}
	return requireAffected(result, "image")
}

func scanAttachment(row rowScanner) (domain.Attachment, error) {
	var a domain.Attachment
	var actor sql.NullString
	var createdAt string
	if err := row.Scan(&a.ID, &a.TicketID, &a.Name, &a.File, &a.MIMEType, &a.Size, &actor, &createdAt); err != nil {
		return domain.Attachment{}, fmt.Errorf("scan attachment: %w", err)
	}
	if actor.Valid {
		a.Actor = &actor.String
	}
	at, err := time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return domain.Attachment{}, fmt.Errorf("parse attachment time: %w", err)
	}
	a.CreatedAt = at.UTC()
	return a, nil
}
