package api

import (
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"net/url"
	"strings"

	"github.com/somare/karya/internal/domain"
	"github.com/somare/karya/internal/service"
	"github.com/somare/karya/internal/sqlite"
)

// maxWriteBody bounds request bodies; a status change is a few dozen bytes.
const maxWriteBody = 16 << 10

// ticketStatusPatch is the only write the web UI makes so far: a revision-checked
// status change. Unknown fields are rejected, so widening it is a deliberate change.
type ticketStatusPatch struct {
	Revision *int64  `json:"revision"`
	Status   *string `json:"status"`
	Reason   *string `json:"reason"`
}

// isTicketPath reports whether path is /api/v1/tickets/{key} (no sub-resource).
func isTicketPath(path string) bool {
	rest, ok := strings.CutPrefix(strings.TrimSuffix(path, "/"), "/api/v1/tickets/")
	return ok && rest != "" && !strings.Contains(rest, "/")
}

func (h *Handler) patchTicket(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		writeError(w, http.StatusForbidden, "forbidden", "cross-site requests are not permitted")
		return
	}
	if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "invalid_request", "Content-Type must be application/json")
		return
	}

	key := strings.TrimPrefix(strings.TrimSuffix(r.URL.Path, "/"), "/api/v1/tickets/")
	projectKey := r.URL.Query().Get("project")
	if err := validateProjectKey(projectKey); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if err := validateTicketKey(key); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}

	var patch ticketStatusPatch
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxWriteBody))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&patch); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "body must be a JSON object with revision, status and optional reason")
		return
	}
	if decoder.More() {
		writeError(w, http.StatusBadRequest, "invalid_request", "body must contain a single JSON object")
		return
	}

	// Validate here so that whatever the service still rejects is a real server error.
	if patch.Revision == nil || *patch.Revision < 1 {
		writeError(w, http.StatusBadRequest, "invalid_request", "revision is required; read the ticket first")
		return
	}
	if patch.Status == nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "status is required")
		return
	}
	status := domain.Status(strings.ToLower(strings.TrimSpace(*patch.Status)))
	if !status.Valid() {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid ticket status")
		return
	}
	var reason *string
	if patch.Reason != nil && strings.TrimSpace(*patch.Reason) != "" {
		value := strings.TrimSpace(*patch.Reason)
		reason = &value
	}
	if status == domain.StatusCancelled && reason == nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "a reason is required to cancel a ticket")
		return
	}
	if status != domain.StatusCancelled && reason != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "a reason is only accepted when cancelling")
		return
	}

	ticket, err := h.svc.UpdateTicket(r.Context(), service.TicketUpdateInput{
		ProjectKey: projectKey,
		Key:        key,
		Status:     &status,
		Reason:     reason,
		Revision:   patch.Revision,
	})
	if err != nil {
		if errors.Is(err, sqlite.ErrConflict) {
			writeError(w, http.StatusConflict, "conflict", "the ticket changed since it was read; reload and try again")
			return
		}
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ticket)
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
