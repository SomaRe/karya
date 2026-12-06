package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/somare/karya/internal/domain"
	"github.com/somare/karya/internal/sqlite"
)

func TestProjectContextSelectionResolutionAndCanonicalization(t *testing.T) {
	service := testService(t)
	ctx := context.Background()
	createProject(t, service, "APP")
	createProject(t, service, "OTHER")
	root := t.TempDir()
	nested := filepath.Join(root, "nested")
	deep := filepath.Join(nested, "deep")
	sibling := filepath.Join(root, "sibling")
	for _, path := range []string{deep, sibling} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	t.Chdir(root)
	selected, err := service.UseProject(ctx, "app", ".")
	if err != nil {
		t.Fatal(err)
	}
	if selected.ProjectKey != "APP" || selected.Path != root {
		t.Fatalf("UseProject() = %+v", selected)
	}
	resolved, err := service.ResolveProject(ctx, deep)
	if err != nil || resolved.ProjectKey != "APP" || resolved.Path != root {
		t.Fatalf("ResolveProject(deep) = %+v, %v", resolved, err)
	}

	if _, err := service.UseProject(ctx, "OTHER", nested); err != nil {
		t.Fatal(err)
	}
	resolved, err = service.ResolveProject(ctx, deep)
	if err != nil || resolved.ProjectKey != "OTHER" || resolved.Path != nested {
		t.Fatalf("nearest nested context = %+v, %v", resolved, err)
	}
	resolved, err = service.ResolveProject(ctx, sibling)
	if err != nil || resolved.ProjectKey != "APP" || resolved.Path != root {
		t.Fatalf("sibling context = %+v, %v", resolved, err)
	}

	if _, err := service.UseProject(ctx, "OTHER", root); err != nil {
		t.Fatal(err)
	}
	resolved, err = service.ResolveProject(ctx, root)
	if err != nil || resolved.ProjectKey != "OTHER" {
		t.Fatalf("reassociated context = %+v, %v", resolved, err)
	}
	if _, err := service.UseProject(ctx, "MISSING", root); !errors.Is(err, sqlite.ErrNotFound) {
		t.Fatalf("unknown project error = %v, want ErrNotFound", err)
	}
	if _, err := service.ResolveProject(ctx, t.TempDir()); !errors.Is(err, ErrNoProjectContext) {
		t.Fatalf("unselected directory error = %v, want ErrNoProjectContext", err)
	}

	target := filepath.Join(root, "target")
	link := filepath.Join(t.TempDir(), "project-link")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("create directory symlink: %v", err)
	}
	selected, err = service.UseProject(ctx, "APP", link)
	if err != nil || selected.Path != target {
		t.Fatalf("symlink selection = %+v, %v", selected, err)
	}
	resolved, err = service.ResolveProject(ctx, filepath.Join(target, "."))
	if err != nil || resolved.ProjectKey != "APP" || resolved.Path != target {
		t.Fatalf("canonical resolution = %+v, %v", resolved, err)
	}
}

func TestProjectAndEpicKeyAndSlugOperations(t *testing.T) {
	service := testService(t)
	ctx := context.Background()

	project, err := service.CreateProject(ctx, " app ", " Application ")
	if err != nil {
		t.Fatal(err)
	}
	if project.Key != "APP" || project.Name != "Application" {
		t.Fatalf("CreateProject() = %+v", project)
	}
	epic, err := service.CreateEpic(ctx, "app", " API Platform ", " API / V2 ", "Goal")
	if err != nil {
		t.Fatal(err)
	}
	if epic.Slug != "api-v2" {
		t.Fatalf("CreateEpic() slug = %q", epic.Slug)
	}
	derived, err := service.CreateEpic(ctx, "APP", " Mobile Apps ", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if derived.Slug != "mobile-apps" {
		t.Fatalf("derived slug = %q", derived.Slug)
	}
	got, err := service.GetEpic(ctx, " APP ", "API / V2")
	if err != nil || got.ID != epic.ID || got.Description != "Goal" {
		t.Fatalf("GetEpic() = %+v, %v", got, err)
	}
	epics, err := service.ListEpics(ctx, "app")
	if err != nil || len(epics) != 3 {
		t.Fatalf("ListEpics() = %+v, %v", epics, err)
	}
	if _, err := service.GetProject(ctx, "BAD-KEY"); err == nil {
		t.Fatal("GetProject accepted an invalid key")
	}
	if err := service.DeleteEpic(ctx, "app", "mobile apps"); err != nil {
		t.Fatal(err)
	}
}

func TestCreateTicketDefaultsAndProjectScoping(t *testing.T) {
	service := testService(t)
	ctx := context.Background()
	createProject(t, service, "APP")
	createProject(t, service, "OTHER")
	epic, err := service.CreateEpic(ctx, "APP", "API", "", "")
	if err != nil {
		t.Fatal(err)
	}

	defaulted, err := service.CreateTicket(ctx, TicketCreateInput{ProjectKey: " app ", EpicSlug: "misc", Title: " Default ticket "})
	if err != nil {
		t.Fatal(err)
	}
	if defaulted.Type != domain.TicketTypeTask || defaulted.Priority != domain.PriorityMedium || defaulted.EpicID == 0 {
		t.Fatalf("default ticket = %+v", defaulted)
	}
	assigned, err := service.CreateTicket(ctx, TicketCreateInput{
		ProjectKey: "APP", EpicSlug: " API ", Title: "Assigned", Type: " BUG ", Priority: " HIGH ",
	})
	if err != nil {
		t.Fatal(err)
	}
	if assigned.EpicID != epic.ID || assigned.Type != domain.TicketTypeBug || assigned.Priority != domain.PriorityHigh {
		t.Fatalf("assigned ticket = %+v", assigned)
	}
	if _, err := service.CreateTicket(ctx, TicketCreateInput{ProjectKey: "APP", EpicSlug: "missing", Title: "No epic"}); !errors.Is(err, sqlite.ErrNotFound) {
		t.Fatalf("missing epic error = %v, want ErrNotFound", err)
	}
	if _, err := service.GetTicket(ctx, "OTHER", assigned.Key); !errors.Is(err, sqlite.ErrNotFound) {
		t.Fatalf("cross-project ticket error = %v, want ErrNotFound", err)
	}
	if _, err := service.CreateTicket(ctx, TicketCreateInput{ProjectKey: "APP", EpicSlug: "misc", Title: "Bad", Type: "feature"}); err == nil {
		t.Fatal("CreateTicket accepted an invalid type")
	}
}

func TestListTicketsValidatesAndNormalizesFilters(t *testing.T) {
	service := testService(t)
	ctx := context.Background()
	createProject(t, service, "APP")
	if _, err := service.CreateEpic(ctx, "APP", "API", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CreateTicket(ctx, TicketCreateInput{ProjectKey: "APP", EpicSlug: "api", Title: "Search API", Type: "bug", Priority: "high"}); err != nil {
		t.Fatal(err)
	}
	flagged := false
	tickets, err := service.ListTickets(ctx, TicketListInput{ProjectKey: " app ", EpicSlug: " API ", Type: " BUG ", Priority: " HIGH ", Status: " BACKLOG ", Search: "  search  ", Flagged: &flagged})
	if err != nil || len(tickets) != 1 {
		t.Fatalf("ListTickets() = %+v, %v", tickets, err)
	}
	for _, input := range []TicketListInput{
		{ProjectKey: "APP", Status: "next"},
		{ProjectKey: "APP", Type: "feature"},
		{ProjectKey: "APP", Priority: "urgent"},
	} {
		if _, err := service.ListTickets(ctx, input); err == nil {
			t.Fatalf("ListTickets accepted invalid filter %+v", input)
		}
	}
}

func TestUpdateTicketPartialPatchAndRevision(t *testing.T) {
	service := testService(t)
	ctx := context.Background()
	createProject(t, service, "APP")
	ticket, err := service.CreateTicket(ctx, TicketCreateInput{ProjectKey: "APP", EpicSlug: "misc", Title: "Original", Description: "Keep me"})
	if err != nil {
		t.Fatal(err)
	}
	title := " Updated title "
	flagged := true
	updated, err := service.UpdateTicket(ctx, TicketUpdateInput{ProjectKey: "APP", Key: " app-1 ", Title: &title, Flagged: &flagged, Revision: &ticket.Revision})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Title != "Updated title" || updated.Description != "Keep me" || !updated.Flagged || updated.Revision != 2 {
		t.Fatalf("UpdateTicket() = %+v", updated)
	}
	if _, err := service.UpdateTicket(ctx, TicketUpdateInput{ProjectKey: "APP", Key: ticket.Key}); err == nil {
		t.Fatal("UpdateTicket accepted an empty patch")
	}
	empty := "  "
	if _, err := service.UpdateTicket(ctx, TicketUpdateInput{ProjectKey: "APP", Key: ticket.Key, Title: &empty}); err == nil {
		t.Fatal("UpdateTicket accepted an empty title")
	}
	badType := domain.TicketType(" FEATURE ")
	if _, err := service.UpdateTicket(ctx, TicketUpdateInput{ProjectKey: "APP", Key: ticket.Key, Type: &badType}); err == nil {
		t.Fatal("UpdateTicket accepted an invalid type")
	}
	zero := int64(0)
	if _, err := service.UpdateTicket(ctx, TicketUpdateInput{ProjectKey: "APP", Key: ticket.Key, Flagged: &flagged, Revision: &zero}); err == nil {
		t.Fatal("UpdateTicket accepted revision zero")
	}
	staleTitle := "Stale"
	if _, err := service.UpdateTicket(ctx, TicketUpdateInput{ProjectKey: "APP", Key: ticket.Key, Title: &staleTitle, Revision: &ticket.Revision}); !errors.Is(err, sqlite.ErrConflict) {
		t.Fatalf("stale revision error = %v, want ErrConflict", err)
	}
}

func TestTicketEvolutionParentNotesCancellationAndEpicMove(t *testing.T) {
	service := testService(t)
	ctx := context.Background()
	createProject(t, service, "APP")
	if _, err := service.CreateEpic(ctx, "APP", "First", "", ""); err != nil {
		t.Fatal(err)
	}
	second, err := service.CreateEpic(ctx, "APP", "Second", "", "")
	if err != nil {
		t.Fatal(err)
	}
	parent, err := service.CreateTicket(ctx, TicketCreateInput{ProjectKey: "APP", EpicSlug: "first", Title: "Broad work"})
	if err != nil {
		t.Fatal(err)
	}
	child, err := service.CreateTicket(ctx, TicketCreateInput{ProjectKey: "APP", EpicSlug: "first", ParentKey: parent.Key, Title: "Split work"})
	if err != nil {
		t.Fatal(err)
	}
	if child.ParentKey == nil || *child.ParentKey != parent.Key {
		t.Fatalf("child = %+v", child)
	}
	children, err := service.ListTickets(ctx, TicketListInput{ProjectKey: "APP", ParentKey: parent.Key})
	if err != nil || len(children) != 1 || children[0].Key != child.Key {
		t.Fatalf("children = %+v, %v", children, err)
	}

	actor := "agent-a"
	if _, err := service.AddTicketNote(ctx, "APP", child.Key, "Observed behavior", &actor); err != nil {
		t.Fatal(err)
	}
	cancelled := domain.StatusCancelled
	reason := "No longer useful"
	epic := second.Slug
	updated, err := service.UpdateTicket(ctx, TicketUpdateInput{ProjectKey: "APP", Key: child.Key, EpicSlug: &epic, Status: &cancelled, Reason: &reason, Revision: &child.Revision})
	if err != nil {
		t.Fatal(err)
	}
	if updated.EpicID != second.ID || updated.CancellationReason == nil || *updated.CancellationReason != reason {
		t.Fatalf("updated = %+v", updated)
	}
	notes, err := service.ListTicketNotes(ctx, "APP", child.Key)
	if err != nil || len(notes) != 2 || notes[1].Kind != domain.NoteKindCancellation {
		t.Fatalf("notes = %+v, %v", notes, err)
	}

	if _, err := service.UpdateTicket(ctx, TicketUpdateInput{ProjectKey: "APP", Key: parent.Key, Status: &cancelled, Revision: &parent.Revision}); err == nil {
		t.Fatal("cancellation without reason succeeded")
	}
	backlog := domain.StatusBacklog
	reopened, err := service.UpdateTicket(ctx, TicketUpdateInput{ProjectKey: "APP", Key: child.Key, Status: &backlog, Revision: &updated.Revision})
	if err != nil || reopened.CancellationReason != nil {
		t.Fatalf("reopened = %+v, %v", reopened, err)
	}
	if _, err := service.CreateTicket(ctx, TicketCreateInput{ProjectKey: "APP", EpicSlug: "misc", Title: "Old type", Type: "scope"}); err == nil {
		t.Fatal("scope ticket creation succeeded")
	}
}

func testService(t *testing.T) *Service {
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
	return New(store)
}

func createProject(t *testing.T, service *Service, key string) domain.Project {
	t.Helper()
	project, err := service.CreateProject(context.Background(), key, key+" Project")
	if err != nil {
		t.Fatal(err)
	}
	return project
}

func TestCreateTicketRequiresOpenEpic(t *testing.T) {
	service := testService(t)
	ctx := context.Background()
	createProject(t, service, "APP")
	if _, err := service.CreateEpic(ctx, "APP", "Feature", "", ""); err != nil {
		t.Fatal(err)
	}
	for _, slug := range []string{"", "  "} {
		_, err := service.CreateTicket(ctx, TicketCreateInput{ProjectKey: "APP", EpicSlug: slug, Title: "No epic"})
		if !errors.Is(err, ErrEpicRequired) || !strings.Contains(err.Error(), "feature, misc") {
			t.Fatalf("missing epic error = %v", err)
		}
	}
	done := domain.EpicStatusDone
	if _, err := service.UpdateEpic(ctx, EpicUpdateInput{ProjectKey: "APP", Slug: "feature", Status: &done}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CreateTicket(ctx, TicketCreateInput{ProjectKey: "APP", EpicSlug: "feature", Title: "Late"}); !errors.Is(err, sqlite.ErrEpicDone) {
		t.Fatalf("create in done epic error = %v", err)
	}
	// A done epic is not offered in the hint.
	_, err := service.CreateTicket(ctx, TicketCreateInput{ProjectKey: "APP", Title: "No epic"})
	if err == nil || strings.Contains(err.Error(), "feature") {
		t.Fatalf("hint lists a done epic: %v", err)
	}
}

func TestUpdateTicketEpicRules(t *testing.T) {
	service := testService(t)
	ctx := context.Background()
	createProject(t, service, "APP")
	if _, err := service.CreateEpic(ctx, "APP", "Feature", "", ""); err != nil {
		t.Fatal(err)
	}
	ticket, err := service.CreateTicket(ctx, TicketCreateInput{ProjectKey: "APP", EpicSlug: "misc", Title: "Move me"})
	if err != nil {
		t.Fatal(err)
	}
	feature := "feature"
	if _, err := service.UpdateTicket(ctx, TicketUpdateInput{ProjectKey: "APP", Key: ticket.Key, EpicSlug: &feature}); err == nil {
		t.Fatal("epic move without revision succeeded")
	}
	empty := " "
	if _, err := service.UpdateTicket(ctx, TicketUpdateInput{ProjectKey: "APP", Key: ticket.Key, EpicSlug: &empty, Revision: &ticket.Revision}); !errors.Is(err, ErrEpicRequired) {
		t.Fatalf("clearing the epic error = %v", err)
	}
	moved, err := service.UpdateTicket(ctx, TicketUpdateInput{ProjectKey: "APP", Key: ticket.Key, EpicSlug: &feature, Revision: &ticket.Revision})
	if err != nil {
		t.Fatal(err)
	}
	epic, _ := service.GetEpic(ctx, "APP", "feature")
	if moved.EpicID != epic.ID || epic.Progress.Total != 1 || epic.Progress.Open != 1 {
		t.Fatalf("moved = %+v, epic = %+v", moved, epic)
	}
	missing := "nope"
	if _, err := service.UpdateTicket(ctx, TicketUpdateInput{ProjectKey: "APP", Key: ticket.Key, EpicSlug: &missing, Revision: &moved.Revision}); !errors.Is(err, sqlite.ErrNotFound) {
		t.Fatalf("unknown epic error = %v", err)
	}
}

func TestEpicLifecycleAndMiscProtections(t *testing.T) {
	service := testService(t)
	ctx := context.Background()
	createProject(t, service, "APP")

	for _, name := range []string{"Misc", "misc"} {
		if _, err := service.CreateEpic(ctx, "APP", name, "", ""); !errors.Is(err, sqlite.ErrEpicReserved) {
			t.Fatalf("create %q error = %v", name, err)
		}
	}
	if err := service.DeleteEpic(ctx, "APP", "misc"); !errors.Is(err, sqlite.ErrEpicReserved) {
		t.Fatalf("delete misc error = %v", err)
	}
	newName := "Renamed"
	if _, err := service.UpdateEpic(ctx, EpicUpdateInput{ProjectKey: "APP", Slug: "misc", Name: &newName}); !errors.Is(err, sqlite.ErrEpicReserved) {
		t.Fatalf("rename misc error = %v", err)
	}
	done := domain.EpicStatusDone
	if _, err := service.UpdateEpic(ctx, EpicUpdateInput{ProjectKey: "APP", Slug: "misc", Status: &done}); !errors.Is(err, sqlite.ErrEpicReserved) {
		t.Fatalf("done misc error = %v", err)
	}
	desc := "Small stuff"
	if got, err := service.UpdateEpic(ctx, EpicUpdateInput{ProjectKey: "APP", Slug: "misc", Description: &desc}); err != nil || got.Description != desc {
		t.Fatalf("misc description = %+v, %v", got, err)
	}

	if _, err := service.CreateEpic(ctx, "APP", "Feature", "", "Goal"); err != nil {
		t.Fatal(err)
	}
	ticket, err := service.CreateTicket(ctx, TicketCreateInput{ProjectKey: "APP", EpicSlug: "feature", Title: "Work"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.UpdateEpic(ctx, EpicUpdateInput{ProjectKey: "APP", Slug: "feature", Status: &done}); !errors.Is(err, sqlite.ErrEpicOpenTickets) || !strings.Contains(err.Error(), "1 open ticket") {
		t.Fatalf("done with open ticket error = %v", err)
	}
	if err := service.DeleteEpic(ctx, "APP", "feature"); !errors.Is(err, sqlite.ErrEpicHasTickets) {
		t.Fatalf("delete non-empty epic error = %v", err)
	}
	finished := domain.StatusDone
	if _, err := service.UpdateTicket(ctx, TicketUpdateInput{ProjectKey: "APP", Key: ticket.Key, Status: &finished}); err != nil {
		t.Fatal(err)
	}
	got, err := service.UpdateEpic(ctx, EpicUpdateInput{ProjectKey: "APP", Slug: "feature", Status: &done})
	if err != nil || got.Status != domain.EpicStatusDone || got.Progress != (domain.EpicProgress{Total: 1, Done: 1}) {
		t.Fatalf("mark done = %+v, %v", got, err)
	}
	open := domain.EpicStatus(" OPEN ")
	if got, err = service.UpdateEpic(ctx, EpicUpdateInput{ProjectKey: "APP", Slug: "feature", Status: &open}); err != nil || got.Status != domain.EpicStatusOpen {
		t.Fatalf("reopen = %+v, %v", got, err)
	}
	if _, err := service.UpdateEpic(ctx, EpicUpdateInput{ProjectKey: "APP", Slug: "feature"}); err == nil {
		t.Fatal("empty epic update succeeded")
	}
	bad := domain.EpicStatus("closed")
	if _, err := service.UpdateEpic(ctx, EpicUpdateInput{ProjectKey: "APP", Slug: "feature", Status: &bad}); err == nil {
		t.Fatal("invalid epic status accepted")
	}
	list, err := service.ListEpics(ctx, "APP")
	if err != nil || len(list) != 2 || list[0].Slug != "feature" || list[0].Progress.Done != 1 {
		t.Fatalf("ListEpics = %+v, %v", list, err)
	}
}
