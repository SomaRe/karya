package sqlite

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"sync"
	"time"
)

// changeWatch is a connection that never writes, kept open to notice commits
// made by every other connection: this process's own and the CLI's.
type changeWatch struct {
	mu   sync.Mutex
	db   *sql.DB
	conn *sql.Conn
	id   string
}

// ChangeMarker returns a string that is different after anything in the
// database has changed. It may also change when nothing has (after a restart,
// or when SQLite tidies its log), so it says "look again", not what happened.
//
// It is SQLite's data_version, which only counts other connections' commits and
// only means something within one connection. Hence the connection of its own,
// and the random id that keeps a new connection from repeating an old marker.
func (s *Store) ChangeMarker(ctx context.Context) (string, error) {
	w := &s.watch
	w.mu.Lock()
	defer w.mu.Unlock()

	// A caller going away must not cost the connection, and with it everyone's marker.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()

	if w.conn == nil {
		if err := w.open(ctx, s.path); err != nil {
			w.close()
			return "", fmt.Errorf("watch database: %w", err)
		}
	}
	var version int64
	if err := w.conn.QueryRowContext(ctx, "PRAGMA data_version").Scan(&version); err != nil {
		w.close() // the next call starts afresh
		return "", fmt.Errorf("read change marker: %w", err)
	}
	return fmt.Sprintf("%s-%d", w.id, version), nil
}

func (w *changeWatch) open(ctx context.Context, path string) error {
	id := make([]byte, 8)
	if _, err := rand.Read(id); err != nil {
		return err
	}
	w.id = hex.EncodeToString(id)
	var err error
	if w.db, err = sql.Open("sqlite", databaseURI(path)+"?mode=ro"); err != nil {
		return err
	}
	if w.conn, err = w.db.Conn(ctx); err != nil {
		return err
	}
	_, err = w.conn.ExecContext(ctx, "PRAGMA busy_timeout = 2000")
	return err
}

func (w *changeWatch) close() {
	if w.conn != nil {
		_ = w.conn.Close()
	}
	if w.db != nil {
		_ = w.db.Close()
	}
	w.conn, w.db = nil, nil
}
