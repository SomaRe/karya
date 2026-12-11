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
- A project has a status the user sets, with an optional status_note saying why: active (being worked on), experiment (trying it out), stable (works and is in use; few changes expected), paused (the user plans to come back) or abandoned (stopped).
- An epic is a finite piece of related work in one project, such as "Sync engine rewrite" or "Offline mode". It has a name, a slug (fixed once created; refer to the epic by it), a description stating the goal and what finished means, a status (open or done) and progress counts of its tickets.
- Every ticket belongs to exactly one epic, so create_ticket always needs one.
- Every project has a built-in epic called misc, for small work that belongs to no larger effort. It cannot be deleted, renamed or marked done.
- A ticket may have one parent ticket in the same project, set only when it is created.
- Notes are permanent, timestamped observations on a ticket. They cannot be edited or removed.

Ticket fields:
- status: backlog (default), in-progress, review, done, cancelled. Cancelling needs a reason.
- priority: low, medium (default), high.
- type: task (default), bug, spike.
- flagged: true marks a blocker or something needing the user's attention.

## Workflow

1. Find the project with list_projects. If the repository or request doesn't make the project clear, ask the user rather than guess. Create a project only when the user wants one. Don't start work in a paused or abandoned project unless the user asks for it; mention the status instead. Change a status with update_project only when the user asks.
2. Read before you write: list_epics for the project, then list_tickets (filter by status, epic or search) and get_ticket, so you reuse a ticket that already covers the request instead of duplicating it.
3. Pick the epic the work belongs to. If none fits and the work is a real effort of its own, create_epic with a name and a description stating the goal and what finished means. Do not create an epic for one or two tickets; use misc, and only for small work that is unrelated to any epic.
4. create_ticket with an epic, a short title and a description stating the problem, the intended outcome, and how it will be verified. Track separate problems in separate tickets.
5. When you start work, set the ticket to in-progress. Keep the work within the ticket's scope and open new tickets for adjacent work.
6. Record findings, decisions, verification results, limitations and handoffs with add_note as you go, so another agent or device can pick the work up. Pass actor to say who is writing, such as claude-laptop.
7. Set review while the work awaits review, and done only once it is verified and integrated.
8. When all the work of an epic is finished, mark the epic done with update_epic (status done). That is refused while any of its tickets is in backlog, in-progress or review: finish or cancel them first.

## Epics

- list_epics shows open epics only; pass include_done to see done ones too. get_epic works for any epic.
- A done epic takes no new tickets, tickets can't be moved into it, and its tickets can't be reopened. To continue, reopen the epic with update_epic (status open) only if the goal is the same. A new goal in the same part of the product gets a new epic.
- update_epic changes only the fields you pass: name, description, status. The slug never changes. You may edit misc's description but not its name or status.

## Updating safely

update_ticket requires the revision from your latest read (get_ticket or list_tickets) and changes only the fields you pass; pass epic to move a ticket to another open epic. If the ticket changed since you read it, the update fails with a conflict: read it again, reconsider whether your change still applies, and only then retry with the new revision. Never retry blindly. Adding a note does not change the revision. Epics have no revision; read the epic again before changing it.

Ticket tools work out the project from the ticket key, so passing the key alone is enough.

## Images

Tickets can have images. get_ticket lists them under attachments, and get_attachment shows you one; look at them when they matter to the work.

To add one, call upload_attachment with a name and run the curl command it returns. The image then shows at the bottom of the ticket. To show it inside a description or note as well, write ![what it shows](attachment:NAME) there, with the same name. You choose the name, so you can write that text before uploading: create the ticket with the reference in its description, then upload. Only add an image the user would want stored, and check it shows nothing private by accident.

## Deleting

Nothing can be deleted through this connection. If a project, epic, ticket or note should go, tell the user; for a ticket that is no longer wanted, cancelling it with a reason is usually right.`

// New returns the MCP server with Karya's tools registered.
func New(svc *service.Service, version string) *mcp.Server {
	return newServer(svc, version, newUploads(svc))
}

func newServer(svc *service.Service, version string, up *uploads) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "karya", Version: version}, &mcp.ServerOptions{Instructions: instructions})
	t := tools{svc: svc, uploads: up}
	mcp.AddTool(server, &mcp.Tool{Name: "list_projects", Description: "List all projects with their keys, statuses and status notes."}, t.listProjects)
	mcp.AddTool(server, &mcp.Tool{Name: "create_project", Description: "Create a project. The key is uppercase letters and digits, e.g. APP2."}, t.createProject)
	mcp.AddTool(server, &mcp.Tool{Name: "update_project", Description: "Set a project's status (active, experiment, stable, paused or abandoned) and its note. Only when the user asks. Changing the status without a note clears the old note. Epics and tickets are not affected."}, t.updateProject)
	mcp.AddTool(server, &mcp.Tool{Name: "list_epics", Description: "List a project's open epics, each with its description, status and ticket progress. Pass include_done to also list done epics."}, t.listEpics)
	mcp.AddTool(server, &mcp.Tool{Name: "get_epic", Description: "Get one epic, open or done, by slug, with its description and ticket progress."}, t.getEpic)
	mcp.AddTool(server, &mcp.Tool{Name: "create_epic", Description: "Create an open epic in a project for a finite piece of related work. Give it a description stating the goal and what finished means. The slug defaults to one derived from the name and cannot change later."}, t.createEpic)
	mcp.AddTool(server, &mcp.Tool{Name: "update_epic", Description: "Change an epic's name, description or status (open or done). Only the fields you pass change. Marking it done is refused while any of its tickets is in backlog, in-progress or review. The misc epic cannot be renamed or marked done."}, t.updateEpic)
	mcp.AddTool(server, &mcp.Tool{Name: "list_tickets", Description: "List a project's tickets, optionally filtered."}, t.listTickets)
	mcp.AddTool(server, &mcp.Tool{Name: "get_ticket", Description: "Get one ticket with its notes and a list of its images. Its revision is needed for update_ticket."}, t.getTicket)
	mcp.AddTool(server, &mcp.Tool{Name: "create_ticket", Description: "Create a ticket in a project. The epic (slug of an open epic) is required; list_epics shows them."}, t.createTicket)
	mcp.AddTool(server, &mcp.Tool{Name: "update_ticket", Description: "Change a ticket. Only the fields you pass change. Requires the revision from your latest read; fails with a conflict if the ticket changed since."}, t.updateTicket)
	mcp.AddTool(server, &mcp.Tool{Name: "add_note", Description: "Append a note to a ticket. Notes are permanent and timestamped."}, t.addNote)
	mcp.AddTool(server, &mcp.Tool{Name: "list_notes", Description: "List a ticket's notes, oldest first."}, t.listNotes)
	mcp.AddTool(server, &mcp.Tool{Name: "get_attachment", Description: "Look at an image on a ticket. get_ticket lists them."}, t.getAttachment)
	mcp.AddTool(server, &mcp.Tool{Name: "upload_attachment", Description: "Add an image file from this device to a ticket: returns a curl command to run. PNG, JPEG, WebP or GIF, up to 10 MB."}, t.uploadAttachment)
	return server
}

// Handler serves the MCP server over streamable HTTP and rejects any request
// without one of the bearer tokens, except the single-use image uploads under
// /upload/ that its tools hand out. The token check is what makes it safe to
// turn off the SDK's localhost DNS-rebinding guard, which would otherwise
// refuse requests forwarded by a local reverse proxy such as cloudflared.
func Handler(svc *service.Service, version string, tokens []string) http.Handler {
	up := newUploads(svc)
	server := newServer(svc, version, up)
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{
		Stateless:                  true,
		JSONResponse:               true,
		DisableLocalhostProtection: true,
	})
	mux := http.NewServeMux()
	mux.Handle(uploadPath, up)
	mux.Handle("/", requireBearer(tokens, withBaseURL(h)))
	return mux
}

type tools struct {
	svc     *service.Service
	uploads *uploads
}

type noInput struct{}

type createProjectInput struct {
	Key  string `json:"key" jsonschema:"project key: uppercase letters and digits"`
	Name string `json:"name" jsonschema:"display name"`
}

type updateProjectInput struct {
	Project    string  `json:"project" jsonschema:"project key"`
	Status     *string `json:"status,omitempty" jsonschema:"active, experiment, stable, paused or abandoned"`
	StatusNote *string `json:"status_note,omitempty" jsonschema:"why it has this status; empty clears it"`
}

type listEpicsInput struct {
	Project     string `json:"project" jsonschema:"project key, e.g. KARYA"`
	IncludeDone bool   `json:"include_done,omitempty" jsonschema:"also list done epics (default: open epics only)"`
}

type epicRef struct {
	Project string `json:"project" jsonschema:"project key"`
	Epic    string `json:"epic" jsonschema:"epic slug"`
}

type createEpicInput struct {
	Project     string `json:"project" jsonschema:"project key"`
	Name        string `json:"name" jsonschema:"epic name"`
	Slug        string `json:"slug,omitempty" jsonschema:"optional slug; derived from the name when empty; fixed after creation"`
	Description string `json:"description,omitempty" jsonschema:"the goal and what finished means"`
}

type updateEpicInput struct {
	Project     string  `json:"project" jsonschema:"project key"`
	Epic        string  `json:"epic" jsonschema:"slug of the epic to change"`
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty" jsonschema:"the goal and what finished means"`
	Status      *string `json:"status,omitempty" jsonschema:"open or done; done needs no tickets in backlog, in-progress or review"`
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

func (t tools) updateProject(ctx context.Context, _ *mcp.CallToolRequest, in updateProjectInput) (*mcp.CallToolResult, any, error) {
	return result(t.svc.UpdateProject(ctx, in.Project, in.Status, in.StatusNote))
}

func (t tools) listEpics(ctx context.Context, _ *mcp.CallToolRequest, in listEpicsInput) (*mcp.CallToolResult, any, error) {
	epics, err := t.svc.ListEpics(ctx, in.Project)
	if err != nil {
		return nil, nil, err
	}
	kept := make([]domain.Epic, 0, len(epics))
	for _, epic := range epics {
		if in.IncludeDone || epic.Status == domain.EpicStatusOpen {
			kept = append(kept, epic)
		}
	}
	return result(kept, nil)
}

func (t tools) getEpic(ctx context.Context, _ *mcp.CallToolRequest, in epicRef) (*mcp.CallToolResult, any, error) {
	return result(t.svc.GetEpic(ctx, in.Project, in.Epic))
}

func (t tools) createEpic(ctx context.Context, _ *mcp.CallToolRequest, in createEpicInput) (*mcp.CallToolResult, any, error) {
	return result(t.svc.CreateEpic(ctx, in.Project, in.Name, in.Slug, in.Description))
}

func (t tools) updateEpic(ctx context.Context, _ *mcp.CallToolRequest, in updateEpicInput) (*mcp.CallToolResult, any, error) {
	update := service.EpicUpdateInput{ProjectKey: in.Project, Slug: in.Epic, Name: in.Name, Description: in.Description}
	if in.Status != nil {
		v := domain.EpicStatus(*in.Status)
		update.Status = &v
	}
	return result(t.svc.UpdateEpic(ctx, update))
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
	attachments, err := t.svc.ListAttachments(ctx, project, in.Key)
	if err != nil {
		return nil, nil, err
	}
	return result(struct {
		Ticket      domain.Ticket       `json:"ticket"`
		Notes       []domain.TicketNote `json:"notes"`
		Attachments []domain.Attachment `json:"attachments"`
	}{ticket, notes, attachments}, nil)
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
