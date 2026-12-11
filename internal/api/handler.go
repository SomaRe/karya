// Package api provides Karya's versioned HTTP API for the web UI. Reads are
// here; writes are in write.go and files.go. Only images can be deleted.
package api

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"strconv"
	"strings"

	"github.com/somare/karya/internal/domain"
	"github.com/somare/karya/internal/service"
	"github.com/somare/karya/internal/sqlite"
)

type Handler struct {
	static http.Handler
	svc    *service.Service
}

// NewHandler serves the API and the embedded static UI.
func NewHandler(staticFS fs.FS, svc *service.Service) *Handler {
	static, err := newStaticHandler(staticFS)
	if err != nil {
		// Reading the embedded files can't realistically fail; fall back to the
		// plain file server (uncompressed, no cache headers) rather than refuse to start.
		return &Handler{static: http.FileServer(http.FS(staticFS)), svc: svc}
	}
	return &Handler{static: static, svc: svc}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/api/v1" || strings.HasPrefix(r.URL.Path, "/api/v1/") {
		method, write := h.writeRoute(r.URL.Path)
		if write != nil && r.Method == method {
			write(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			allow := "GET, HEAD"
			if write != nil {
				allow += ", " + method
			}
			w.Header().Set("Allow", allow)
			writeError(w, http.StatusMethodNotAllowed, "invalid_request", "method not permitted")
			return
		}
		h.serveAPI(w, r)
		return
	}
	h.static.ServeHTTP(w, r)
}

func (h *Handler) serveAPI(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimSuffix(r.URL.Path, "/")
	switch {
	case path == "/api/v1/changes":
		h.changeMarker(w, r)
	case path == "/api/v1/projects":
		h.listProjects(w, r)
	case strings.HasPrefix(path, "/api/v1/projects/"):
		h.projectRoute(w, r, strings.TrimPrefix(path, "/api/v1/projects/"))
	case path == "/api/v1/epics":
		h.listAllEpics(w, r)
	case path == "/api/v1/tickets":
		h.listTickets(w, r)
	case strings.HasPrefix(path, "/api/v1/files/"):
		h.serveFile(w, r, strings.TrimPrefix(path, "/api/v1/files/"))
	case strings.HasPrefix(path, "/api/v1/tickets/"):
		h.ticketRoute(w, r, strings.TrimPrefix(path, "/api/v1/tickets/"))
	default:
		writeError(w, http.StatusNotFound, "not_found", "API route not found")
	}
}

// changeMarker lets a page find out cheaply whether to reload what it shows.
func (h *Handler) changeMarker(w http.ResponseWriter, r *http.Request) {
	marker, err := h.svc.ChangeMarker(r.Context())
	if err != nil {
		writeServiceError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]string{"marker": marker})
}

func (h *Handler) listProjects(w http.ResponseWriter, r *http.Request) {
	projects, err := h.svc.ListProjects(r.Context())
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, projects)
}

func (h *Handler) projectRoute(w http.ResponseWriter, r *http.Request, route string) {
	parts := strings.Split(route, "/")
	key := parts[0]
	valid := key != "" && len(parts) <= 3
	if len(parts) >= 2 && parts[1] != "epics" {
		valid = false
	}
	if len(parts) == 3 && parts[2] == "" {
		valid = false
	}
	if !valid {
		writeError(w, http.StatusNotFound, "not_found", "API route not found")
		return
	}
	if err := validateProjectKey(key); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	switch len(parts) {
	case 1:
		project, err := h.svc.GetProject(r.Context(), key)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, project)
	case 2:
		epics, err := h.svc.ListEpics(r.Context(), key)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, epics)
	default:
		slug, err := domain.Slugify(parts[2])
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_request", "epic "+err.Error())
			return
		}
		epic, err := h.svc.GetEpic(r.Context(), key, slug)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, epic)
	}
}

// projectEpic is an epic together with its project's key, for reads that span projects.
type projectEpic struct {
	domain.Epic
	ProjectKey string `json:"project_key"`
}

// listAllEpics returns every project's epics (optionally only those with the
// given status), so a cross-project view needs one request rather than one per project.
func (h *Handler) listAllEpics(w http.ResponseWriter, r *http.Request) {
	status := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	if status != "" && !domain.EpicStatus(status).Valid() {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid epic status")
		return
	}
	projects, err := h.svc.ListProjects(r.Context())
	if err != nil {
		writeServiceError(w, err)
		return
	}
	result := make([]projectEpic, 0)
	for _, project := range projects {
		epics, err := h.svc.ListEpics(r.Context(), project.Key)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		for _, epic := range epics {
			if status == "" || string(epic.Status) == status {
				result = append(result, projectEpic{Epic: epic, ProjectKey: project.Key})
			}
		}
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) listTickets(w http.ResponseWriter, r *http.Request) {
	input, err := ticketListInput(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	tickets, err := h.svc.ListTickets(r.Context(), input)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	if tickets == nil {
		tickets = []domain.Ticket{} // an empty list, not null: a new epic has no tickets
	}
	writeJSON(w, http.StatusOK, tickets)
}

func (h *Handler) ticketRoute(w http.ResponseWriter, r *http.Request, route string) {
	key, suffix, hasSuffix := strings.Cut(route, "/")
	if key == "" || strings.Contains(suffix, "/") || (hasSuffix && suffix != "notes" && suffix != "attachments") {
		writeError(w, http.StatusNotFound, "not_found", "API route not found")
		return
	}
	projectKey := r.URL.Query().Get("project")
	if err := validateProjectKey(projectKey); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if err := validateTicketKey(key); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if suffix == "attachments" {
		h.listAttachments(w, r, projectKey, key)
		return
	}
	if suffix == "notes" {
		notes, err := h.svc.ListTicketNotes(r.Context(), projectKey, key)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		if notes == nil {
			notes = []domain.TicketNote{}
		}
		writeJSON(w, http.StatusOK, notes)
		return
	}
	ticket, err := h.svc.GetTicket(r.Context(), projectKey, key)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ticket)
}

func ticketListInput(r *http.Request) (service.TicketListInput, error) {
	q := r.URL.Query()
	input := service.TicketListInput{
		ProjectKey: q.Get("project"),
		EpicSlug:   q.Get("epic"),
		ParentKey:  q.Get("parent"),
		Status:     q.Get("status"),
		Type:       q.Get("type"),
		Priority:   q.Get("priority"),
		Search:     q.Get("search"),
	}
	if err := validateProjectKey(input.ProjectKey); err != nil {
		return service.TicketListInput{}, err
	}
	if input.EpicSlug != "" {
		if _, err := domain.Slugify(input.EpicSlug); err != nil {
			return service.TicketListInput{}, err
		}
	}
	if !validStatus(input.Status) {
		return service.TicketListInput{}, errors.New("invalid ticket status")
	}
	if !validType(input.Type) {
		return service.TicketListInput{}, errors.New("invalid ticket type")
	}
	if !validPriority(input.Priority) {
		return service.TicketListInput{}, errors.New("invalid ticket priority")
	}
	if raw, present := q["flagged"]; present {
		if len(raw) != 1 {
			return service.TicketListInput{}, errors.New("flagged must be true or false")
		}
		if raw[0] != "true" && raw[0] != "false" {
			return service.TicketListInput{}, errors.New("flagged must be true or false")
		}
		flagged := raw[0] == "true"
		input.Flagged = &flagged
	}
	return input, nil
}

func validateProjectKey(key string) error {
	if strings.TrimSpace(key) == "" {
		return errors.New("project is required")
	}
	return domain.ValidateProjectKey(domain.NormalizeProjectKey(key))
}

func validStatus(value string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	return value == "" || domain.Status(value).Valid()
}

func validType(value string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	return value == "" || domain.TicketType(value).Valid()
}

func validPriority(value string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	return value == "" || domain.Priority(value).Valid()
}

func validateTicketKey(key string) error {
	project, number, found := strings.Cut(strings.ToUpper(strings.TrimSpace(key)), "-")
	if !found || domain.ValidateProjectKey(project) != nil || number == "" {
		return errors.New("ticket key must use the format PROJECT-NUMBER")
	}
	parsed, err := strconv.ParseInt(number, 10, 64)
	if err != nil || parsed <= 0 || strconv.FormatInt(parsed, 10) != number {
		return errors.New("ticket key must use the format PROJECT-NUMBER")
	}
	return nil
}

func writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, sqlite.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, sqlite.ErrConflict), errors.Is(err, sqlite.ErrAlreadyExists):
		writeError(w, http.StatusConflict, "conflict", err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "internal", "internal server error")
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}
