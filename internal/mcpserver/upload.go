package mcpserver

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/somare/karya/internal/domain"
	"github.com/somare/karya/internal/service"
	"github.com/somare/karya/internal/sqlite"
)

// An agent can't send an image as a tool argument: it would have to write the
// whole file out as text. So upload_attachment hands it a single-use address,
// and the agent sends the file there with curl.

const (
	uploadPath  = "/upload/"
	uploadTTL   = 15 * time.Minute
	maxUploads  = 200
	baseURLName = "Karya-Base-Url"
	// maxViewSize bounds the image get_attachment returns; models refuse larger ones.
	maxViewSize = 3_500_000
)

type upload struct {
	project, key, name, actor string
	expires                   time.Time
}

type uploads struct {
	svc     *service.Service
	mu      sync.Mutex
	pending map[string]upload
}

func newUploads(svc *service.Service) *uploads {
	return &uploads{svc: svc, pending: map[string]upload{}}
}

// open returns the token of a new upload address.
func (u *uploads) open(up upload) (string, error) {
	random := make([]byte, 24)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	token := hex.EncodeToString(random)
	u.mu.Lock()
	defer u.mu.Unlock()
	now := time.Now()
	for t, p := range u.pending {
		if now.After(p.expires) {
			delete(u.pending, t)
		}
	}
	if len(u.pending) >= maxUploads {
		return "", errors.New("too many uploads are waiting; use or let expire the ones already open")
	}
	up.expires = now.Add(uploadTTL)
	u.pending[token] = up
	return token, nil
}

// ServeHTTP receives the image for an address made by open. The address is its
// own credential: unguessable, short-lived, and used up by a successful upload.
func (u *uploads) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	fail := func(status int, message string) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
	}
	if r.Method != http.MethodPost && r.Method != http.MethodPut {
		w.Header().Set("Allow", "POST, PUT")
		fail(http.StatusMethodNotAllowed, "send the image with POST")
		return
	}
	token := strings.TrimPrefix(r.URL.Path, uploadPath)
	u.mu.Lock()
	up, ok := u.pending[token]
	u.mu.Unlock()
	if !ok || time.Now().After(up.expires) {
		fail(http.StatusNotFound, "this upload address is unknown, used or expired; ask upload_attachment for a new one")
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, domain.MaxAttachmentSize))
	if err != nil {
		if tooLarge := (*http.MaxBytesError)(nil); errors.As(err, &tooLarge) {
			fail(http.StatusRequestEntityTooLarge, fmt.Sprintf("an image must be at most %d MB", domain.MaxAttachmentSize>>20))
			return
		}
		fail(http.StatusBadRequest, "could not read the image")
		return
	}
	attachment, err := u.svc.AddAttachment(r.Context(), up.project, up.key, up.name, data, &up.actor)
	switch {
	case errors.Is(err, service.ErrInvalidImage):
		fail(http.StatusBadRequest, err.Error())
		return
	case errors.Is(err, sqlite.ErrAlreadyExists):
		fail(http.StatusConflict, err.Error())
		return
	case errors.Is(err, sqlite.ErrNotFound):
		fail(http.StatusNotFound, err.Error())
		return
	case err != nil:
		fail(http.StatusInternalServerError, "could not store the image")
		return
	}
	u.mu.Lock()
	delete(u.pending, token)
	u.mu.Unlock()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(attachment)
}

// withBaseURL tells the tools which address the client reached Karya at, so an
// upload address works from the client's device.
func withBaseURL(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scheme := "http"
		if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
			scheme = "https"
		}
		r.Header.Set(baseURLName, scheme+"://"+r.Host)
		next.ServeHTTP(w, r)
	})
}

type uploadAttachmentInput struct {
	Key     string `json:"key" jsonschema:"ticket key"`
	Project string `json:"project,omitempty" jsonschema:"project key; defaults to the ticket key's prefix"`
	Name    string `json:"name" jsonschema:"image name, e.g. login-bug.png; unique within the ticket"`
	Actor   string `json:"actor,omitempty" jsonschema:"who is adding it, e.g. claude-laptop"`
}

func (t tools) uploadAttachment(ctx context.Context, req *mcp.CallToolRequest, in uploadAttachmentInput) (*mcp.CallToolResult, any, error) {
	project := projectFor(in.Project, in.Key)
	name, err := domain.AttachmentName(in.Name)
	if err != nil {
		return nil, nil, err
	}
	if _, err := t.svc.FindAttachment(ctx, project, in.Key, name); err == nil {
		return nil, nil, fmt.Errorf("%s already has an image named %s; use another name", in.Key, name)
	} else if _, ticketErr := t.svc.GetTicket(ctx, project, in.Key); ticketErr != nil {
		return nil, nil, ticketErr
	}
	base := ""
	if req != nil && req.Extra != nil {
		base = req.Extra.Header.Get(baseURLName)
	}
	if base == "" {
		return nil, nil, errors.New("uploads are not available on this connection")
	}
	token, err := t.uploads.open(upload{project: project, key: in.Key, name: name, actor: in.Actor})
	if err != nil {
		return nil, nil, err
	}
	address := base + uploadPath + token
	return result(map[string]string{
		"command":    "curl -sS --fail-with-body --data-binary @FILE '" + address + "'",
		"next":       "Run the command with FILE replaced by the path of the image. The address works once, for 15 minutes.",
		"markdown":   domain.AttachmentMarkdown(name),
		"name":       name,
		"upload_url": address,
	}, nil)
}

type attachmentRef struct {
	Key     string `json:"key" jsonschema:"ticket key"`
	Project string `json:"project,omitempty" jsonschema:"project key; defaults to the ticket key's prefix"`
	Name    string `json:"name" jsonschema:"image name, as listed by get_ticket"`
}

func (t tools) getAttachment(ctx context.Context, _ *mcp.CallToolRequest, in attachmentRef) (*mcp.CallToolResult, any, error) {
	found, err := t.svc.FindAttachment(ctx, projectFor(in.Project, in.Key), in.Key, in.Name)
	if err != nil {
		return nil, nil, err
	}
	if found.Size > maxViewSize {
		return nil, nil, fmt.Errorf("%s is %.1f MB, too large to show here", found.Name, float64(found.Size)/1e6)
	}
	_, file, err := t.svc.OpenAttachment(ctx, found.File)
	if err != nil {
		return nil, nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		return nil, nil, fmt.Errorf("read image: %w", err)
	}
	return &mcp.CallToolResult{Content: []mcp.Content{
		&mcp.TextContent{Text: fmt.Sprintf("%s on %s (%s, %d bytes)", found.Name, in.Key, found.MIMEType, found.Size)},
		&mcp.ImageContent{Data: data, MIMEType: found.MIMEType},
	}}, nil, nil
}
