package sqlite

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/somare/karya/internal/domain"
)

func TestChangeMarker(t *testing.T) {
	ctx := context.Background()
	// A path that would go wrong if it weren't escaped in the connection's URI.
	path := filepath.Join(t.TempDir(), "karya?mode=memory#x.db")
	server, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	cli, err := Open(path) // as another process would
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cli.Close() })

	mark := func() string {
		t.Helper()
		marker, err := server.ChangeMarker(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return marker
	}
	last := mark()
	changed := func(what string, run func() error) {
		t.Helper()
		if err := run(); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		next := mark()
		if next == last {
			t.Fatalf("%s: marker stayed %s", what, next)
		}
		last = next
	}
	same := func(what string, run func() error) {
		t.Helper()
		if err := run(); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if next := mark(); next != last {
			t.Fatalf("%s: marker went from %s to %s", what, last, next)
		}
	}

	same("nothing", func() error { return nil })
	changed("server's own write", func() error {
		_, err := server.CreateProject(ctx, domain.Project{Key: "APP", Name: "App"})
		return err
	})
	changed("another connection's write", func() error {
		_, err := cli.CreateProject(ctx, domain.Project{Key: "OTHER", Name: "Other"})
		return err
	})
	changed("delete", func() error { return cli.DeleteProject(ctx, "OTHER") })
	same("reads", func() error {
		if _, err := server.ListProjects(ctx); err != nil {
			return err
		}
		_, err := cli.ListProjects(ctx)
		return err
	})
	same("opening the database", func() error {
		other, err := Open(path)
		if err != nil {
			return err
		}
		return other.Close()
	})
	same("a caller that has gone away", func() error {
		gone, cancel := context.WithCancel(ctx)
		cancel()
		_, err := server.ChangeMarker(gone)
		return err
	})
	changed("a new connection", func() error {
		server.watch.close()
		return nil
	})
}
