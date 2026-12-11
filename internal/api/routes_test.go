package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/somare/karya/internal/domain"
	"github.com/somare/karya/internal/service"
)

// send makes a same-origin JSON write; headers override it, "" removes one.
func send(t *testing.T, h http.Handler, method, target, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Host = "karya.example"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	for k, v := range headers {
		if v == "" {
			req.Header.Del(k)
		} else {
			req.Header.Set(k, v)
		}
	}
	recorder := httptest.NewRecorder()
	h.ServeHTTP(recorder, req)
	return recorder
}

func decodeStatus[T any](t *testing.T, recorder *httptest.ResponseRecorder, status int) T {
	t.Helper()
	if recorder.Code != status {
		t.Fatalf("status = %d, want %d: %s", recorder.Code, status, recorder.Body.String())
	}
	var value T
	if err := json.NewDecoder(recorder.Body).Decode(&value); err != nil {
		t.Fatal(err)
	}
	return value
}

type apiError struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type writeCase struct {
	name, target, body string
	status             int
	message            string // substring of the error message
}

func runRejects(t *testing.T, h http.Handler, method string, cases []writeCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := decodeStatus[apiError](t, send(t, h, method, tc.target, tc.body, nil), tc.status)
			if !strings.Contains(got.Error.Message, tc.message) {
				t.Fatalf("message = %q, want it to contain %q", got.Error.Message, tc.message)
			}
		})
	}
}

// seed creates project APP with epic api and ticket APP-1, and project OTHER
// with ticket OTHER-1.
func seed(t *testing.T) (*Handler, *service.Service) {
	t.Helper()
	h, svc := testHandler(t)
	ctx := context.Background()
	for _, key := range []string{"APP", "OTHER"} {
		if _, err := svc.CreateProject(ctx, key, key); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.CreateTicket(ctx, service.TicketCreateInput{ProjectKey: key, EpicSlug: "misc", Title: "First"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.CreateEpic(ctx, "APP", "API", "", ""); err != nil {
		t.Fatal(err)
	}
	return h, svc
}

func TestCreateProject(t *testing.T) {
	h, svc := seed(t)
	project := decodeStatus[domain.Project](t, send(t, h, http.MethodPost, "/api/v1/projects", `{"key":" web2 ","name":"  Web   two "}`, nil), http.StatusCreated)
	if project.Key != "WEB2" || project.Name != "Web two" || project.ID == 0 {
		t.Fatalf("project = %+v", project)
	}
	if got, err := svc.GetProject(context.Background(), "WEB2"); err != nil || got != project {
		t.Fatalf("stored = %+v, %v", got, err)
	}
	runRejects(t, h, http.MethodPost, []writeCase{
		{"duplicate", "/api/v1/projects", `{"key":"APP","name":"Again"}`, http.StatusConflict, "already exists"},
		{"no key", "/api/v1/projects", `{"name":"x"}`, http.StatusBadRequest, "key is required"},
		{"bad key", "/api/v1/projects", `{"key":"a-b","name":"x"}`, http.StatusBadRequest, "project key"},
		{"no name", "/api/v1/projects", `{"key":"NEW","name":"  "}`, http.StatusBadRequest, "name is required"},
		{"unknown field", "/api/v1/projects", `{"key":"NEW","name":"x","id":4}`, http.StatusBadRequest, "unknown field"},
		{"wrong type", "/api/v1/projects", `{"key":1,"name":"x"}`, http.StatusBadRequest, "invalid JSON body"},
		{"empty body", "/api/v1/projects", ``, http.StatusBadRequest, "invalid JSON body"},
		{"trailing data", "/api/v1/projects", `{"key":"NEW","name":"x"}]`, http.StatusBadRequest, "single JSON object"},
		{"too large", "/api/v1/projects", `{"key":"NEW","name":"` + strings.Repeat("x", maxWriteBody) + `"}`, http.StatusRequestEntityTooLarge, "at most"},
	})
	if projects, _ := svc.ListProjects(context.Background()); len(projects) != 3 {
		t.Fatalf("projects = %+v", projects)
	}
}

func TestCreateEpic(t *testing.T) {
	h, svc := seed(t)
	epic := decodeStatus[domain.Epic](t, send(t, h, http.MethodPost, "/api/v1/projects/APP/epics", `{"name":"Sync Engine"}`, nil), http.StatusCreated)
	if epic.Slug != "sync-engine" || epic.Name != "Sync Engine" {
		t.Fatalf("epic = %+v", epic)
	}
	epic = decodeStatus[domain.Epic](t, send(t, h, http.MethodPost, "/api/v1/projects/APP/epics", `{"name":"Web UI","slug":"Front End"}`, nil), http.StatusCreated)
	if epic.Slug != "front-end" {
		t.Fatalf("epic = %+v", epic)
	}
	runRejects(t, h, http.MethodPost, []writeCase{
		{"duplicate", "/api/v1/projects/APP/epics", `{"name":"api"}`, http.StatusConflict, "already exists"},
		{"no name", "/api/v1/projects/APP/epics", `{"slug":"x"}`, http.StatusBadRequest, "name is required"},
		{"unsluggable name", "/api/v1/projects/APP/epics", `{"name":"!!!"}`, http.StatusBadRequest, "slug"},
		{"unsluggable slug", "/api/v1/projects/APP/epics", `{"name":"ok","slug":"!!!"}`, http.StatusBadRequest, "slug"},
		{"bad project key", "/api/v1/projects/a-b/epics", `{"name":"x"}`, http.StatusBadRequest, "project key"},
		{"unknown project", "/api/v1/projects/NOPE/epics", `{"name":"x"}`, http.StatusNotFound, "not found"},
		{"unknown field", "/api/v1/projects/APP/epics", `{"name":"x","project_id":2}`, http.StatusBadRequest, "unknown field"},
		{"misc by name", "/api/v1/projects/APP/epics", `{"name":"Misc"}`, http.StatusConflict, "reserved"},
		{"misc by slug", "/api/v1/projects/APP/epics", `{"name":"Other","slug":"misc"}`, http.StatusConflict, "reserved"},
	})
	if epics, _ := svc.ListEpics(context.Background(), "APP"); len(epics) != 4 {
		t.Fatalf("epics = %+v", epics)
	}
}

func TestCreateEpicDescription(t *testing.T) {
	h, _ := seed(t)
	epic := decodeStatus[domain.Epic](t, send(t, h, http.MethodPost, "/api/v1/projects/APP/epics", `{"name":"Goal","description":"## Done when\nit ships"}`, nil), http.StatusCreated)
	if epic.Description != "## Done when\nit ships" || epic.Status != domain.EpicStatusOpen {
		t.Fatalf("epic = %+v", epic)
	}
}

func TestGetEpic(t *testing.T) {
	h, svc := seed(t)
	ctx := context.Background()
	if _, err := svc.CreateTicket(ctx, service.TicketCreateInput{ProjectKey: "APP", EpicSlug: "api", Title: "In api"}); err != nil {
		t.Fatal(err)
	}
	epic := decodeStatus[domain.Epic](t, send(t, h, http.MethodGet, "/api/v1/projects/APP/epics/api", ``, nil), http.StatusOK)
	if epic.Slug != "api" || epic.Progress.Total != 1 || epic.Progress.Open != 1 {
		t.Fatalf("epic = %+v", epic)
	}
	for _, tc := range []struct {
		name, target string
		status       int
	}{
		{"unknown epic", "/api/v1/projects/APP/epics/nope", http.StatusNotFound},
		{"unknown project", "/api/v1/projects/NOPE/epics/api", http.StatusNotFound},
		{"bad project key", "/api/v1/projects/a-b/epics/api", http.StatusBadRequest},
		{"unsluggable epic", "/api/v1/projects/APP/epics/!!", http.StatusBadRequest},
		{"too deep", "/api/v1/projects/APP/epics/api/x", http.StatusNotFound},
		{"not epics", "/api/v1/projects/APP/areas/api", http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := send(t, h, http.MethodGet, tc.target, ``, nil); got.Code != tc.status {
				t.Fatalf("status = %d, want %d: %s", got.Code, tc.status, got.Body.String())
			}
		})
	}
}

func TestListAllEpics(t *testing.T) {
	h, svc := seed(t)
	ctx := context.Background()
	done := domain.EpicStatusDone
	if _, err := svc.CreateEpic(ctx, "OTHER", "Old", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateEpic(ctx, service.EpicUpdateInput{ProjectKey: "OTHER", Slug: "old", Status: &done}); err != nil {
		t.Fatal(err)
	}
	all := decodeStatus[[]projectEpic](t, send(t, h, http.MethodGet, "/api/v1/epics", ``, nil), http.StatusOK)
	// APP has misc and api, OTHER has misc and old.
	if len(all) != 4 {
		t.Fatalf("epics = %+v", all)
	}
	open := decodeStatus[[]projectEpic](t, send(t, h, http.MethodGet, "/api/v1/epics?status=open", ``, nil), http.StatusOK)
	if len(open) != 3 {
		t.Fatalf("open epics = %+v", open)
	}
	for _, e := range open {
		if e.ProjectKey == "" || e.Status != domain.EpicStatusOpen {
			t.Fatalf("epic = %+v", e)
		}
	}
	if got := send(t, h, http.MethodGet, "/api/v1/epics?status=bogus", ``, nil); got.Code != http.StatusBadRequest {
		t.Fatalf("bad status = %d", got.Code)
	}
}

func TestPatchEpic(t *testing.T) {
	h, svc := seed(t)
	ctx := context.Background()
	const target = "/api/v1/projects/APP/epics/api"
	epic := decodeStatus[domain.Epic](t, send(t, h, http.MethodPatch, target, `{"name":" Public  API ","description":"Goal"}`, nil), http.StatusOK)
	if epic.Name != "Public API" || epic.Description != "Goal" || epic.Slug != "api" || epic.Status != domain.EpicStatusOpen {
		t.Fatalf("epic = %+v", epic)
	}
	// Only the fields passed change; an empty description is a real value.
	epic = decodeStatus[domain.Epic](t, send(t, h, http.MethodPatch, target, `{"description":""}`, nil), http.StatusOK)
	if epic.Name != "Public API" || epic.Description != "" {
		t.Fatalf("epic = %+v", epic)
	}
	// Open tickets keep an epic from being marked done, and the message says how many.
	ticket, err := svc.CreateTicket(ctx, service.TicketCreateInput{ProjectKey: "APP", EpicSlug: "api", Title: "Open"})
	if err != nil {
		t.Fatal(err)
	}
	got := decodeStatus[apiError](t, send(t, h, http.MethodPatch, target, `{"status":"done"}`, nil), http.StatusConflict)
	if got.Error.Code != "conflict" || !strings.Contains(got.Error.Message, "1 open ticket") {
		t.Fatalf("error = %+v", got)
	}
	revision := ticket.Revision
	cancelled := domain.StatusCancelled
	reason := "no"
	if _, err := svc.UpdateTicket(ctx, service.TicketUpdateInput{ProjectKey: "APP", Key: ticket.Key, Revision: &revision, Status: &cancelled, Reason: &reason}); err != nil {
		t.Fatal(err)
	}
	epic = decodeStatus[domain.Epic](t, send(t, h, http.MethodPatch, target, `{"status":" Done "}`, nil), http.StatusOK)
	if epic.Status != domain.EpicStatusDone {
		t.Fatalf("epic = %+v", epic)
	}
	// A done epic takes no new tickets, until it is reopened.
	runRejects(t, h, http.MethodPost, []writeCase{
		{"create in done epic", "/api/v1/tickets?project=APP", `{"title":"x","epic":"api"}`, http.StatusConflict, "is done"},
	})
	epic = decodeStatus[domain.Epic](t, send(t, h, http.MethodPatch, target, `{"status":"open"}`, nil), http.StatusOK)
	if epic.Status != domain.EpicStatusOpen {
		t.Fatalf("epic = %+v", epic)
	}
	runRejects(t, h, http.MethodPatch, []writeCase{
		{"misc done", "/api/v1/projects/APP/epics/misc", `{"status":"done"}`, http.StatusConflict, "Misc"},
		{"misc rename", "/api/v1/projects/APP/epics/misc", `{"name":"Other"}`, http.StatusConflict, "Misc"},
		{"nothing to change", target, `{}`, http.StatusBadRequest, "nothing to change"},
		{"null fields only", target, `{"name":null}`, http.StatusBadRequest, "nothing to change"},
		{"blank name", target, `{"name":"  "}`, http.StatusBadRequest, "name is required"},
		{"bad status", target, `{"status":"archived"}`, http.StatusBadRequest, "status"},
		{"empty status", target, `{"status":""}`, http.StatusBadRequest, "status"},
		{"slug is fixed", target, `{"slug":"x"}`, http.StatusBadRequest, "unknown field"},
		{"wrong type", target, `{"description":4}`, http.StatusBadRequest, "invalid JSON body"},
		{"unknown epic", "/api/v1/projects/APP/epics/nope", `{"name":"x"}`, http.StatusNotFound, "epic"},
		{"unknown project", "/api/v1/projects/NOPE/epics/api", `{"name":"x"}`, http.StatusNotFound, "not found"},
		{"bad project key", "/api/v1/projects/a-b/epics/api", `{"name":"x"}`, http.StatusBadRequest, "project key"},
		{"unsluggable epic", "/api/v1/projects/APP/epics/!!", `{"name":"x"}`, http.StatusBadRequest, "epic"},
	})
	// Misc's description can be edited.
	misc := decodeStatus[domain.Epic](t, send(t, h, http.MethodPatch, "/api/v1/projects/APP/epics/misc", `{"description":"Odds and ends","name":"Misc"}`, nil), http.StatusOK)
	if misc.Description != "Odds and ends" {
		t.Fatalf("misc = %+v", misc)
	}
}

func TestCreateTicket(t *testing.T) {
	h, svc := seed(t)
	ticket := decodeStatus[domain.Ticket](t, send(t, h, http.MethodPost, "/api/v1/tickets?project=APP", `{"title":"Plain","epic":"misc"}`, nil), http.StatusCreated)
	if ticket.Key != "APP-2" || ticket.Status != domain.StatusBacklog || ticket.Type != domain.TicketTypeTask || ticket.Priority != domain.PriorityMedium || ticket.Revision != 1 || ticket.EpicID == 0 || ticket.ParentKey != nil {
		t.Fatalf("ticket = %+v", ticket)
	}
	ticket = decodeStatus[domain.Ticket](t, send(t, h, http.MethodPost, "/api/v1/tickets?project=APP",
		`{"title":" Full  one ","description":"## Body\n","epic":"api","type":"bug","priority":"high","parent":"app-1"}`, nil), http.StatusCreated)
	if ticket.Title != "Full one" || ticket.Description != "## Body\n" || ticket.EpicID == 0 || ticket.Type != domain.TicketTypeBug || ticket.Priority != domain.PriorityHigh || ticket.ParentKey == nil || *ticket.ParentKey != "APP-1" {
		t.Fatalf("ticket = %+v", ticket)
	}
	const target = "/api/v1/tickets?project=APP"
	if _, err := svc.CreateEpic(context.Background(), "APP", "Finished", "", ""); err != nil {
		t.Fatal(err)
	}
	finished := domain.EpicStatusDone
	if _, err := svc.UpdateEpic(context.Background(), service.EpicUpdateInput{ProjectKey: "APP", Slug: "finished", Status: &finished}); err != nil {
		t.Fatal(err)
	}
	runRejects(t, h, http.MethodPost, []writeCase{
		{"no project", "/api/v1/tickets", `{"title":"x","epic":"misc"}`, http.StatusBadRequest, "project is required"},
		{"unknown project", "/api/v1/tickets?project=NOPE", `{"title":"x","epic":"misc"}`, http.StatusNotFound, "not found"},
		{"no title", target, `{"description":"x","epic":"misc"}`, http.StatusBadRequest, "title is required"},
		{"bad type", target, `{"title":"x","epic":"misc","type":"scope"}`, http.StatusBadRequest, "type"},
		{"bad priority", target, `{"title":"x","epic":"misc","priority":"urgent"}`, http.StatusBadRequest, "priority"},
		{"missing epic", target, `{"title":"x"}`, http.StatusBadRequest, "epic is required: pass one of the open epics: api, misc"},
		{"blank epic", target, `{"title":"x","epic":"  "}`, http.StatusBadRequest, "epic is required"},
		{"unsluggable epic", target, `{"title":"x","epic":"!!"}`, http.StatusBadRequest, "epic"},
		{"unknown epic", target, `{"title":"x","epic":"nope"}`, http.StatusNotFound, "epic"},
		{"done epic", target, `{"title":"x","epic":"finished"}`, http.StatusConflict, "is done"},
		{"bad parent", target, `{"title":"x","epic":"misc","parent":"nope"}`, http.StatusBadRequest, "parent"},
		{"unknown parent", target, `{"title":"x","epic":"misc","parent":"APP-99"}`, http.StatusNotFound, "parent"},
		{"parent in another project", target, `{"title":"x","epic":"misc","parent":"OTHER-1"}`, http.StatusNotFound, "parent"},
		{"status not settable", target, `{"title":"x","epic":"misc","status":"done"}`, http.StatusBadRequest, "unknown field"},
	})
	if tickets, _ := svc.ListTickets(context.Background(), service.TicketListInput{ProjectKey: "APP"}); len(tickets) != 3 {
		t.Fatalf("tickets = %d", len(tickets))
	}
}

func TestPatchTicketFields(t *testing.T) {
	h, svc := seed(t)
	const target = "/api/v1/tickets/APP-1?project=APP"
	ticket := decodeStatus[domain.Ticket](t, send(t, h, http.MethodPatch, target,
		`{"revision":1,"title":" New  title ","description":"Text","epic":"api","type":"spike","priority":"low","flagged":true}`, nil), http.StatusOK)
	if ticket.Title != "New title" || ticket.Description != "Text" || ticket.EpicID == 0 || ticket.Type != domain.TicketTypeSpike || ticket.Priority != domain.PriorityLow || !ticket.Flagged || ticket.Status != domain.StatusBacklog || ticket.Revision != 2 {
		t.Fatalf("ticket = %+v", ticket)
	}
	// Only the fields passed change; empty strings and false are real values.
	ticket = decodeStatus[domain.Ticket](t, send(t, h, http.MethodPatch, target, `{"revision":2,"epic":"misc","description":"","flagged":false}`, nil), http.StatusOK)
	if ticket.EpicID == 0 || ticket.Description != "" || ticket.Flagged || ticket.Title != "New title" || ticket.Type != domain.TicketTypeSpike || ticket.Revision != 3 {
		t.Fatalf("ticket = %+v", ticket)
	}
	// Editing a cancelled ticket keeps its reason.
	decodeStatus[domain.Ticket](t, send(t, h, http.MethodPatch, target, `{"revision":3,"status":"cancelled","reason":"No"}`, nil), http.StatusOK)
	ticket = decodeStatus[domain.Ticket](t, send(t, h, http.MethodPatch, target, `{"revision":4,"title":"Still cancelled"}`, nil), http.StatusOK)
	if ticket.Status != domain.StatusCancelled || ticket.CancellationReason == nil || *ticket.CancellationReason != "No" {
		t.Fatalf("ticket = %+v", ticket)
	}
	if _, err := svc.CreateEpic(context.Background(), "APP", "Finished", "", ""); err != nil {
		t.Fatal(err)
	}
	finished := domain.EpicStatusDone
	if _, err := svc.UpdateEpic(context.Background(), service.EpicUpdateInput{ProjectKey: "APP", Slug: "finished", Status: &finished}); err != nil {
		t.Fatal(err)
	}
	runRejects(t, h, http.MethodPatch, []writeCase{
		{"stale revision", target, `{"revision":1,"title":"Overwrite"}`, http.StatusConflict, "changed since"},
		{"stale revision, epic", target, `{"revision":1,"epic":"api"}`, http.StatusConflict, "changed since"},
		{"no revision", target, `{"title":"x"}`, http.StatusBadRequest, "revision is required"},
		{"zero revision", target, `{"revision":0,"title":"x"}`, http.StatusBadRequest, "revision is required"},
		{"nothing to change", target, `{"revision":5}`, http.StatusBadRequest, "nothing to change"},
		{"null fields only", target, `{"revision":5,"title":null}`, http.StatusBadRequest, "nothing to change"},
		{"blank title", target, `{"revision":5,"title":"   "}`, http.StatusBadRequest, "title is required"},
		{"bad type", target, `{"revision":5,"type":""}`, http.StatusBadRequest, "type"},
		{"bad priority", target, `{"revision":5,"priority":"urgent"}`, http.StatusBadRequest, "priority"},
		{"bad flagged", target, `{"revision":5,"flagged":"yes"}`, http.StatusBadRequest, "invalid JSON body"},
		{"blank epic", target, `{"revision":5,"epic":""}`, http.StatusBadRequest, "epic must not be empty"},
		{"unsluggable epic", target, `{"revision":5,"epic":"!!"}`, http.StatusBadRequest, "epic"},
		{"unknown epic", target, `{"revision":5,"epic":"nope"}`, http.StatusNotFound, "epic"},
		{"done epic", target, `{"revision":5,"epic":"finished"}`, http.StatusConflict, "is done"},
		{"reason alone", target, `{"revision":5,"reason":"x"}`, http.StatusBadRequest, "only accepted when cancelling"},
		{"reason with title", target, `{"revision":5,"title":"x","reason":"x"}`, http.StatusBadRequest, "only accepted when cancelling"},
		{"parent is fixed", target, `{"revision":5,"parent":"APP-2"}`, http.StatusBadRequest, "unknown field"},
		{"unknown ticket", "/api/v1/tickets/APP-9?project=APP", `{"revision":1,"title":"x"}`, http.StatusNotFound, "ticket"},
		{"ticket of another project", "/api/v1/tickets/OTHER-1?project=APP", `{"revision":1,"title":"x"}`, http.StatusNotFound, "ticket"},
		{"bad key", "/api/v1/tickets/nope?project=APP", `{"revision":1,"title":"x"}`, http.StatusBadRequest, "ticket key"},
	})
	if got, _ := svc.GetTicket(context.Background(), "APP", "APP-1"); got.Title != "Still cancelled" || got.Revision != 5 {
		t.Fatalf("rejected requests changed the ticket: %+v", got)
	}
}

func TestAddNote(t *testing.T) {
	h, svc := seed(t)
	const target = "/api/v1/tickets/APP-1/notes?project=APP"
	note := decodeStatus[domain.TicketNote](t, send(t, h, http.MethodPost, target, `{"body":"First\nnote"}`, nil), http.StatusCreated)
	if note.Body != "First\nnote" || note.Actor == nil || *note.Actor != "web" || note.Kind != domain.NoteKindNote {
		t.Fatalf("note = %+v", note)
	}
	note = decodeStatus[domain.TicketNote](t, send(t, h, http.MethodPost, target, `{"body":"Second","actor":" phone "}`, nil), http.StatusCreated)
	if note.Actor == nil || *note.Actor != "phone" {
		t.Fatalf("note = %+v", note)
	}
	runRejects(t, h, http.MethodPost, []writeCase{
		{"no body", target, `{}`, http.StatusBadRequest, "body is required"},
		{"blank body", target, `{"body":" \n "}`, http.StatusBadRequest, "body is required"},
		{"kind is fixed", target, `{"body":"x","kind":"cancellation"}`, http.StatusBadRequest, "unknown field"},
		{"unknown ticket", "/api/v1/tickets/APP-9/notes?project=APP", `{"body":"x"}`, http.StatusNotFound, "ticket"},
		{"ticket of another project", "/api/v1/tickets/OTHER-1/notes?project=APP", `{"body":"x"}`, http.StatusNotFound, "ticket"},
		{"no project", "/api/v1/tickets/APP-1/notes", `{"body":"x"}`, http.StatusBadRequest, "project is required"},
	})
	ctx := context.Background()
	if notes, _ := svc.ListTicketNotes(ctx, "APP", "APP-1"); len(notes) != 2 {
		t.Fatalf("notes = %+v", notes)
	}
	// Notes don't move the ticket revision.
	if got, _ := svc.GetTicket(ctx, "APP", "APP-1"); got.Revision != 1 {
		t.Fatalf("revision = %d", got.Revision)
	}
}

var writeRoutes = []struct{ method, target, body string }{
	{http.MethodPost, "/api/v1/projects", `{"key":"NEW","name":"New"}`},
	{http.MethodPost, "/api/v1/projects/APP/epics", `{"name":"New"}`},
	{http.MethodPatch, "/api/v1/projects/APP", `{"status_note":"New"}`},
	{http.MethodPatch, "/api/v1/projects/APP/epics/api", `{"description":"New"}`},
	{http.MethodPost, "/api/v1/tickets?project=APP", `{"title":"New","epic":"misc"}`},
	{http.MethodPatch, "/api/v1/tickets/APP-1?project=APP", `{"revision":1,"title":"New"}`},
	{http.MethodPost, "/api/v1/tickets/APP-1/notes?project=APP", `{"body":"New"}`},
}

// Every write route sits behind the same guard.
func TestWriteGuard(t *testing.T) {
	h, svc := seed(t)
	guards := []struct {
		name    string
		headers map[string]string
		status  int
	}{
		{"cross-site", map[string]string{"Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
		{"same-site", map[string]string{"Sec-Fetch-Site": "same-site"}, http.StatusForbidden},
		{"foreign Origin", map[string]string{"Sec-Fetch-Site": "", "Origin": "https://evil.example"}, http.StatusForbidden},
		{"null Origin", map[string]string{"Sec-Fetch-Site": "", "Origin": "null"}, http.StatusForbidden},
		{"text/plain", map[string]string{"Content-Type": "text/plain"}, http.StatusUnsupportedMediaType},
		{"form", map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, http.StatusUnsupportedMediaType},
		{"no Content-Type", map[string]string{"Content-Type": ""}, http.StatusUnsupportedMediaType},
	}
	for _, route := range writeRoutes {
		for _, guard := range guards {
			t.Run(route.method+" "+route.target+" "+guard.name, func(t *testing.T) {
				recorder := send(t, h, route.method, route.target, route.body, guard.headers)
				if recorder.Code != guard.status {
					t.Fatalf("status = %d, want %d: %s", recorder.Code, guard.status, recorder.Body.String())
				}
			})
		}
	}
	ctx := context.Background()
	projects, _ := svc.ListProjects(ctx)
	epics, _ := svc.ListEpics(ctx, "APP")
	tickets, _ := svc.ListTickets(ctx, service.TicketListInput{ProjectKey: "APP"})
	notes, _ := svc.ListTicketNotes(ctx, "APP", "APP-1")
	if len(projects) != 2 || len(epics) != 2 || len(tickets) != 1 || tickets[0].Revision != 1 || len(notes) != 0 {
		t.Fatalf("rejected requests wrote: %v %v %v %v", projects, epics, tickets, notes)
	}
	// The same requests pass from the page itself, by Fetch Metadata or by Origin.
	for i, route := range writeRoutes {
		headers := map[string]string{"Content-Type": "application/json; charset=utf-8"}
		if i%2 == 0 {
			headers["Sec-Fetch-Site"], headers["Origin"] = "", "https://karya.example"
		}
		if recorder := send(t, h, route.method, route.target, route.body, headers); recorder.Code >= 300 {
			t.Fatalf("%s %s = %d %s", route.method, route.target, recorder.Code, recorder.Body.String())
		}
	}
}

func TestMethodsNotAllowed(t *testing.T) {
	h, svc := seed(t)
	allowed := map[string]string{
		"/api/v1/projects":                              "GET, HEAD, POST",
		"/api/v1/projects/APP":                          "GET, HEAD, PATCH",
		"/api/v1/projects/APP/epics":                    "GET, HEAD, POST",
		"/api/v1/projects/APP/epics/api":                "GET, HEAD, PATCH",
		"/api/v1/epics":                                 "GET, HEAD",
		"/api/v1/tickets?project=APP":                   "GET, HEAD, POST",
		"/api/v1/tickets/APP-1?project=APP":             "GET, HEAD, PATCH",
		"/api/v1/tickets/APP-1/notes?project=APP":       "GET, HEAD, POST",
		"/api/v1/tickets/APP-1/notes/1?project=APP":     "GET, HEAD",
		"/api/v1/tickets/APP-1/attachments?project=APP": "GET, HEAD, POST",
		"/api/v1/files/x.png":                           "GET, HEAD, DELETE",
		"/api/v1/nope":                                  "GET, HEAD",
		"/api/v1":                                       "GET, HEAD",
	}
	for target, allow := range allowed {
		for _, method := range []string{http.MethodPost, http.MethodPatch, http.MethodPut, http.MethodDelete, http.MethodOptions} {
			if strings.HasSuffix(allow, ", "+method) {
				continue
			}
			recorder := send(t, h, method, target, `{}`, nil)
			if recorder.Code != http.StatusMethodNotAllowed || recorder.Header().Get("Allow") != allow {
				t.Errorf("%s %s = %d, Allow %q, want 405 %q", method, target, recorder.Code, recorder.Header().Get("Allow"), allow)
			}
		}
	}
	if got, err := svc.GetTicket(context.Background(), "APP", "APP-1"); err != nil || got.Revision != 1 {
		t.Fatalf("ticket = %+v, %v", got, err)
	}
}

// Lists are JSON arrays even when empty, so the UI can always iterate them.
func TestEmptyListsAreArrays(t *testing.T) {
	h, _ := seed(t)
	for _, target := range []string{"/api/v1/tickets?project=APP&epic=api", "/api/v1/tickets/APP-1/notes?project=APP"} {
		recorder := send(t, h, http.MethodGet, target, ``, nil)
		if recorder.Code != http.StatusOK || strings.TrimSpace(recorder.Body.String()) != "[]" {
			t.Fatalf("%s = %d %q", target, recorder.Code, recorder.Body.String())
		}
	}
}

func TestPatchProject(t *testing.T) {
	h, svc := seed(t)
	const target = "/api/v1/projects/APP"
	project := decodeStatus[domain.Project](t, send(t, h, http.MethodPatch, target, `{"status":" Abandoned ","status_note":" No time "}`, nil), http.StatusOK)
	if project.Status != domain.ProjectStatusAbandoned || project.StatusNote != "No time" || project.StatusChangedAt == nil {
		t.Fatalf("project = %+v", project)
	}
	var read domain.Project
	requestJSON(t, h, http.MethodGet, target, http.StatusOK, &read)
	if read.Status != project.Status || read.StatusNote != project.StatusNote || !read.StatusChangedAt.Equal(*project.StatusChangedAt) {
		t.Fatalf("read back %+v, want %+v", read, project)
	}
	runRejects(t, h, http.MethodPatch, []writeCase{
		{"nothing", target, `{}`, http.StatusBadRequest, "nothing to change"},
		{"bad status", target, `{"status":"archived"}`, http.StatusBadRequest, "active, experiment, stable, paused or abandoned"},
		{"empty status", target, `{"status":""}`, http.StatusBadRequest, "invalid project status"},
		{"unknown field", target, `{"name":"x"}`, http.StatusBadRequest, "unknown field"},
		{"unknown project", "/api/v1/projects/NOPE", `{"status":"paused"}`, http.StatusNotFound, ""},
		{"bad key", "/api/v1/projects/a-b", `{"status":"paused"}`, http.StatusBadRequest, "project key"},
	})
	// The project's tickets are untouched, and it still takes new ones.
	if got, err := svc.GetTicket(context.Background(), "APP", "APP-1"); err != nil || got.Status != domain.StatusBacklog || got.Revision != 1 {
		t.Fatalf("ticket = %+v, %v", got, err)
	}
	if recorder := send(t, h, http.MethodPost, "/api/v1/tickets?project=APP", `{"title":"x","epic":"misc"}`, nil); recorder.Code != http.StatusCreated {
		t.Fatalf("create ticket = %d %s", recorder.Code, recorder.Body.String())
	}
}
