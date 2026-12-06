package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/somare/karya/internal/service"
	"github.com/somare/karya/internal/sqlite"
	"github.com/spf13/cobra"
)

func TestProtectDefaultDatabaseDir(t *testing.T) {
	path := filepath.Join(t.TempDir(), "private", "karya.db")
	if err := protectDefaultDatabaseDir(path); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o700 {
		t.Fatalf("directory permissions = %o, want 700", info.Mode().Perm())
	}
}

func TestAgentGuideCoversMutationSafety(t *testing.T) {
	for _, required := range []string{"status:   backlog | in-progress | review | done | cancelled", "--reason", "--parent", "ticket note add", "Karya generates the UTC timestamp", "never blindly retry", "karya use PROJECT", "`.karya`, configuration", "nearest associated ancestor", "karya epic list --json", "epic update offline-mode --status done", "Use `misc` only for small work", "Do not\n   create an Epic for one or two Tickets", "A done Epic takes no new Tickets", "new Epic", "--epic"} {
		if !strings.Contains(agentGuide, required) {
			t.Errorf("agent guide does not contain %q", required)
		}
	}
	if strings.Contains(strings.ToLower(agentGuide), "area") {
		t.Fatal("agent guide still mentions areas")
	}
	if strings.Contains(agentGuide, "task | bug | spike | scope") {
		t.Fatal("agent guide still advertises the removed scope type")
	}
}

func TestDatabasePathUsesUserConfigDirectory(t *testing.T) {
	configDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configDir)

	path, err := databasePath("")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(configDir, "karya", "karya.db")
	if path != want {
		t.Fatalf("databasePath() = %q, want %q", path, want)
	}

	path, err = databasePath("/tmp/test.db")
	if err != nil {
		t.Fatal(err)
	}
	if path != "/tmp/test.db" {
		t.Fatalf("databasePath override = %q", path)
	}
}

func TestWriteResourceAndDeletedJSON(t *testing.T) {
	command := &cobra.Command{}
	var output bytes.Buffer
	command.SetOut(&output)
	previous := jsonOutput
	t.Cleanup(func() { jsonOutput = previous })
	jsonOutput = true

	if err := writeResource(command, struct {
		Name string `json:"name"`
	}{Name: "Karya"}, func() error {
		t.Fatal("human output called for JSON")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got, want := output.String(), "{\"name\":\"Karya\"}\n"; got != want {
		t.Fatalf("writeResource() = %q, want %q", got, want)
	}

	output.Reset()
	if err := writeDeleted(command, "APP-1"); err != nil {
		t.Fatal(err)
	}
	if got, want := output.String(), "{\"deleted\":\"APP-1\"}\n"; got != want {
		t.Fatalf("writeDeleted() = %q, want %q", got, want)
	}
}

func TestUseCommandJSONAndNoRepositoryFile(t *testing.T) {
	svc := commandTestService(t)
	if _, err := svc.CreateProject(context.Background(), "APP", "Application"); err != nil {
		t.Fatal(err)
	}
	projectDir := t.TempDir()
	t.Chdir(projectDir)

	previousApp, previousJSON := app, jsonOutput
	t.Cleanup(func() {
		app = previousApp
		jsonOutput = previousJSON
	})
	app = svc
	jsonOutput = true
	var output bytes.Buffer
	command := &cobra.Command{}
	command.SetOut(&output)
	if err := runUse(command, []string{"app"}); err != nil {
		t.Fatal(err)
	}
	var selected struct {
		ProjectKey string `json:"project_key"`
		Path       string `json:"path"`
	}
	if err := json.Unmarshal(output.Bytes(), &selected); err != nil {
		t.Fatal(err)
	}
	if selected.ProjectKey != "APP" || selected.Path != projectDir {
		t.Fatalf("use JSON = %+v", selected)
	}
	entries, err := os.ReadDir(projectDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("karya use created repository entries: %+v", entries)
	}
}

func TestResolveCommandProjectContextAndExplicitOverride(t *testing.T) {
	svc := commandTestService(t)
	ctx := context.Background()
	if _, err := svc.CreateProject(ctx, "APP", "Application"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateProject(ctx, "OTHER", "Other"); err != nil {
		t.Fatal(err)
	}
	projectDir := t.TempDir()
	if _, err := svc.UseProject(ctx, "APP", projectDir); err != nil {
		t.Fatal(err)
	}

	command := &cobra.Command{}
	command.Flags().String("project", "", "")
	if err := resolveCommandProject(command, svc, projectDir); err != nil {
		t.Fatal(err)
	}
	if got, _ := command.Flags().GetString("project"); got != "APP" {
		t.Fatalf("resolved project = %q, want APP", got)
	}

	override := &cobra.Command{}
	override.Flags().String("project", "", "")
	if err := override.Flags().Set("project", "OTHER"); err != nil {
		t.Fatal(err)
	}
	if err := resolveCommandProject(override, svc, projectDir); err != nil {
		t.Fatal(err)
	}
	if got, _ := override.Flags().GetString("project"); got != "OTHER" {
		t.Fatalf("explicit override = %q, want OTHER", got)
	}

	unselected := &cobra.Command{}
	unselected.Flags().String("project", "", "")
	err := resolveCommandProject(unselected, svc, t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "pass --project PROJECT or run karya use PROJECT") {
		t.Fatalf("no-context error = %v", err)
	}
}

func commandTestService(t *testing.T) *service.Service {
	t.Helper()
	store, err := sqlite.Open(filepath.Join(t.TempDir(), "karya.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	return service.New(store)
}
