package api

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/somare/karya/internal/domain"
	"github.com/somare/karya/internal/service"
	"github.com/somare/karya/internal/sqlite"
)

// uploadAttachment puts the image in the request body on a ticket. The body
// is not JSON, so it can't go through decodeWrite; it has the same guard of
// its own: same origin, a Content-Type no plain form can send, a size limit.
func (h *Handler) uploadAttachment(w http.ResponseWriter, r *http.Request, key string) {
	if !sameOrigin(r) {
		writeError(w, http.StatusForbidden, "forbidden", "cross-site requests are not permitted")
		return
	}
	if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || !strings.HasPrefix(mediaType, "image/") {
		writeError(w, http.StatusUnsupportedMediaType, "invalid_request", "Content-Type must be an image type")
		return
	}
	projectKey, ok := ticketScope(w, r, key)
	if !ok {
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, domain.MaxAttachmentSize))
	if err != nil {
		if tooLarge := (*http.MaxBytesError)(nil); errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "invalid_request", fmt.Sprintf("an image must be at most %d MB", domain.MaxAttachmentSize>>20))
			return
		}
		badRequest(w, "could not read the image")
		return
	}
	actor := defaultActor
	attachment, err := h.svc.AddAttachment(r.Context(), projectKey, key, r.URL.Query().Get("name"), data, &actor)
	if errors.Is(err, service.ErrInvalidImage) {
		badRequest(w, err.Error())
		return
	}
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, attachment)
}

// serveFile sends a stored image. A file name is never reused, so it can be
// cached for good; "private" keeps it out of Cloudflare's shared cache.
func (h *Handler) serveFile(w http.ResponseWriter, r *http.Request, name string) {
	attachment, file, err := h.svc.OpenAttachment(r.Context(), name)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	defer file.Close()
	header := w.Header()
	header.Set("Content-Type", attachment.MIMEType)
	header.Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": attachment.Name}))
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	header.Set("Cache-Control", "private, max-age=31536000, immutable")
	http.ServeContent(w, r, attachment.Name, attachment.CreatedAt, file)
}

// deleteFile removes an image, the one thing that can be deleted over HTTP.
func (h *Handler) deleteFile(w http.ResponseWriter, r *http.Request, name string) {
	if !sameOrigin(r) {
		writeError(w, http.StatusForbidden, "forbidden", "cross-site requests are not permitted")
		return
	}
	attachment, err := h.svc.DeleteAttachment(r.Context(), name)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, attachment)
}

func (h *Handler) listAttachments(w http.ResponseWriter, r *http.Request, projectKey, key string) {
	list, err := h.svc.ListAttachments(r.Context(), projectKey, key)
	if err != nil {
		if errors.Is(err, sqlite.ErrNotFound) {
			err = fmt.Errorf("ticket: %w", sqlite.ErrNotFound)
		}
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}
