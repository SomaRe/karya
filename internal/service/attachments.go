package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/somare/karya/internal/domain"
	"github.com/somare/karya/internal/sqlite"
)

// ErrInvalidImage reports data that can't be attached: too large, or not an accepted image.
var ErrInvalidImage = errors.New("invalid image")

// imageTypes maps the accepted image types to their file extension. SVG is
// left out on purpose: it can carry scripts.
var imageTypes = map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "image/webp": ".webp", "image/gif": ".gif"}

// CheckImage validates an image and its name, and returns the name it will
// have and its type, which is read from the data rather than the name.
func CheckImage(name string, data []byte) (cleanName, mimeType string, err error) {
	cleanName, err = domain.AttachmentName(name)
	if err != nil {
		return "", "", fmt.Errorf("%w: %w", ErrInvalidImage, err)
	}
	if len(data) > domain.MaxAttachmentSize {
		return "", "", fmt.Errorf("%w: %s is larger than %d MB", ErrInvalidImage, cleanName, domain.MaxAttachmentSize>>20)
	}
	mimeType = http.DetectContentType(data)
	if imageTypes[mimeType] == "" {
		return "", "", fmt.Errorf("%w: %s is not a PNG, JPEG, WebP or GIF image", ErrInvalidImage, cleanName)
	}
	return cleanName, mimeType, nil
}

// AddAttachment puts an image on a ticket. Like a note, it doesn't change the
// ticket's revision.
func (s *Service) AddAttachment(ctx context.Context, projectKey, key, name string, data []byte, actor *string) (domain.Attachment, error) {
	name, mimeType, err := CheckImage(name, data)
	if err != nil {
		return domain.Attachment{}, err
	}
	ticket, err := s.GetTicket(ctx, projectKey, key)
	if err != nil {
		return domain.Attachment{}, err
	}
	if actor != nil {
		if trimmed := strings.TrimSpace(*actor); trimmed == "" {
			actor = nil
		} else {
			actor = &trimmed
		}
	}
	random := make([]byte, 8)
	if _, err := rand.Read(random); err != nil {
		return domain.Attachment{}, fmt.Errorf("name image file: %w", err)
	}
	file := ticket.Key + "-" + hex.EncodeToString(random) + imageTypes[mimeType]
	if err := s.writeFile(file, data); err != nil {
		return domain.Attachment{}, err
	}
	created, err := s.store.AddAttachment(ctx, ticket.ProjectID, ticket.Key, domain.Attachment{Name: name, File: file, MIMEType: mimeType, Size: int64(len(data)), Actor: actor})
	if err != nil {
		_ = os.Remove(s.AttachmentPath(file))
		if errors.Is(err, sqlite.ErrAlreadyExists) {
			return domain.Attachment{}, fmt.Errorf("%s already has an image named %s; use another name: %w", ticket.Key, name, sqlite.ErrAlreadyExists)
		}
		return domain.Attachment{}, err
	}
	return created, nil
}

// writeFile stores data under a name that is complete or absent, never partial.
func (s *Service) writeFile(file string, data []byte) error {
	dir := s.store.FilesDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create image folder: %w", err)
	}
	temp, err := os.CreateTemp(dir, ".upload-*") // mode 0600
	if err != nil {
		return fmt.Errorf("store image: %w", err)
	}
	_, err = temp.Write(data)
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(temp.Name(), s.AttachmentPath(file))
	}
	if err != nil {
		_ = os.Remove(temp.Name())
		return fmt.Errorf("store image: %w", err)
	}
	return nil
}

// AttachmentPath is where a stored image file is on disk.
func (s *Service) AttachmentPath(file string) string {
	return filepath.Join(s.store.FilesDir(), file)
}

// ListAttachments lists a ticket's images, oldest first.
func (s *Service) ListAttachments(ctx context.Context, projectKey, key string) ([]domain.Attachment, error) {
	project, err := s.GetProject(ctx, projectKey)
	if err != nil {
		return nil, err
	}
	return s.store.ListAttachments(ctx, project.ID, normalizeTicketKey(key))
}

// FindAttachment returns a ticket's image by name.
func (s *Service) FindAttachment(ctx context.Context, projectKey, key, name string) (domain.Attachment, error) {
	list, err := s.ListAttachments(ctx, projectKey, key)
	if err != nil {
		return domain.Attachment{}, err
	}
	for _, a := range list {
		if a.Name == strings.TrimSpace(name) {
			return a, nil
		}
	}
	return domain.Attachment{}, fmt.Errorf("image %q on %s: %w", name, normalizeTicketKey(key), sqlite.ErrNotFound)
}

// OpenAttachment opens a stored image by file name. Only files recorded in the
// database are opened, so file can't name anything else on disk.
func (s *Service) OpenAttachment(ctx context.Context, file string) (domain.Attachment, *os.File, error) {
	a, err := s.store.GetAttachment(ctx, file)
	if err != nil {
		return domain.Attachment{}, nil, err
	}
	f, err := os.Open(s.AttachmentPath(a.File))
	if errors.Is(err, os.ErrNotExist) {
		return domain.Attachment{}, nil, fmt.Errorf("image file %s: %w", a.File, sqlite.ErrNotFound)
	}
	if err != nil {
		return domain.Attachment{}, nil, fmt.Errorf("open image: %w", err)
	}
	return a, f, nil
}

// DeleteAttachment removes an image and its file.
func (s *Service) DeleteAttachment(ctx context.Context, file string) (domain.Attachment, error) {
	a, err := s.store.GetAttachment(ctx, file)
	if err != nil {
		return domain.Attachment{}, err
	}
	if err := s.store.DeleteAttachment(ctx, a.File); err != nil {
		return domain.Attachment{}, err
	}
	if err := os.Remove(s.AttachmentPath(a.File)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return domain.Attachment{}, fmt.Errorf("remove image file: %w", err)
	}
	return a, nil
}
