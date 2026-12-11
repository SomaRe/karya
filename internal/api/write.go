package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"

	"github.com/somare/karya/internal/domain"
	"github.com/somare/karya/internal/service"
	"github.com/somare/karya/internal/sqlite"
)

// maxWriteBody bounds request bodies. It leaves ample room for long
// descriptions and notes.
const maxWriteBody = 256 << 10

// defaultActor labels notes added through the web UI without an explicit actor.
const defaultActor = "web"

// writeRoute returns the one write method a path accepts and its handler, or a
// nil handler for paths that are read-only or unknown. Only images
// have a delete route. Every handler must read its body through decodeWrite,
// which carries the cross-site guard; the image routes in files.go, which take
// no JSON, have their own.
func (h *Handler) writeRoute(path string) (string, http.HandlerFunc) {
	rest, ok := strings.CutPrefix(strings.TrimSuffix(path, "/"), "/api/v1/")
	if !ok {
		return "", nil
	}
	parts := strings.Split(rest, "/")
	for _, part := range parts {
		if part == "" {
			return "", nil
		}
	}
	switch {
	case parts[0] == "projects" && len(parts) == 1:
		return http.MethodPost, h.createProject
	case parts[0] == "projects" && len(parts) == 2:
		return http.MethodPatch, func(w http.ResponseWriter, r *http.Request) { h.patchProject(w, r, parts[1]) }
	case parts[0] == "projects" && len(parts) == 3 && parts[2] == "epics":
		return http.MethodPost, func(w http.ResponseWriter, r *http.Request) { h.createEpic(w, r, parts[1]) }
	case parts[0] == "projects" && len(parts) == 4 && parts[2] == "epics":
		return http.MethodPatch, func(w http.ResponseWriter, r *http.Request) { h.patchEpic(w, r, parts[1], parts[3]) }
	case parts[0] == "tickets" && len(parts) == 1:
		return http.MethodPost, h.createTicket
	case parts[0] == "tickets" && len(parts) == 2:
		return http.MethodPatch, func(w http.ResponseWriter, r *http.Request) { h.patchTicket(w, r, parts[1]) }
	case parts[0] == "tickets" && len(parts) == 3 && parts[2] == "notes":
		return http.MethodPost, func(w http.ResponseWriter, r *http.Request) { h.addNote(w, r, parts[1]) }
	case parts[0] == "tickets" && len(parts) == 3 && parts[2] == "attachments":
		return http.MethodPost, func(w http.ResponseWriter, r *http.Request) { h.uploadAttachment(w, r, parts[1]) }
	case parts[0] == "files" && len(parts) == 2:
		return http.MethodDelete, func(w http.ResponseWriter, r *http.Request) { h.deleteFile(w, r, parts[1]) }
	}
	return "", nil
}

// decodeWrite is the gate every JSON write goes through: it rejects cross-site and
// non-JSON requests, then decodes exactly one JSON object into dst, refusing
// unknown fields so that widening a route is a deliberate change. On failure it
// has already written the response.
func decodeWrite(w http.ResponseWriter, r *http.Request, dst any) bool {
	if !sameOrigin(r) {
		writeError(w, http.StatusForbidden, "forbidden", "cross-site requests are not permitted")
		return false
	}
	if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "invalid_request", "Content-Type must be application/json")
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxWriteBody))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(dst)
	if err == nil {
		// Only whitespace may follow the object.
		if _, trailing := decoder.Token(); !errors.Is(trailing, io.EOF) {
			err = errors.New("body must contain a single JSON object")
			if tooLarge := (*http.MaxBytesError)(nil); errors.As(trailing, &tooLarge) {
				err = trailing
			}
		}
	}
	if err == nil {
		return true
	}
	if tooLarge := (*http.MaxBytesError)(nil); errors.As(err, &tooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, "invalid_request", fmt.Sprintf("request body must be at most %d KB", maxWriteBody>>10))
		return false
	}
	writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON body: "+strings.TrimPrefix(err.Error(), "json: "))
	return false
}

// The handlers below validate user input themselves, so that whatever the
// service still rejects (other than not found and conflicts) is a real server
// error.

func badRequest(w http.ResponseWriter, message string) {
	writeError(w, http.StatusBadRequest, "invalid_request", message)
}

type projectCreate struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

func (h *Handler) createProject(w http.ResponseWriter, r *http.Request) {
	var body projectCreate
	if !decodeWrite(w, r, &body) {
		return
	}
	key := domain.NormalizeProjectKey(body.Key)
	if err := domain.ValidateProjectKey(key); err != nil {
		badRequest(w, err.Error())
		return
	}
	if domain.NormalizeName(body.Name) == "" {
		badRequest(w, "project name is required")
		return
	}
	project, err := h.svc.CreateProject(r.Context(), key, body.Name)
	if errors.Is(err, sqlite.ErrAlreadyExists) {
		writeError(w, http.StatusConflict, "conflict", fmt.Sprintf("a project with key %s already exists", key))
		return
	}
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, project)
}

// projectPatch changes only the fields present.
type projectPatch struct {
	Status     *string `json:"status"`
	StatusNote *string `json:"status_note"`
}

func (h *Handler) patchProject(w http.ResponseWriter, r *http.Request, projectKey string) {
	var patch projectPatch
	if !decodeWrite(w, r, &patch) {
		return
	}
	if err := validateProjectKey(projectKey); err != nil {
		badRequest(w, err.Error())
		return
	}
	if patch.Status == nil && patch.StatusNote == nil {
		badRequest(w, "nothing to change; pass status or status_note")
		return
	}
	if patch.Status != nil {
		if _, err := domain.ParseProjectStatus(*patch.Status); err != nil {
			badRequest(w, err.Error())
			return
		}
	}
	project, err := h.svc.UpdateProject(r.Context(), projectKey, patch.Status, patch.StatusNote)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, project)
}

type epicCreate struct {
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
}

func (h *Handler) createEpic(w http.ResponseWriter, r *http.Request, projectKey string) {
	var body epicCreate
	if !decodeWrite(w, r, &body) {
		return
	}
	if err := validateProjectKey(projectKey); err != nil {
		badRequest(w, err.Error())
		return
	}
	name := domain.NormalizeName(body.Name)
	if name == "" {
		badRequest(w, "epic name is required")
		return
	}
	source := strings.TrimSpace(body.Slug)
	if source == "" {
		source = name
	}
	slug, err := domain.Slugify(source)
	if err != nil {
		badRequest(w, "epic "+err.Error())
		return
	}
	epic, err := h.svc.CreateEpic(r.Context(), projectKey, name, slug, body.Description)
	if errors.Is(err, sqlite.ErrAlreadyExists) {
		writeError(w, http.StatusConflict, "conflict", fmt.Sprintf("an epic with slug %s already exists", slug))
		return
	}
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, epic)
}

// epicPatch changes only the fields present. The slug is fixed. There is no
// revision: an epic's fields are few and the rules are enforced by the store.
type epicPatch struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	Status      *string `json:"status"`
}

func (h *Handler) patchEpic(w http.ResponseWriter, r *http.Request, projectKey, slugSource string) {
	var patch epicPatch
	if !decodeWrite(w, r, &patch) {
		return
	}
	if err := validateProjectKey(projectKey); err != nil {
		badRequest(w, err.Error())
		return
	}
	slug, err := domain.Slugify(slugSource)
	if err != nil {
		badRequest(w, "epic "+err.Error())
		return
	}
	if patch.Name == nil && patch.Description == nil && patch.Status == nil {
		badRequest(w, "nothing to change; pass name, description or status")
		return
	}
	input := service.EpicUpdateInput{ProjectKey: projectKey, Slug: slug, Description: patch.Description}
	if patch.Name != nil {
		if domain.NormalizeName(*patch.Name) == "" {
			badRequest(w, "epic name is required")
			return
		}
		input.Name = patch.Name
	}
	if patch.Status != nil {
		status := domain.EpicStatus(strings.ToLower(strings.TrimSpace(*patch.Status)))
		if !status.Valid() {
			badRequest(w, "invalid epic status; use open or done")
			return
		}
		input.Status = &status
	}
	epic, err := h.svc.UpdateEpic(r.Context(), input)
	if err != nil {
		// Rule refusals (open tickets, the built-in Misc epic) are conflicts whose message says what to do.
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, epic)
}

type ticketCreate struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Epic        string `json:"epic"`
	Type        string `json:"type"`
	Priority    string `json:"priority"`
	Parent      string `json:"parent"`
}

func (h *Handler) createTicket(w http.ResponseWriter, r *http.Request) {
	var body ticketCreate
	if !decodeWrite(w, r, &body) {
		return
	}
	projectKey := r.URL.Query().Get("project")
	if err := validateProjectKey(projectKey); err != nil {
		badRequest(w, err.Error())
		return
	}
	if domain.NormalizeName(body.Title) == "" {
		badRequest(w, "ticket title is required")
		return
	}
	if !validType(body.Type) {
		badRequest(w, "invalid ticket type")
		return
	}
	if !validPriority(body.Priority) {
		badRequest(w, "invalid ticket priority")
		return
	}
	epic := strings.TrimSpace(body.Epic)
	if epic == "" {
		badRequest(w, "epic is required: "+openEpicHint(r.Context(), h.svc, projectKey))
		return
	}
	if _, err := domain.Slugify(epic); err != nil {
		badRequest(w, "epic "+err.Error())
		return
	}
	parent := strings.TrimSpace(body.Parent)
	if parent != "" {
		if err := validateTicketKey(parent); err != nil {
			badRequest(w, "parent "+err.Error())
			return
		}
	}
	ticket, err := h.svc.CreateTicket(r.Context(), service.TicketCreateInput{
		ProjectKey:  projectKey,
		EpicSlug:    epic,
		ParentKey:   parent,
		Title:       body.Title,
		Description: body.Description,
		Type:        domain.TicketType(body.Type),
		Priority:    domain.Priority(body.Priority),
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, ticket)
}

// ticketPatch changes only the fields present. Revision is always required.
type ticketPatch struct {
	Revision    *int64  `json:"revision"`
	Title       *string `json:"title"`
	Description *string `json:"description"`
	Epic        *string `json:"epic"` // slug of the open epic to move to
	Type        *string `json:"type"`
	Priority    *string `json:"priority"`
	Flagged     *bool   `json:"flagged"`
	Status      *string `json:"status"`
	Reason      *string `json:"reason"` // only with status cancelled
}

// update validates the patch and converts it to the service input.
func (p ticketPatch) update() (service.TicketUpdateInput, error) {
	input := service.TicketUpdateInput{Revision: p.Revision, Description: p.Description, Flagged: p.Flagged}
	if p.Revision == nil || *p.Revision < 1 {
		return input, errors.New("revision is required; read the ticket first")
	}
	var reason *string
	if p.Reason != nil && strings.TrimSpace(*p.Reason) != "" {
		value := strings.TrimSpace(*p.Reason)
		reason = &value
	}
	if p.Title == nil && p.Description == nil && p.Epic == nil && p.Type == nil && p.Priority == nil && p.Flagged == nil && p.Status == nil && reason == nil {
		return input, errors.New("nothing to change; pass title, description, epic, type, priority, flagged or status")
	}
	if p.Title != nil {
		if domain.NormalizeName(*p.Title) == "" {
			return input, errors.New("ticket title is required")
		}
		input.Title = p.Title
	}
	if p.Epic != nil {
		if strings.TrimSpace(*p.Epic) == "" {
			return input, errors.New("epic must not be empty; a ticket always belongs to an epic")
		}
		if _, err := domain.Slugify(*p.Epic); err != nil {
			return input, fmt.Errorf("epic %w", err)
		}
		input.EpicSlug = p.Epic
	}
	if p.Type != nil {
		value := domain.TicketType(strings.ToLower(strings.TrimSpace(*p.Type)))
		if !value.Valid() {
			return input, errors.New("invalid ticket type")
		}
		input.Type = &value
	}
	if p.Priority != nil {
		value := domain.Priority(strings.ToLower(strings.TrimSpace(*p.Priority)))
		if !value.Valid() {
			return input, errors.New("invalid ticket priority")
		}
		input.Priority = &value
	}
	if p.Status != nil {
		value := domain.Status(strings.ToLower(strings.TrimSpace(*p.Status)))
		if !value.Valid() {
			return input, errors.New("invalid ticket status")
		}
		input.Status = &value
		if value == domain.StatusCancelled && reason == nil {
			return input, errors.New("a reason is required to cancel a ticket")
		}
	}
	if reason != nil && (input.Status == nil || *input.Status != domain.StatusCancelled) {
		return input, errors.New("a reason is only accepted when cancelling")
	}
	input.Reason = reason
	return input, nil
}

func (h *Handler) patchTicket(w http.ResponseWriter, r *http.Request, key string) {
	var patch ticketPatch
	if !decodeWrite(w, r, &patch) {
		return
	}
	projectKey, ok := ticketScope(w, r, key)
	if !ok {
		return
	}
	input, err := patch.update()
	if err != nil {
		badRequest(w, err.Error())
		return
	}
	input.ProjectKey, input.Key = projectKey, key
	ticket, err := h.svc.UpdateTicket(r.Context(), input)
	var rule *sqlite.RuleError
	if errors.As(err, &rule) {
		// An epic rule (such as a done epic) says what to do; a plain
		// conflict means a stale revision.
		writeError(w, http.StatusConflict, "conflict", rule.Error())
		return
	}
	if errors.Is(err, sqlite.ErrConflict) {
		writeError(w, http.StatusConflict, "conflict", "the ticket changed since it was read; reload and try again")
		return
	}
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ticket)
}

type noteCreate struct {
	Body  string `json:"body"`
	Actor string `json:"actor"`
}

// addNote appends a note. Notes don't change the ticket, so no revision is needed.
func (h *Handler) addNote(w http.ResponseWriter, r *http.Request, key string) {
	var body noteCreate
	if !decodeWrite(w, r, &body) {
		return
	}
	projectKey, ok := ticketScope(w, r, key)
	if !ok {
		return
	}
	if strings.TrimSpace(body.Body) == "" {
		badRequest(w, "note body is required")
		return
	}
	actor := strings.TrimSpace(body.Actor)
	if actor == "" {
		actor = defaultActor
	}
	note, err := h.svc.AddTicketNote(r.Context(), projectKey, key, body.Body, &actor)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, note)
}

// ticketScope validates the project query parameter and ticket key of a
// ticket write.
func ticketScope(w http.ResponseWriter, r *http.Request, key string) (string, bool) {
	projectKey := r.URL.Query().Get("project")
	if err := validateProjectKey(projectKey); err != nil {
		badRequest(w, err.Error())
		return "", false
	}
	if err := validateTicketKey(key); err != nil {
		badRequest(w, err.Error())
		return "", false
	}
	return projectKey, true
}

// sameOrigin rejects requests a browser makes on behalf of another site. The
// Tailscale address has no login, and on the public hostname the Cloudflare
// Access cookie would ride along with a forged request, so this is the guard
// for both. Browsers send Sec-Fetch-Site on every request; older ones send
// Origin on cross-origin writes. Requests without either are not from a
// browser page and carry no ambient credentials.
func sameOrigin(r *http.Request) bool {
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" {
		return site == "same-origin" || site == "none"
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		parsed, err := url.Parse(origin)
		return err == nil && parsed.Host != "" && strings.EqualFold(parsed.Host, r.Host)
	}
	return true
}

// openEpicHint lists the project's open epic slugs for the missing-epic error.
func openEpicHint(ctx context.Context, svc *service.Service, projectKey string) string {
	epics, err := svc.ListEpics(ctx, projectKey)
	if err != nil {
		return "pass the slug of an open epic"
	}
	slugs := make([]string, 0, len(epics))
	for _, epic := range epics {
		if epic.Status == domain.EpicStatusOpen {
			slugs = append(slugs, epic.Slug)
		}
	}
	return "pass one of the open epics: " + strings.Join(slugs, ", ")
}
