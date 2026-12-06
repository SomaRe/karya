package cmd

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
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
	if store != nil {
		_ = store.Close()
		store, app = nil, nil
	}
	return out.String(), err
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
