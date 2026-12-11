package mcpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/somare/karya/internal/service"
	"github.com/somare/karya/internal/sqlite"
)

const testToken = "test-token-0123456789abcdef0123456789"

type bearerTransport struct{ token string }

func (b bearerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(r)
}

func testServer(t *testing.T) *httptest.Server {
	t.Helper()
	store, err := sqlite.Open(filepath.Join(t.TempDir(), "karya.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	server := httptest.NewServer(Handler(service.New(store), "test", []string{testToken}))
	t.Cleanup(server.Close)
	return server
}

func connect(t *testing.T, url string) *mcp.ClientSession {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "test"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint:   url,
		HTTPClient: &http.Client{Transport: bearerTransport{testToken}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// call runs a tool and decodes its JSON text into out. It returns the error
// text when the tool reported an error.
func call(t *testing.T, session *mcp.ClientSession, name string, args map[string]any, out any) string {
	t.Helper()
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	text := res.Content[0].(*mcp.TextContent).Text
	if res.IsError {
		return text
	}
	if out != nil {
		if err := json.Unmarshal([]byte(text), out); err != nil {
			t.Fatalf("%s: decode %q: %v", name, text, err)
		}
	}
	return ""
}

func TestClientsReceiveTheGuide(t *testing.T) {
	session := connect(t, testServer(t).URL)
	got := session.InitializeResult().Instructions
	if got != instructions {
		t.Fatalf("instructions = %q", got)
	}
	if strings.Contains(strings.ToLower(got), "area") {
		t.Error("guide still mentions areas")
	}
	for _, want := range []string{"list_projects", "update_ticket", "revision", "add_note", "cancelled", "list_epics", "create_epic", "update_epic", "update_project", "abandoned", "misc", "what finished means", "new epic", "done"} {
		if !strings.Contains(got, want) {
			t.Errorf("guide does not mention %q", want)
		}
	}
}

func TestToolsHaveNoDelete(t *testing.T) {
	session := connect(t, testServer(t).URL)
	res, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
		if strings.Contains(tool.Name, "delete") {
			t.Errorf("unexpected destructive tool %q", tool.Name)
		}
	}
	for _, want := range []string{"list_projects", "create_ticket", "get_ticket", "update_ticket", "add_note", "list_epics", "get_epic", "create_epic", "update_epic", "update_project", "get_attachment", "upload_attachment"} {
		if !slices.Contains(names, want) {
			t.Errorf("missing tool %q in %v", want, names)
		}
	}
}

func TestTicketLifecycleAndRevisionConflict(t *testing.T) {
	session := connect(t, testServer(t).URL)

	if msg := call(t, session, "create_project", map[string]any{"key": "app", "name": "App"}, nil); msg != "" {
		t.Fatal(msg)
	}
	if msg := call(t, session, "create_epic", map[string]any{"project": "APP", "name": "Backend"}, nil); msg != "" {
		t.Fatal(msg)
	}
	var created struct {
		Key      string `json:"key"`
		Revision int64  `json:"revision"`
	}
	if msg := call(t, session, "create_ticket", map[string]any{"project": "APP", "title": "Add MCP", "epic": "backend", "priority": "high"}, &created); msg != "" {
		t.Fatal(msg)
	}
	if created.Key != "APP-1" || created.Revision != 1 {
		t.Fatalf("created = %+v", created)
	}

	// The epic is required, and the failure names the project's epics.
	if msg := call(t, session, "create_ticket", map[string]any{"project": "APP", "title": "No epic"}, nil); !strings.Contains(msg, "epic") {
		t.Fatalf("missing epic error = %q", msg)
	}
	if msg := call(t, session, "create_ticket", map[string]any{"project": "APP", "title": "Blank epic", "epic": ""}, nil); !strings.Contains(msg, "backend, misc") {
		t.Fatalf("blank epic error = %q", msg)
	}
	if msg := call(t, session, "create_ticket", map[string]any{"project": "APP", "title": "Bad epic", "epic": "nope"}, nil); !strings.Contains(msg, "not found") {
		t.Fatalf("unknown epic error = %q", msg)
	}
	if msg := call(t, session, "create_epic", map[string]any{"project": "APP", "name": "Misc"}, nil); !strings.Contains(msg, "reserved") {
		t.Fatalf("create misc epic error = %q", msg)
	}
	var epics []struct {
		Slug     string `json:"slug"`
		Status   string `json:"status"`
		Progress struct {
			Total int `json:"total"`
			Open  int `json:"open"`
		} `json:"progress"`
	}
	if msg := call(t, session, "list_epics", map[string]any{"project": "APP"}, &epics); msg != "" {
		t.Fatal(msg)
	}
	if len(epics) != 2 || epics[0].Slug != "backend" || epics[0].Status != "open" || epics[0].Progress.Total != 1 || epics[0].Progress.Open != 1 || epics[1].Slug != "misc" {
		t.Fatalf("list_epics = %+v", epics)
	}
	var moved struct {
		EpicID int64 `json:"epic_id"`
	}
	if msg := call(t, session, "update_ticket", map[string]any{"key": "APP-1", "revision": 1, "epic": "misc"}, &moved); msg != "" || moved.EpicID == 0 {
		t.Fatalf("move epic: %q %+v", msg, moved)
	}
	if msg := call(t, session, "update_ticket", map[string]any{"key": "APP-1", "revision": 2, "epic": ""}, nil); !strings.Contains(msg, "epic") {
		t.Fatalf("clearing epic error = %q", msg)
	}
	if msg := call(t, session, "update_ticket", map[string]any{"key": "APP-1", "revision": 2, "epic": "backend"}, nil); msg != "" {
		t.Fatal(msg)
	}
	created.Revision = 3

	// The project defaults to the ticket key's prefix.
	var updated struct {
		Status   string `json:"status"`
		Revision int64  `json:"revision"`
	}
	if msg := call(t, session, "update_ticket", map[string]any{"key": "APP-1", "revision": 3, "status": "in-progress"}, &updated); msg != "" {
		t.Fatal(msg)
	}
	if updated.Status != "in-progress" || updated.Revision != 4 {
		t.Fatalf("updated = %+v", updated)
	}

	if msg := call(t, session, "update_ticket", map[string]any{"key": "APP-1", "revision": 3, "status": "done"}, nil); !strings.Contains(strings.ToLower(msg), "conflict") {
		t.Fatalf("stale revision error = %q, want a conflict", msg)
	}
	if msg := call(t, session, "update_ticket", map[string]any{"key": "APP-1", "status": "done"}, nil); !strings.Contains(msg, "revision") {
		t.Fatalf("missing revision error = %q", msg)
	}

	if msg := call(t, session, "add_note", map[string]any{"key": "APP-1", "body": "Endpoint works", "actor": "test"}, nil); msg != "" {
		t.Fatal(msg)
	}
	var got struct {
		Ticket struct {
			Status string `json:"status"`
		} `json:"ticket"`
		Notes []struct {
			Body string `json:"body"`
		} `json:"notes"`
	}
	if msg := call(t, session, "get_ticket", map[string]any{"key": "APP-1"}, &got); msg != "" {
		t.Fatal(msg)
	}
	if got.Ticket.Status != "in-progress" || len(got.Notes) != 1 || got.Notes[0].Body != "Endpoint works" {
		t.Fatalf("get_ticket = %+v", got)
	}

	var tickets []struct {
		Key string `json:"key"`
	}
	if msg := call(t, session, "list_tickets", map[string]any{"project": "APP", "status": "in-progress"}, &tickets); msg != "" {
		t.Fatal(msg)
	}
	if len(tickets) != 1 || tickets[0].Key != "APP-1" {
		t.Fatalf("list_tickets = %+v", tickets)
	}
}

func TestEpicTools(t *testing.T) {
	session := connect(t, testServer(t).URL)
	type epic struct {
		Slug        string `json:"slug"`
		Name        string `json:"name"`
		Description string `json:"description"`
		Status      string `json:"status"`
		Progress    struct {
			Total int `json:"total"`
			Open  int `json:"open"`
		} `json:"progress"`
	}
	if msg := call(t, session, "create_project", map[string]any{"key": "APP", "name": "App"}, nil); msg != "" {
		t.Fatal(msg)
	}

	var created epic
	if msg := call(t, session, "create_epic", map[string]any{"project": "APP", "name": "Offline mode", "description": "Goal: works offline. Done when sync passes."}, &created); msg != "" {
		t.Fatal(msg)
	}
	if created.Slug != "offline-mode" || created.Status != "open" || created.Description != "Goal: works offline. Done when sync passes." {
		t.Fatalf("created = %+v", created)
	}
	var got epic
	if msg := call(t, session, "get_epic", map[string]any{"project": "APP", "epic": "offline-mode"}, &got); msg != "" || got.Description != created.Description {
		t.Fatalf("get_epic: %q %+v", msg, got)
	}
	if msg := call(t, session, "get_epic", map[string]any{"project": "APP", "epic": "nope"}, nil); !strings.Contains(msg, "not found") {
		t.Fatalf("unknown epic error = %q", msg)
	}

	var ticket struct {
		Revision int64 `json:"revision"`
	}
	if msg := call(t, session, "create_ticket", map[string]any{"project": "APP", "title": "Cache", "epic": "offline-mode"}, &ticket); msg != "" {
		t.Fatal(msg)
	}

	// Edit the description and name; only passed fields change.
	if msg := call(t, session, "update_epic", map[string]any{"project": "APP", "epic": "offline-mode", "description": "Reworded"}, &got); msg != "" || got.Description != "Reworded" || got.Name != "Offline mode" {
		t.Fatalf("update description: %q %+v", msg, got)
	}
	if msg := call(t, session, "update_epic", map[string]any{"project": "APP", "epic": "offline-mode", "name": "Offline"}, &got); msg != "" || got.Name != "Offline" || got.Description != "Reworded" {
		t.Fatalf("update name: %q %+v", msg, got)
	}
	if msg := call(t, session, "update_epic", map[string]any{"project": "APP", "epic": "offline-mode"}, nil); !strings.Contains(msg, "at least one") {
		t.Fatalf("empty update error = %q", msg)
	}
	if msg := call(t, session, "update_epic", map[string]any{"project": "APP", "epic": "offline-mode", "status": "finished"}, nil); !strings.Contains(msg, "invalid") {
		t.Fatalf("bad status error = %q", msg)
	}

	// An open ticket blocks done.
	if msg := call(t, session, "update_epic", map[string]any{"project": "APP", "epic": "offline-mode", "status": "done"}, nil); !strings.Contains(msg, "open ticket") {
		t.Fatalf("done with open ticket error = %q", msg)
	}
	if msg := call(t, session, "update_ticket", map[string]any{"key": "APP-1", "revision": ticket.Revision, "status": "done"}, nil); msg != "" {
		t.Fatal(msg)
	}
	if msg := call(t, session, "update_epic", map[string]any{"project": "APP", "epic": "offline-mode", "status": "done"}, &got); msg != "" || got.Status != "done" {
		t.Fatalf("mark done: %q %+v", msg, got)
	}

	// list_epics hides done epics unless asked.
	var listed []epic
	if msg := call(t, session, "list_epics", map[string]any{"project": "APP"}, &listed); msg != "" || len(listed) != 1 || listed[0].Slug != "misc" {
		t.Fatalf("default list_epics: %q %+v", msg, listed)
	}
	if msg := call(t, session, "list_epics", map[string]any{"project": "APP", "include_done": true}, &listed); msg != "" || len(listed) != 2 || listed[0].Slug != "misc" && listed[1].Slug != "misc" {
		t.Fatalf("list_epics include_done: %q %+v", msg, listed)
	}
	// get_epic still finds a done epic.
	if msg := call(t, session, "get_epic", map[string]any{"project": "APP", "epic": "offline-mode"}, &got); msg != "" || got.Status != "done" {
		t.Fatalf("get done epic: %q %+v", msg, got)
	}

	// A done epic takes no tickets and tickets cannot move or reopen into it.
	if msg := call(t, session, "create_ticket", map[string]any{"project": "APP", "title": "More", "epic": "offline-mode"}, nil); !strings.Contains(msg, "done") {
		t.Fatalf("create in done epic error = %q", msg)
	}
	if msg := call(t, session, "create_ticket", map[string]any{"project": "APP", "title": "Misc work", "epic": "misc"}, &ticket); msg != "" {
		t.Fatal(msg)
	}
	if msg := call(t, session, "update_ticket", map[string]any{"key": "APP-2", "revision": ticket.Revision, "epic": "offline-mode"}, nil); !strings.Contains(msg, "done") {
		t.Fatalf("move into done epic error = %q", msg)
	}
	if msg := call(t, session, "update_ticket", map[string]any{"key": "APP-1", "revision": 2, "status": "backlog"}, nil); !strings.Contains(msg, "done") {
		t.Fatalf("reopen in done epic error = %q", msg)
	}
	if msg := call(t, session, "create_ticket", map[string]any{"project": "APP", "title": "No epic", "epic": ""}, nil); !strings.Contains(msg, "misc") || strings.Contains(msg, "offline-mode") {
		t.Fatalf("missing epic error should list only open epics: %q", msg)
	}
	if msg := call(t, session, "update_epic", map[string]any{"project": "APP", "epic": "offline-mode", "status": "open"}, &got); msg != "" || got.Status != "open" {
		t.Fatalf("reopen epic: %q %+v", msg, got)
	}

	// misc is protected, but its description can change.
	if msg := call(t, session, "update_epic", map[string]any{"project": "APP", "epic": "misc", "name": "Other"}, nil); !strings.Contains(msg, "built in") {
		t.Fatalf("rename misc error = %q", msg)
	}
	if msg := call(t, session, "update_epic", map[string]any{"project": "APP", "epic": "misc", "status": "done"}, nil); !strings.Contains(msg, "built in") {
		t.Fatalf("mark misc done error = %q", msg)
	}
	if msg := call(t, session, "update_epic", map[string]any{"project": "APP", "epic": "misc", "description": "Small stuff"}, &got); msg != "" || got.Description != "Small stuff" {
		t.Fatalf("misc description: %q %+v", msg, got)
	}
}

func TestRejectsMissingOrWrongToken(t *testing.T) {
	server := testServer(t)
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	for name, header := range map[string]string{"missing": "", "wrong": "Bearer not-the-token-0123456789abcdef0123", "scheme": testToken} {
		req, _ := http.NewRequest(http.MethodPost, server.URL, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		if header != "" {
			req.Header.Set("Authorization", header)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s token: status %d, want 401", name, res.StatusCode)
		}
	}
}

func TestLoadTokens(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string, mode os.FileMode) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), mode); err != nil {
			t.Fatal(err)
		}
		return path
	}

	tokens, err := LoadTokens(write("ok", "# laptop\n"+testToken+"\n\n", 0o600))
	if err != nil || len(tokens) != 1 || tokens[0] != testToken {
		t.Fatalf("LoadTokens(ok) = %v, %v", tokens, err)
	}
	if _, err := LoadTokens(write("open", testToken, 0o644)); err == nil {
		t.Error("accepted a token file readable by others")
	}
	if _, err := LoadTokens(write("short", "short\n", 0o600)); err == nil {
		t.Error("accepted a short token")
	}
	if _, err := LoadTokens(write("empty", "# nothing\n", 0o600)); err == nil {
		t.Error("accepted a file with no tokens")
	}
}

func TestUpdateProject(t *testing.T) {
	session := connect(t, testServer(t).URL)
	call(t, session, "create_project", map[string]any{"key": "APP", "name": "App"}, nil)
	var project struct {
		Status     string `json:"status"`
		StatusNote string `json:"status_note"`
	}
	if msg := call(t, session, "update_project", map[string]any{"project": "APP", "status": "paused", "status_note": "Until spring"}, &project); msg != "" {
		t.Fatal(msg)
	}
	if project.Status != "paused" || project.StatusNote != "Until spring" {
		t.Fatalf("project = %+v", project)
	}
	var list []struct {
		Status string `json:"status"`
	}
	call(t, session, "list_projects", map[string]any{}, &list)
	if len(list) != 1 || list[0].Status != "paused" {
		t.Fatalf("list = %+v", list)
	}
	for _, args := range []map[string]any{{"project": "APP"}, {"project": "APP", "status": "archived"}} {
		if msg := call(t, session, "update_project", args, nil); msg == "" {
			t.Errorf("accepted %v", args)
		}
	}
}

func TestAttachments(t *testing.T) {
	server := testServer(t)
	session := connect(t, server.URL)
	call(t, session, "create_project", map[string]any{"key": "APP", "name": "App"}, nil)
	call(t, session, "create_ticket", map[string]any{"project": "APP", "title": "Bug", "epic": "misc", "description": "![x](attachment:shot.png)"}, nil)

	var up struct {
		URL      string `json:"upload_url"`
		Markdown string `json:"markdown"`
	}
	if msg := call(t, session, "upload_attachment", map[string]any{"key": "APP-1", "name": "shot.png", "actor": "tester"}, &up); msg != "" {
		t.Fatal(msg)
	}
	if !strings.HasPrefix(up.URL, server.URL+"/upload/") || up.Markdown != "![shot](attachment:shot.png)" {
		t.Fatalf("upload = %+v", up)
	}
	// No token: the address is the credential. A failed try doesn't use it up.
	post := func(url, body string) int {
		t.Helper()
		res, err := http.Post(url, "application/x-www-form-urlencoded", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	png := "\x89PNG\r\n\x1a\nrest"
	for _, step := range []struct {
		url, body string
		status    int
	}{
		{up.URL, "not an image", http.StatusBadRequest},
		{up.URL + "0", png, http.StatusNotFound},
		{up.URL, png, http.StatusCreated},
		{up.URL, png, http.StatusNotFound},
	} {
		if got := post(step.url, step.body); got != step.status {
			t.Fatalf("POST %q = %d, want %d", step.body, got, step.status)
		}
	}

	var ticket struct {
		Attachments []struct{ Name, Actor string }
	}
	call(t, session, "get_ticket", map[string]any{"key": "APP-1"}, &ticket)
	if len(ticket.Attachments) != 1 || ticket.Attachments[0].Name != "shot.png" || ticket.Attachments[0].Actor != "tester" {
		t.Fatalf("ticket = %+v", ticket)
	}
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_attachment", Arguments: map[string]any{"key": "APP-1", "name": "shot.png"}})
	if err != nil || res.IsError || len(res.Content) != 2 {
		t.Fatalf("get_attachment = %+v, %v", res, err)
	}
	if image := res.Content[1].(*mcp.ImageContent); string(image.Data) != png || image.MIMEType != "image/png" {
		t.Fatalf("image = %+v", image)
	}
	for tool, args := range map[string]map[string]any{
		"get_attachment":    {"key": "APP-1", "name": "nope.png"},
		"upload_attachment": {"key": "APP-1", "name": "shot.png"},
	} {
		if msg := call(t, session, tool, args, nil); msg == "" {
			t.Errorf("%s accepted %v", tool, args)
		}
	}
	if msg := call(t, session, "upload_attachment", map[string]any{"key": "APP-9", "name": "x.png"}, nil); msg == "" {
		t.Error("upload_attachment accepted an unknown ticket")
	}
}
