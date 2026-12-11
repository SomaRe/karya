package cmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// runCLI runs the root command against a database file and returns its output.
// Cobra keeps flag values between runs, so each test orders its calls to avoid
// reusing an earlier --epic.
func runCLI(t *testing.T, db string, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	rootCmd.SetOut(&out)
	rootCmd.SetErr(&out)
	rootCmd.SetArgs(append([]string{"--db", db}, args...))
	err := rootCmd.Execute()
	resetFlags(rootCmd)
	if store != nil {
		_ = store.Close()
		store, app = nil, nil
	}
	return out.String(), err
}

// resetFlags puts every flag back to its default so one run cannot leak into
// the next.
func resetFlags(c *cobra.Command) {
	c.Flags().VisitAll(func(f *pflag.Flag) {
		if list, ok := f.Value.(pflag.SliceValue); ok {
			_ = list.Replace(nil)
		} else {
			_ = f.Value.Set(f.DefValue)
		}
		f.Changed = false
	})
	for _, sub := range c.Commands() {
		resetFlags(sub)
	}
}

func TestEpicCommandsAndRequiredEpicOnTicketCreate(t *testing.T) {
	db := filepath.Join(t.TempDir(), "karya.db")
	previous := jsonOutput
	t.Cleanup(func() { jsonOutput = previous; rootCmd.SetArgs(nil) })

	if _, err := runCLI(t, db, "project", "create", "Application", "--key", "APP"); err != nil {
		t.Fatal(err)
	}

	// A ticket needs an epic: the error lists the open ones.
	_, err := runCLI(t, db, "ticket", "create", "No epic", "--project", "APP")
	if err == nil || !strings.Contains(err.Error(), "epic is required") || !strings.Contains(err.Error(), "misc") {
		t.Fatalf("ticket create without epic error = %v", err)
	}

	out, err := runCLI(t, db, "epic", "create", "Feature One", "--project", "APP")
	if err != nil || !strings.Contains(out, "feature-one") {
		t.Fatalf("epic create = %q, %v", out, err)
	}
	if _, err := runCLI(t, db, "epic", "create", "Misc", "--project", "APP"); err == nil || !strings.Contains(err.Error(), "reserved") {
		t.Fatalf("epic create misc error = %v", err)
	}
	out, err = runCLI(t, db, "ticket", "create", "With epic", "--project", "APP", "--epic", "feature-one")
	if err != nil || !strings.Contains(out, "APP-1") {
		t.Fatalf("ticket create = %q, %v", out, err)
	}
	if _, err := runCLI(t, db, "ticket", "create", "Bad epic", "--project", "APP", "--epic", "nope"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("unknown epic error = %v", err)
	}

	jsonOutput = true
	out, err = runCLI(t, db, "--json", "epic", "list", "--project", "APP")
	if err != nil {
		t.Fatal(err)
	}
	var epics []struct {
		Slug     string `json:"slug"`
		Status   string `json:"status"`
		Progress struct {
			Total int `json:"total"`
			Open  int `json:"open"`
		} `json:"progress"`
	}
	if err := json.Unmarshal([]byte(out), &epics); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if len(epics) != 2 || epics[0].Slug != "feature-one" || epics[0].Progress.Total != 1 || epics[0].Progress.Open != 1 || epics[1].Slug != "misc" || epics[1].Status != "open" {
		t.Fatalf("epics = %+v", epics)
	}
	out, err = runCLI(t, db, "--json", "ticket", "list", "--project", "APP", "--epic", "feature-one")
	if err != nil || !strings.Contains(out, `"epic_id"`) || strings.Contains(out, "area") {
		t.Fatalf("ticket list = %q, %v", out, err)
	}
	jsonOutput = false

	if _, err := runCLI(t, db, "epic", "delete", "feature-one", "--project", "APP", "--yes"); err == nil || !strings.Contains(err.Error(), "1 ticket") {
		t.Fatalf("delete non-empty epic error = %v", err)
	}
	if _, err := runCLI(t, db, "epic", "delete", "misc", "--project", "APP", "--yes"); err == nil || !strings.Contains(err.Error(), "built in") {
		t.Fatalf("delete misc error = %v", err)
	}
	if _, err := runCLI(t, db, "area", "list", "--project", "APP"); err == nil {
		t.Fatal("the area command still exists")
	}
}

type epicJSON struct {
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
	Status      string `json:"status"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
	Progress    struct {
		Total     int `json:"total"`
		Done      int `json:"done"`
		Cancelled int `json:"cancelled"`
		Open      int `json:"open"`
	} `json:"progress"`
}

func TestEpicLifecycleDescriptionAndFilters(t *testing.T) {
	db := filepath.Join(t.TempDir(), "karya.db")
	previous := jsonOutput
	t.Cleanup(func() { jsonOutput = previous; rootCmd.SetArgs(nil) })
	run := func(args ...string) string {
		t.Helper()
		out, err := runCLI(t, db, args...)
		if err != nil {
			t.Fatalf("%v: %v (%s)", args, err, out)
		}
		return out
	}
	fail := func(want string, args ...string) {
		t.Helper()
		out, err := runCLI(t, db, args...)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%v: error = %v (%s), want %q", args, err, out, want)
		}
	}
	getEpic := func(slug string) epicJSON {
		t.Helper()
		var e epicJSON
		out := run("--json", "epic", "get", slug, "--project", "APP")
		if err := json.Unmarshal([]byte(out), &e); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return e
	}
	listSlugs := func(args ...string) []string {
		t.Helper()
		var epics []epicJSON
		out := run(append([]string{"--json", "epic", "list", "--project", "APP"}, args...)...)
		if err := json.Unmarshal([]byte(out), &epics); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		slugs := []string{}
		for _, e := range epics {
			slugs = append(slugs, e.Slug)
		}
		return slugs
	}

	run("project", "create", "Application", "--key", "APP")
	run("epic", "create", "Sync Engine", "--project", "APP", "--description", "Goal: ordered replay.\nDone when APP-1 closes.")
	e := getEpic("sync-engine")
	if e.Description != "Goal: ordered replay.\nDone when APP-1 closes." || e.Status != "open" || e.Name != "Sync Engine" || e.CreatedAt == "" || e.UpdatedAt == "" {
		t.Fatalf("epic = %+v", e)
	}
	human := run("epic", "get", "sync-engine", "--project", "APP")
	for _, want := range []string{"Sync Engine", "sync-engine", "open", "0 done, 0 open, 0 cancelled (0 tickets)", "Goal: ordered replay."} {
		if !strings.Contains(human, want) {
			t.Errorf("epic get output lacks %q:\n%s", want, human)
		}
	}

	run("epic", "update", "sync-engine", "--project", "APP", "--name", "Sync", "--description", "New goal")
	if e = getEpic("sync-engine"); e.Name != "Sync" || e.Description != "New goal" || e.Slug != "sync-engine" {
		t.Fatalf("after update = %+v", e)
	}
	// A description can be cleared; other fields stay.
	run("epic", "update", "sync-engine", "--project", "APP", "--description", "")
	if e = getEpic("sync-engine"); e.Description != "" || e.Name != "Sync" {
		t.Fatalf("after clearing = %+v", e)
	}
	fail("at least one", "epic", "update", "sync-engine", "--project", "APP")
	fail("invalid epic status", "epic", "update", "sync-engine", "--project", "APP", "--status", "closed")
	fail("not found", "epic", "update", "nope", "--project", "APP", "--status", "done")

	// Open tickets block done; closing them allows it.
	run("ticket", "create", "One", "--project", "APP", "--epic", "sync-engine")
	run("ticket", "create", "Two", "--project", "APP", "--epic", "sync-engine")
	fail("open ticket", "epic", "update", "sync-engine", "--project", "APP", "--status", "done")
	run("ticket", "update", "APP-1", "--project", "APP", "--status", "done", "--revision", "1")
	fail("open ticket", "epic", "update", "sync-engine", "--project", "APP", "--status", "done")
	run("ticket", "update", "APP-2", "--project", "APP", "--status", "cancelled", "--reason", "dropped", "--revision", "1")
	if e = getEpic("sync-engine"); e.Progress.Total != 2 || e.Progress.Done != 1 || e.Progress.Cancelled != 1 || e.Progress.Open != 0 {
		t.Fatalf("progress = %+v", e.Progress)
	}
	run("epic", "update", "sync-engine", "--project", "APP", "--status", "done")

	// Done epics are hidden by default and shown by --all or --status done.
	if got := strings.Join(listSlugs(), ","); got != "misc" {
		t.Fatalf("default list = %s", got)
	}
	if got := strings.Join(listSlugs("--all"), ","); got != "misc,sync-engine" {
		t.Fatalf("--all list = %s", got)
	}
	if got := strings.Join(listSlugs("--status", "done"), ","); got != "sync-engine" {
		t.Fatalf("--status done list = %s", got)
	}
	if got := strings.Join(listSlugs("--status", "open"), ","); got != "misc" {
		t.Fatalf("--status open list = %s", got)
	}
	fail("cannot be combined", "epic", "list", "--project", "APP", "--all", "--status", "done")
	fail("invalid epic status", "epic", "list", "--project", "APP", "--status", "nope")
	human = run("epic", "list", "--project", "APP", "--all")
	if !strings.Contains(human, "SLUG") || !strings.Contains(human, "sync-engine") || !strings.Contains(human, "done") {
		t.Fatalf("human list:\n%s", human)
	}

	// A done epic takes no tickets, moved or new, and nothing reopens inside it.
	fail("done", "ticket", "create", "Three", "--project", "APP", "--epic", "sync-engine")
	run("ticket", "create", "Misc work", "--project", "APP", "--epic", "misc")
	fail("done", "ticket", "update", "APP-3", "--project", "APP", "--epic", "sync-engine", "--revision", "1")
	fail("done", "ticket", "update", "APP-1", "--project", "APP", "--status", "backlog", "--revision", "2")
	// The error for a missing epic names only open epics.
	fail("misc", "ticket", "create", "No epic", "--project", "APP")
	if out, err := runCLI(t, db, "ticket", "create", "No epic", "--project", "APP"); err == nil || strings.Contains(err.Error(), "sync-engine") {
		t.Fatalf("missing-epic error lists a done epic: %v %s", err, out)
	}

	// Reopen, then tickets work again.
	run("epic", "update", "sync-engine", "--project", "APP", "--status", "open")
	run("ticket", "create", "Three", "--project", "APP", "--epic", "sync-engine")
	run("ticket", "update", "APP-3", "--project", "APP", "--epic", "sync-engine", "--revision", "1")

	// misc is protected: not renamable, not done, not deletable; description is editable.
	fail("built in", "epic", "update", "misc", "--project", "APP", "--name", "Other")
	fail("built in", "epic", "update", "misc", "--project", "APP", "--status", "done")
	fail("built in", "epic", "delete", "misc", "--project", "APP", "--yes")
	run("epic", "update", "misc", "--project", "APP", "--description", "Small stuff")
	if e = getEpic("misc"); e.Description != "Small stuff" || e.Name != "Misc" {
		t.Fatalf("misc = %+v", e)
	}
}

func TestEpicJSONShape(t *testing.T) {
	db := filepath.Join(t.TempDir(), "karya.db")
	t.Cleanup(func() { rootCmd.SetArgs(nil) })
	if _, err := runCLI(t, db, "project", "create", "Application", "--key", "APP"); err != nil {
		t.Fatal(err)
	}
	out, err := runCLI(t, db, "--json", "epic", "create", "Shape", "--project", "APP", "--slug", "the-shape", "--description", "d")
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(out), &raw); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	for _, key := range []string{"id", "project_id", "name", "slug", "description", "status", "created_at", "updated_at", "progress"} {
		if _, ok := raw[key]; !ok {
			t.Errorf("epic JSON lacks %q: %s", key, out)
		}
	}
	progress, _ := raw["progress"].(map[string]any)
	for _, key := range []string{"total", "done", "cancelled", "open"} {
		if _, ok := progress[key]; !ok {
			t.Errorf("progress JSON lacks %q: %s", key, out)
		}
	}
	if raw["slug"] != "the-shape" || raw["description"] != "d" {
		t.Errorf("epic JSON = %s", out)
	}
	out, err = runCLI(t, db, "--json", "epic", "update", "the-shape", "--project", "APP", "--status", "done")
	if err != nil || !strings.Contains(out, `"status":"done"`) {
		t.Fatalf("update JSON = %q, %v", out, err)
	}
	if out, err := runCLI(t, db, "--json", "epic", "list", "--project", "APP", "--status", "done"); err != nil || !strings.HasPrefix(out, "[") {
		t.Fatalf("list JSON = %q, %v", out, err)
	}
	// An empty filtered list is [], not null.
	if _, err := runCLI(t, db, "project", "create", "Other", "--key", "OTH"); err != nil {
		t.Fatal(err)
	}
	if out, err := runCLI(t, db, "--json", "epic", "list", "--project", "OTH", "--status", "done"); err != nil || strings.TrimSpace(out) != "[]" {
		t.Fatalf("empty list JSON = %q, %v", out, err)
	}
}

func TestAttachmentCommands(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "karya.db")
	png := []byte("\x89PNG\r\n\x1a\nrest")
	shot := filepath.Join(dir, "Login bug.png")
	if err := os.WriteFile(shot, png, 0o600); err != nil {
		t.Fatal(err)
	}
	text := filepath.Join(dir, "fake.png")
	if err := os.WriteFile(text, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) string {
		t.Helper()
		out, err := runCLI(t, db, args...)
		if err != nil {
			t.Fatalf("%v: %v (%s)", args, err, out)
		}
		return out
	}
	run("project", "create", "App", "--key", "APP")
	// A bad image stops the command before the ticket is created.
	if _, err := runCLI(t, db, "ticket", "create", "Bad", "--project", "APP", "--epic", "misc", "--attach", text); err == nil || !strings.Contains(err.Error(), "not a PNG") {
		t.Fatalf("bad image error = %v", err)
	}
	run("ticket", "create", "Bug", "--project", "APP", "--epic", "misc", "--attach", shot, "--description", "![x](attachment:Login-bug.png)")
	run("ticket", "note", "add", "APP-1", "see ![x](attachment:after.png)", "--project", "APP")
	out := run("ticket", "attachment", "add", "APP-1", shot, "--name", "after.png", "--project", "APP", "--actor", "me")
	if !strings.Contains(out, "![after](attachment:after.png)") {
		t.Fatalf("add output = %s", out)
	}
	if _, err := runCLI(t, db, "ticket", "note", "add", "APP-1", "again", "--project", "APP", "--attach", shot); err == nil || !strings.Contains(err.Error(), "already has an image named Login-bug.png") {
		t.Fatalf("duplicate error = %v", err)
	}
	var list []attachmentWithPath
	if err := json.Unmarshal([]byte(run("ticket", "attachment", "list", "APP-1", "--project", "APP", "--json")), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Name != "Login-bug.png" || list[1].Name != "after.png" || *list[1].Actor != "me" {
		t.Fatalf("list = %+v", list)
	}
	if got, err := os.ReadFile(list[0].Path); err != nil || !bytes.Equal(got, png) {
		t.Fatalf("file = %q, %v", got, err)
	}
	run("ticket", "attachment", "delete", "APP-1", "after.png", "--yes", "--project", "APP")
	if _, err := os.Stat(list[1].Path); !os.IsNotExist(err) {
		t.Fatalf("file of deleted image: %v", err)
	}
	// Deleting a ticket takes its images along.
	run("ticket", "delete", "APP-1", "--yes", "--project", "APP")
	if files, err := os.ReadDir(filepath.Join(dir, "files")); err != nil || len(files) != 0 {
		t.Fatalf("files left = %v, %v", files, err)
	}
}
