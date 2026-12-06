// Package mcpserver exposes Karya to agents as an MCP server over streamable
// HTTP. Every tool is a thin wrapper over the service layer, so validation,
// revision checks, and cancellation rules stay in one place.
package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/somare/karya/internal/domain"
	"github.com/somare/karya/internal/service"
)

// instructions is the guide every MCP client receives on connecting. It is
// the complete agent guide, so a device needs no other setup to use Karya.
const instructions = `# Karya

Karya is the user's project tracker, self-hosted on their own server. It is the one place where their projects and the work in them are tracked, whichever device or agent is working. Use it to track work before and while changing code.

## Model

Project -> Epic -> Ticket -> Notes.

- A project has a key of uppercase letters and digits, such as KARYA. Ticket keys are <PROJECT>-<number>, such as KARYA-42.
- An epic groups related tickets within a project; refer to it by its slug. Every ticket belongs to one epic, so create_ticket requires an open epic (every project has a built-in misc epic).
- A ticket may have one parent ticket in the same project, set only when it is created.
- Notes are permanent, timestamped observations on a ticket. They cannot be edited or removed.

Ticket fields:
- status: backlog (default), in-progress, review, done, cancelled. Cancelling needs a reason.
- priority: low, medium (default), high.
- type: task (default), bug, spike.
- flagged: true marks a blocker or something needing the user's attention.

## Workflow

1. Find the project with list_projects. If the repository or request doesn't make the project clear, ask the user rather than guess. Create a project only when the user wants one.
2. Read before you write: list_tickets (filter by status, epic or search) and get_ticket, so you reuse a ticket that already covers the request instead of duplicating it.
3. Otherwise create_ticket with a short title and a description stating the problem, the intended outcome, and how it will be verified. Track separate problems in separate tickets.
4. When you start work, set the ticket to in-progress. Keep the work within the ticket's scope and open new tickets for adjacent work.
5. Record findings, decisions, verification results, limitations and handoffs with add_note as you go, so another agent or device can pick the work up. Pass actor to say who is writing, such as claude-laptop.
6. Set review while the work awaits review, and done only once it is verified and integrated.

## Updating safely

update_ticket requires the revision from your latest read (get_ticket or list_tickets) and changes only the fields you pass. If the ticket changed since you read it, the update fails with a conflict: read it again, reconsider whether your change still applies, and only then retry with the new revision. Never retry blindly. Adding a note does not change the revision.

Ticket tools work out the project from the ticket key, so passing the key alone is enough.

## Deleting

Nothing can be deleted through this connection. If a project, epic, ticket or note should go, tell the user; for a ticket that is no longer wanted, cancelling it with a reason is usually right.`

// New returns the MCP server with Karya's tools registered.
func New(svc *service.Service, version string) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "karya", Version: version}, &mcp.ServerOptions{Instructions: instructions})
	t := tools{svc: svc}
	mcp.AddTool(server, &mcp.Tool{Name: "list_projects", Description: "List all projects with their keys."}, t.listProjects)
	mcp.AddTool(server, &mcp.Tool{Name: "create_project", Description: "Create a project. The key is uppercase letters and digits, e.g. APP2."}, t.createProject)
	mcp.AddTool(server, &mcp.Tool{Name: "list_epics", Description: "List the epics of a project, each with its status and ticket progress."}, t.listEpics)
	mcp.AddTool(server, &mcp.Tool{Name: "create_epic", Description: "Create an epic in a project. The slug defaults to one derived from the name."}, t.createEpic)
	mcp.AddTool(server, &mcp.Tool{Name: "list_tickets", Description: "List a project's tickets, optionally filtered."}, t.listTickets)
	mcp.AddTool(server, &mcp.Tool{Name: "get_ticket", Description: "Get one ticket with its notes. Its revision is needed for update_ticket."}, t.getTicket)
	mcp.AddTool(server, &mcp.Tool{Name: "create_ticket", Description: "Create a ticket in a project. The epic is required."}, t.createTicket)
	mcp.AddTool(server, &mcp.Tool{Name: "update_ticket", Description: "Change a ticket. Only the fields you pass change. Requires the revision from your latest read; fails with a conflict if the ticket changed since."}, t.updateTicket)
	mcp.AddTool(server, &mcp.Tool{Name: "add_note", Description: "Append a note to a ticket. Notes are permanent and timestamped."}, t.addNote)
	mcp.AddTool(server, &mcp.Tool{Name: "list_notes", Description: "List a ticket's notes, oldest first."}, t.listNotes)
	return server
}

// Handler serves the MCP server over streamable HTTP and rejects any request
// without one of the bearer tokens. The token check is what makes it safe to
// turn off the SDK's localhost DNS-rebinding guard, which would otherwise
// refuse requests forwarded by a local reverse proxy such as cloudflared.
func Handler(svc *service.Service, version string, tokens []string) http.Handler {
	server := New(svc, version)
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{
		Stateless:                  true,
		JSONResponse:               true,
		DisableLocalhostProtection: true,
	})
	return requireBearer(tokens, h)
}

type tools struct {
	svc *service.Service
}

type noInput struct{}

type projectInput struct {
	Project string `json:"project" jsonschema:"project key, e.g. KARYA"`
}

type createProjectInput struct {
	Key  string `json:"key" jsonschema:"project key: uppercase letters and digits"`
	Name string `json:"name" jsonschema:"display name"`
}

type createEpicInput struct {
	Project string `json:"project" jsonschema:"project key"`
	Name    string `json:"name" jsonschema:"epic name"`
	Slug    string `json:"slug,omitempty" jsonschema:"optional slug; derived from the name when empty"`
}

type listTicketsInput struct {
	Project  string `json:"project" jsonschema:"project key"`
	Epic     string `json:"epic,omitempty" jsonschema:"epic slug"`
	Parent   string `json:"parent,omitempty" jsonschema:"parent ticket key"`
	Status   string `json:"status,omitempty" jsonschema:"backlog, in-progress, review, done or cancelled"`
	Type     string `json:"type,omitempty" jsonschema:"task, bug or spike"`
	Priority string `json:"priority,omitempty" jsonschema:"low, medium or high"`
	Search   string `json:"search,omitempty" jsonschema:"text to find in titles"`
	Flagged  *bool  `json:"flagged,omitempty" jsonschema:"only flagged (true) or unflagged (false) tickets"`
}

type ticketRef struct {
	Key     string `json:"key" jsonschema:"ticket key, e.g. KARYA-42"`
	Project string `json:"project,omitempty" jsonschema:"project key; defaults to the ticket key's prefix"`
}

type createTicketInput struct {
	Project     string `json:"project" jsonschema:"project key"`
	Title       string `json:"title" jsonschema:"short title"`
	Description string `json:"description,omitempty" jsonschema:"problem, intended outcome and how to verify"`
	Epic        string `json:"epic" jsonschema:"epic slug (required); must be an open epic of the project"`
	Parent      string `json:"parent,omitempty" jsonschema:"parent ticket key in the same project"`
	Type        string `json:"type,omitempty" jsonschema:"task (default), bug or spike"`
	Priority    string `json:"priority,omitempty" jsonschema:"low, medium (default) or high"`
}

type updateTicketInput struct {
	Key         string  `json:"key" jsonschema:"ticket key, e.g. KARYA-42"`
	Project     string  `json:"project,omitempty" jsonschema:"project key; defaults to the ticket key's prefix"`
	Revision    int64   `json:"revision" jsonschema:"revision from your latest read of the ticket"`
	Title       *string `json:"title,omitempty"`
	Description *string `json:"description,omitempty"`
	Epic        *string `json:"epic,omitempty" jsonschema:"epic slug to move the ticket to; it must be open"`
	Type        *string `json:"type,omitempty" jsonschema:"task, bug or spike"`
	Status      *string `json:"status,omitempty" jsonschema:"backlog, in-progress, review, done or cancelled"`
	Reason      *string `json:"reason,omitempty" jsonschema:"required when status is cancelled"`
	Priority    *string `json:"priority,omitempty" jsonschema:"low, medium or high"`
	Flagged     *bool   `json:"flagged,omitempty"`
}

type addNoteInput struct {
	Key     string `json:"key" jsonschema:"ticket key"`
	Project string `json:"project,omitempty" jsonschema:"project key; defaults to the ticket key's prefix"`
	Body    string `json:"body" jsonschema:"note text"`
	Actor   string `json:"actor,omitempty" jsonschema:"who is writing, e.g. claude-laptop"`
}

func (t tools) listProjects(ctx context.Context, _ *mcp.CallToolRequest, _ noInput) (*mcp.CallToolResult, any, error) {
	return result(t.svc.ListProjects(ctx))
}

func (t tools) createProject(ctx context.Context, _ *mcp.CallToolRequest, in createProjectInput) (*mcp.CallToolResult, any, error) {
	return result(t.svc.CreateProject(ctx, in.Key, in.Name))
}

func (t tools) listEpics(ctx context.Context, _ *mcp.CallToolRequest, in projectInput) (*mcp.CallToolResult, any, error) {
	return result(t.svc.ListEpics(ctx, in.Project))
}

func (t tools) createEpic(ctx context.Context, _ *mcp.CallToolRequest, in createEpicInput) (*mcp.CallToolResult, any, error) {
	return result(t.svc.CreateEpic(ctx, in.Project, in.Name, in.Slug, ""))
}

func (t tools) listTickets(ctx context.Context, _ *mcp.CallToolRequest, in listTicketsInput) (*mcp.CallToolResult, any, error) {
	return result(t.svc.ListTickets(ctx, service.TicketListInput{
		ProjectKey: in.Project, EpicSlug: in.Epic, ParentKey: in.Parent, Status: in.Status,
		Type: in.Type, Priority: in.Priority, Search: in.Search, Flagged: in.Flagged,
	}))
}

func (t tools) getTicket(ctx context.Context, _ *mcp.CallToolRequest, in ticketRef) (*mcp.CallToolResult, any, error) {
	project := projectFor(in.Project, in.Key)
	ticket, err := t.svc.GetTicket(ctx, project, in.Key)
	if err != nil {
		return nil, nil, err
	}
	notes, err := t.svc.ListTicketNotes(ctx, project, in.Key)
	if err != nil {
		return nil, nil, err
	}
	return result(struct {
		Ticket domain.Ticket       `json:"ticket"`
		Notes  []domain.TicketNote `json:"notes"`
	}{ticket, notes}, nil)
}

func (t tools) createTicket(ctx context.Context, _ *mcp.CallToolRequest, in createTicketInput) (*mcp.CallToolResult, any, error) {
	return result(t.svc.CreateTicket(ctx, service.TicketCreateInput{
		ProjectKey: in.Project, EpicSlug: in.Epic, ParentKey: in.Parent, Title: in.Title,
		Description: in.Description, Type: domain.TicketType(in.Type), Priority: domain.Priority(in.Priority),
	}))
}

func (t tools) updateTicket(ctx context.Context, _ *mcp.CallToolRequest, in updateTicketInput) (*mcp.CallToolResult, any, error) {
	if in.Revision < 1 {
		return nil, nil, fmt.Errorf("revision is required: read the ticket with get_ticket and pass its revision")
	}
	revision := in.Revision
	update := service.TicketUpdateInput{
		ProjectKey: projectFor(in.Project, in.Key), Key: in.Key, Revision: &revision,
		Title: in.Title, Description: in.Description, EpicSlug: in.Epic, Reason: in.Reason, Flagged: in.Flagged,
	}
	if in.Type != nil {
		v := domain.TicketType(*in.Type)
		update.Type = &v
	}
	if in.Status != nil {
		v := domain.Status(*in.Status)
		update.Status = &v
	}
	if in.Priority != nil {
		v := domain.Priority(*in.Priority)
		update.Priority = &v
	}
	return result(t.svc.UpdateTicket(ctx, update))
}

func (t tools) addNote(ctx context.Context, _ *mcp.CallToolRequest, in addNoteInput) (*mcp.CallToolResult, any, error) {
	var actor *string
	if strings.TrimSpace(in.Actor) != "" {
		actor = &in.Actor
	}
	return result(t.svc.AddTicketNote(ctx, projectFor(in.Project, in.Key), in.Key, in.Body, actor))
}

func (t tools) listNotes(ctx context.Context, _ *mcp.CallToolRequest, in ticketRef) (*mcp.CallToolResult, any, error) {
	return result(t.svc.ListTicketNotes(ctx, projectFor(in.Project, in.Key), in.Key))
}

// projectFor returns the explicit project key, or the prefix of a ticket key
// such as KARYA-42 when none was given.
func projectFor(project, ticketKey string) string {
	if strings.TrimSpace(project) != "" {
		return project
	}
	key := strings.TrimSpace(ticketKey)
	if i := strings.LastIndex(key, "-"); i > 0 {
		return key[:i]
	}
	return key
}

// result renders a service value as the tool's JSON text, or returns the
// service error, which the SDK reports to the agent as a tool error.
func result(value any, err error) (*mcp.CallToolResult, any, error) {
	if err != nil {
		return nil, nil, err
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return nil, nil, fmt.Errorf("encode result: %w", err)
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(data)}}}, nil, nil
}
