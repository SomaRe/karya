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

func patch(t *testing.T, h http.Handler, target, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPatch, target, strings.NewReader(body))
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

func errorCode(t *testing.T, recorder *httptest.ResponseRecorder) string {
	t.Helper()
	var response struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.NewDecoder(recorder.Body).Decode(&response); err != nil {
		t.Fatal(err)
	}
	return response.Error.Code
}

func TestPatchTicketStatus(t *testing.T) {
	h, svc := testHandler(t)
	ctx := context.Background()
	if _, err := svc.CreateProject(ctx, "APP", "Application"); err != nil {
		t.Fatal(err)
	}
	ticket, err := svc.CreateTicket(ctx, service.TicketCreateInput{ProjectKey: "APP", EpicSlug: "misc", Title: "Move me"})
	if err != nil {
		t.Fatal(err)
	}

	recorder := patch(t, h, "/api/v1/tickets/APP-1?project=APP", `{"revision":1,"status":"in-progress"}`, nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status change = %d %s", recorder.Code, recorder.Body.String())
	}
	var updated domain.Ticket
	if err := json.NewDecoder(recorder.Body).Decode(&updated); err != nil {
		t.Fatal(err)
	}
	if updated.Status != domain.StatusInProgress || updated.Revision != ticket.Revision+1 {
		t.Fatalf("updated = %+v", updated)
	}

	// The stale revision now conflicts and changes nothing.
	recorder = patch(t, h, "/api/v1/tickets/APP-1?project=APP", `{"revision":1,"status":"done"}`, nil)
	if recorder.Code != http.StatusConflict || errorCode(t, recorder) != "conflict" {
		t.Fatalf("stale revision = %d", recorder.Code)
	}

	// Cancelling needs a reason; with one, the reason is stored and a cancellation note appended.
	recorder = patch(t, h, "/api/v1/tickets/APP-1?project=APP", `{"revision":2,"status":"cancelled"}`, nil)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("cancel without reason = %d", recorder.Code)
	}
	recorder = patch(t, h, "/api/v1/tickets/APP-1?project=APP", `{"revision":2,"status":"cancelled","reason":"  Not needed  "}`, nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("cancel = %d %s", recorder.Code, recorder.Body.String())
	}
	got, err := svc.GetTicket(ctx, "APP", "APP-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != domain.StatusCancelled || got.CancellationReason == nil || *got.CancellationReason != "Not needed" || got.Revision != 3 {
		t.Fatalf("cancelled ticket = %+v", got)
	}
	notes, err := svc.ListTicketNotes(ctx, "APP", "APP-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || notes[0].Kind != domain.NoteKindCancellation {
		t.Fatalf("notes = %+v", notes)
	}

	// Reopening clears the reason; a reason on a non-cancel status is rejected.
	recorder = patch(t, h, "/api/v1/tickets/APP-1?project=APP", `{"revision":3,"status":"backlog","reason":"x"}`, nil)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("reason without cancel = %d", recorder.Code)
	}
	recorder = patch(t, h, "/api/v1/tickets/APP-1?project=APP", `{"revision":3,"status":"backlog"}`, map[string]string{"Origin": "https://karya.example"})
	if recorder.Code != http.StatusOK {
		t.Fatalf("reopen = %d %s", recorder.Code, recorder.Body.String())
	}
	if got, _ := svc.GetTicket(ctx, "APP", "APP-1"); got.CancellationReason != nil || got.Status != domain.StatusBacklog {
		t.Fatalf("reopened ticket = %+v", got)
	}
}

func TestPatchTicketRejects(t *testing.T) {
	h, svc := testHandler(t)
	ctx := context.Background()
	if _, err := svc.CreateProject(ctx, "APP", "Application"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateTicket(ctx, service.TicketCreateInput{ProjectKey: "APP", EpicSlug: "misc", Title: "Stay put"}); err != nil {
		t.Fatal(err)
	}
	good := `{"revision":1,"status":"done"}`
	cases := []struct {
		name    string
		target  string
		body    string
		headers map[string]string
		status  int
	}{
		{"cross-site fetch", "/api/v1/tickets/APP-1?project=APP", good, map[string]string{"Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
		{"same-site subdomain", "/api/v1/tickets/APP-1?project=APP", good, map[string]string{"Sec-Fetch-Site": "same-site"}, http.StatusForbidden},
		{"foreign Origin", "/api/v1/tickets/APP-1?project=APP", good, map[string]string{"Sec-Fetch-Site": "", "Origin": "https://evil.example"}, http.StatusForbidden},
		{"form content type", "/api/v1/tickets/APP-1?project=APP", good, map[string]string{"Content-Type": "text/plain"}, http.StatusUnsupportedMediaType},
		{"no revision", "/api/v1/tickets/APP-1?project=APP", `{"status":"done"}`, nil, http.StatusBadRequest},
		{"no status", "/api/v1/tickets/APP-1?project=APP", `{"revision":1}`, nil, http.StatusBadRequest},
		{"bad status", "/api/v1/tickets/APP-1?project=APP", `{"revision":1,"status":"shipped"}`, nil, http.StatusBadRequest},
		{"unknown field", "/api/v1/tickets/APP-1?project=APP", `{"revision":1,"status":"done","key":"APP-7"}`, nil, http.StatusBadRequest},
		{"two objects", "/api/v1/tickets/APP-1?project=APP", good + good, nil, http.StatusBadRequest},
		{"no project", "/api/v1/tickets/APP-1", good, nil, http.StatusBadRequest},
		{"unknown ticket", "/api/v1/tickets/APP-9?project=APP", good, nil, http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			recorder := patch(t, h, tc.target, tc.body, tc.headers)
			if recorder.Code != tc.status {
				t.Fatalf("status = %d, want %d: %s", recorder.Code, tc.status, recorder.Body.String())
			}
		})
	}
	// PATCH elsewhere is still not allowed; notes can only be appended.
	for _, target := range []string{"/api/v1/projects/APP", "/api/v1/tickets/APP-1/notes?project=APP", "/api/v1/tickets?project=APP"} {
		recorder := patch(t, h, target, good, nil)
		if recorder.Code != http.StatusMethodNotAllowed {
			t.Fatalf("PATCH %s = %d", target, recorder.Code)
		}
	}
	if got, _ := svc.GetTicket(ctx, "APP", "APP-1"); got.Status != domain.StatusBacklog || got.Revision != 1 {
		t.Fatalf("rejected requests changed the ticket: %+v", got)
	}
}
