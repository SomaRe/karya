// Package service provides Karya's application-level, key-based operations.
package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/somare/karya/internal/domain"
	"github.com/somare/karya/internal/sqlite"
)

var ErrNoProjectContext = errors.New("no project context")

// Service coordinates domain validation with SQLite persistence.
type Service struct {
	store *sqlite.Store
}

// New creates a Service backed by store.
func New(store *sqlite.Store) *Service {
	return &Service{store: store}
}

// ChangeMarker returns a string that differs after any change to the data,
// whoever made it.
func (s *Service) ChangeMarker(ctx context.Context) (string, error) {
	return s.store.ChangeMarker(ctx)
}

func (s *Service) CreateProject(ctx context.Context, key, name string) (domain.Project, error) {
	project := domain.Project{Key: domain.NormalizeProjectKey(key), Name: domain.NormalizeName(name)}
	if err := project.Validate(); err != nil {
		return domain.Project{}, err
	}
	return s.store.CreateProject(ctx, project)
}

func (s *Service) ListProjects(ctx context.Context) ([]domain.Project, error) {
	return s.store.ListProjects(ctx)
}

func (s *Service) GetProject(ctx context.Context, key string) (domain.Project, error) {
	key, err := normalizeProjectKey(key)
	if err != nil {
		return domain.Project{}, err
	}
	return s.store.GetProject(ctx, key)
}

// UpdateProject changes a project's status and note. At least one must be set.
// Changing the status without a note clears the previous status's note.
func (s *Service) UpdateProject(ctx context.Context, key string, status, note *string) (domain.Project, error) {
	key, err := normalizeProjectKey(key)
	if err != nil {
		return domain.Project{}, err
	}
	if status == nil && note == nil {
		return domain.Project{}, errors.New("project update requires a status or a note")
	}
	var update sqlite.ProjectUpdate
	if status != nil {
		parsed, err := domain.ParseProjectStatus(*status)
		if err != nil {
			return domain.Project{}, err
		}
		update.Status = &parsed
	}
	if note != nil {
		trimmed := strings.TrimSpace(*note)
		update.StatusNote = &trimmed
	}
	return s.store.UpdateProject(ctx, key, update)
}

func (s *Service) DeleteProject(ctx context.Context, key string) error {
	key, err := normalizeProjectKey(key)
	if err != nil {
		return err
	}
	return s.store.DeleteProject(ctx, key)
}

func (s *Service) UseProject(ctx context.Context, key, path string) (domain.ProjectContext, error) {
	project, err := s.GetProject(ctx, key)
	if err != nil {
		return domain.ProjectContext{}, err
	}
	canonicalPath, err := canonicalDirectory(path)
	if err != nil {
		return domain.ProjectContext{}, err
	}
	projectContext := domain.ProjectContext{ProjectID: project.ID, ProjectKey: project.Key, Path: canonicalPath}
	if err := s.store.SetProjectContext(ctx, projectContext); err != nil {
		return domain.ProjectContext{}, err
	}
	return projectContext, nil
}

func (s *Service) ResolveProject(ctx context.Context, path string) (domain.ProjectContext, error) {
	canonicalPath, err := canonicalDirectory(path)
	if err != nil {
		return domain.ProjectContext{}, err
	}
	for candidate := canonicalPath; ; candidate = filepath.Dir(candidate) {
		projectContext, err := s.store.GetProjectContext(ctx, candidate)
		if err == nil {
			return projectContext, nil
		}
		if !errors.Is(err, sqlite.ErrNotFound) {
			return domain.ProjectContext{}, err
		}
		if parent := filepath.Dir(candidate); parent == candidate {
			break
		}
	}
	return domain.ProjectContext{}, ErrNoProjectContext
}

// ErrEpicRequired is returned when a ticket is created without an epic. Its
// message is wrapped with the project's open epic slugs.
var ErrEpicRequired = errors.New("epic is required")

// CreateEpic adds an open epic to a project. The slug defaults to one derived
// from the name; the misc slug is reserved (sqlite.ErrEpicReserved).
func (s *Service) CreateEpic(ctx context.Context, projectKey, name, slug, description string) (domain.Epic, error) {
	project, err := s.GetProject(ctx, projectKey)
	if err != nil {
		return domain.Epic{}, err
	}
	if slug != "" {
		slug, err = domain.Slugify(slug)
		if err != nil {
			return domain.Epic{}, err
		}
	}

	epic := domain.Epic{ProjectID: project.ID, Name: domain.NormalizeName(name), Slug: slug, Description: description, Status: domain.EpicStatusOpen}
	if err := epic.Normalize(); err != nil {
		return domain.Epic{}, err
	}
	if err := epic.Validate(); err != nil {
		return domain.Epic{}, err
	}
	return s.store.CreateEpic(ctx, epic)
}

// ListEpics returns a project's epics ordered by slug, each with progress.
func (s *Service) ListEpics(ctx context.Context, projectKey string) ([]domain.Epic, error) {
	project, err := s.GetProject(ctx, projectKey)
	if err != nil {
		return nil, err
	}
	return s.store.ListEpics(ctx, project.ID)
}

// GetEpic returns one epic with progress.
func (s *Service) GetEpic(ctx context.Context, projectKey, slug string) (domain.Epic, error) {
	project, err := s.GetProject(ctx, projectKey)
	if err != nil {
		return domain.Epic{}, err
	}
	slug, err = normalizeSlug(slug)
	if err != nil {
		return domain.Epic{}, err
	}
	return s.store.GetEpic(ctx, project.ID, slug)
}

// EpicUpdateInput lists the epic fields UpdateEpic may change. At least one
// must be set. Status may be open or done.
type EpicUpdateInput struct {
	ProjectKey, Slug string
	Name             *string
	Description      *string
	Status           *domain.EpicStatus
}

// UpdateEpic changes an epic's name, description or status (no revision).
func (s *Service) UpdateEpic(ctx context.Context, input EpicUpdateInput) (domain.Epic, error) {
	project, err := s.GetProject(ctx, input.ProjectKey)
	if err != nil {
		return domain.Epic{}, err
	}
	if input.Name == nil && input.Description == nil && input.Status == nil {
		return domain.Epic{}, errors.New("epic update requires at least one of name, description or status")
	}
	slug, err := normalizeSlug(input.Slug)
	if err != nil {
		return domain.Epic{}, err
	}
	update := sqlite.EpicUpdate{Description: input.Description}
	if input.Name != nil {
		name := domain.NormalizeName(*input.Name)
		if name == "" {
			return domain.Epic{}, errors.New("epic name is required")
		}
		update.Name = &name
	}
	if input.Status != nil {
		status := domain.EpicStatus(strings.ToLower(strings.TrimSpace(string(*input.Status))))
		if !status.Valid() {
			return domain.Epic{}, fmt.Errorf("invalid epic status %q", status)
		}
		update.Status = &status
	}
	return s.store.UpdateEpic(ctx, project.ID, slug, update)
}

// DeleteEpic removes an epic that has no tickets; misc cannot be deleted.
func (s *Service) DeleteEpic(ctx context.Context, projectKey, slug string) error {
	project, err := s.GetProject(ctx, projectKey)
	if err != nil {
		return err
	}
	slug, err = normalizeSlug(slug)
	if err != nil {
		return err
	}
	return s.store.DeleteEpic(ctx, project.ID, slug)
}

// openEpicSlugs lists the slugs of a project's open epics, for error messages.
func (s *Service) openEpicSlugs(ctx context.Context, projectID int64) string {
	epics, err := s.store.ListEpics(ctx, projectID)
	if err != nil {
		return ""
	}
	slugs := make([]string, 0, len(epics))
	for _, epic := range epics {
		if epic.Status == domain.EpicStatusOpen {
			slugs = append(slugs, epic.Slug)
		}
	}
	return strings.Join(slugs, ", ")
}

type TicketCreateInput struct {
	ProjectKey, EpicSlug, ParentKey, Title, Description string
	Type                                                domain.TicketType
	Priority                                            domain.Priority
}

func (s *Service) CreateTicket(ctx context.Context, input TicketCreateInput) (domain.Ticket, error) {
	project, err := s.GetProject(ctx, input.ProjectKey)
	if err != nil {
		return domain.Ticket{}, err
	}

	ticketType := normalizeTicketType(input.Type)
	if ticketType == "" {
		ticketType = domain.TicketTypeTask
	}
	priority := normalizePriority(input.Priority)
	if priority == "" {
		priority = domain.PriorityMedium
	}
	if err := validateTicketFields(domain.NormalizeName(input.Title), ticketType, priority); err != nil {
		return domain.Ticket{}, err
	}

	if strings.TrimSpace(input.EpicSlug) == "" {
		return domain.Ticket{}, fmt.Errorf("%w: pass one of the project's open epics (%s)", ErrEpicRequired, s.openEpicSlugs(ctx, project.ID))
	}
	slug, err := normalizeSlug(input.EpicSlug)
	if err != nil {
		return domain.Ticket{}, err
	}
	epic, err := s.store.GetEpic(ctx, project.ID, slug)
	if err != nil {
		return domain.Ticket{}, err
	}
	var parentID *int64
	if strings.TrimSpace(input.ParentKey) != "" {
		parent, err := s.store.GetTicket(ctx, project.ID, normalizeTicketKey(input.ParentKey))
		if err != nil {
			return domain.Ticket{}, fmt.Errorf("parent ticket: %w", err)
		}
		parentID = &parent.ID
	}
	return s.store.CreateTicket(ctx, project, epic.ID, parentID, domain.NormalizeName(input.Title), input.Description, ticketType, priority)
}

type TicketListInput struct {
	ProjectKey, EpicSlug, ParentKey, Status, Type, Priority, Search string
	Flagged                                                         *bool
}

func (s *Service) ListTickets(ctx context.Context, input TicketListInput) ([]domain.Ticket, error) {
	project, err := s.GetProject(ctx, input.ProjectKey)
	if err != nil {
		return nil, err
	}
	filter := sqlite.TicketFilter{
		Status:   normalizeStatus(domain.Status(input.Status)),
		Type:     normalizeTicketType(domain.TicketType(input.Type)),
		Priority: normalizePriority(domain.Priority(input.Priority)),
		Search:   strings.TrimSpace(input.Search),
		Flagged:  input.Flagged,
	}
	if filter.Status != "" && !filter.Status.Valid() {
		return nil, fmt.Errorf("invalid ticket status %q", filter.Status)
	}
	if filter.Type != "" && !filter.Type.Valid() {
		return nil, fmt.Errorf("invalid ticket type %q", filter.Type)
	}
	if filter.Priority != "" && !filter.Priority.Valid() {
		return nil, fmt.Errorf("invalid ticket priority %q", filter.Priority)
	}
	if input.EpicSlug != "" {
		filter.EpicSlug, err = normalizeSlug(input.EpicSlug)
		if err != nil {
			return nil, err
		}
	}
	if strings.TrimSpace(input.ParentKey) != "" {
		filter.ParentKey = normalizeTicketKey(input.ParentKey)
	}
	return s.store.ListTickets(ctx, project.ID, filter)
}

func (s *Service) GetTicket(ctx context.Context, projectKey, key string) (domain.Ticket, error) {
	project, err := s.GetProject(ctx, projectKey)
	if err != nil {
		return domain.Ticket{}, err
	}
	return s.store.GetTicket(ctx, project.ID, normalizeTicketKey(key))
}

func (s *Service) DeleteTicket(ctx context.Context, projectKey, key string) error {
	project, err := s.GetProject(ctx, projectKey)
	if err != nil {
		return err
	}
	key = normalizeTicketKey(key)
	images, err := s.store.ListAttachments(ctx, project.ID, key)
	if err != nil {
		return err
	}
	if err := s.store.DeleteTicket(ctx, project.ID, key); err != nil {
		return err
	}
	// The records went with the ticket; a file that can't be removed is only clutter.
	for _, image := range images {
		_ = os.Remove(s.AttachmentPath(image.File))
	}
	return nil
}

type TicketUpdateInput struct {
	ProjectKey, Key    string
	Title, Description *string
	EpicSlug           *string
	Type               *domain.TicketType
	Status             *domain.Status
	Reason             *string
	Priority           *domain.Priority
	Flagged            *bool
	Revision           *int64
}

func (s *Service) UpdateTicket(ctx context.Context, input TicketUpdateInput) (domain.Ticket, error) {
	project, err := s.GetProject(ctx, input.ProjectKey)
	if err != nil {
		return domain.Ticket{}, err
	}
	if input.Title == nil && input.Description == nil && input.EpicSlug == nil && input.Type == nil && input.Status == nil && input.Reason == nil && input.Priority == nil && input.Flagged == nil {
		return domain.Ticket{}, errors.New("ticket update requires at least one mutable field")
	}
	if input.Revision != nil && *input.Revision < 1 {
		return domain.Ticket{}, errors.New("ticket revision must be positive")
	}
	if input.EpicSlug != nil && input.Revision == nil {
		return domain.Ticket{}, errors.New("ticket revision is required when moving an epic")
	}

	ticket, err := s.store.GetTicket(ctx, project.ID, normalizeTicketKey(input.Key))
	if err != nil {
		return domain.Ticket{}, err
	}
	if input.Title != nil {
		ticket.Title = domain.NormalizeName(*input.Title)
		if ticket.Title == "" {
			return domain.Ticket{}, errors.New("ticket title is required")
		}
	}
	if input.Description != nil {
		ticket.Description = *input.Description
	}
	if input.EpicSlug != nil {
		if strings.TrimSpace(*input.EpicSlug) == "" {
			return domain.Ticket{}, fmt.Errorf("%w: a ticket cannot be left without an epic; pass one of the project's open epics (%s)", ErrEpicRequired, s.openEpicSlugs(ctx, project.ID))
		}
		slug, err := normalizeSlug(*input.EpicSlug)
		if err != nil {
			return domain.Ticket{}, err
		}
		epic, err := s.store.GetEpic(ctx, project.ID, slug)
		if err != nil {
			return domain.Ticket{}, err
		}
		ticket.EpicID = epic.ID
	}
	if input.Type != nil {
		ticket.Type = normalizeTicketType(*input.Type)
		if !ticket.Type.Valid() {
			return domain.Ticket{}, fmt.Errorf("invalid ticket type %q", ticket.Type)
		}
	}
	if input.Status != nil {
		ticket.Status = normalizeStatus(*input.Status)
		if !ticket.Status.Valid() {
			return domain.Ticket{}, fmt.Errorf("invalid ticket status %q", ticket.Status)
		}
		if ticket.Status == domain.StatusCancelled {
			if input.Reason == nil || strings.TrimSpace(*input.Reason) == "" {
				return domain.Ticket{}, errors.New("cancellation reason is required when status is cancelled")
			}
			reason := strings.TrimSpace(*input.Reason)
			ticket.CancellationReason = &reason
		} else {
			if input.Reason != nil {
				return domain.Ticket{}, errors.New("cancellation reason is only valid when setting status to cancelled")
			}
			ticket.CancellationReason = nil
		}
	} else if input.Reason != nil {
		return domain.Ticket{}, errors.New("cancellation reason requires status cancelled")
	}
	if input.Priority != nil {
		ticket.Priority = normalizePriority(*input.Priority)
		if !ticket.Priority.Valid() {
			return domain.Ticket{}, fmt.Errorf("invalid ticket priority %q", ticket.Priority)
		}
	}
	if input.Flagged != nil {
		ticket.Flagged = *input.Flagged
	}
	return s.store.UpdateTicket(ctx, ticket, input.Revision)
}

func (s *Service) AddTicketNote(ctx context.Context, projectKey, key, body string, actor *string) (domain.TicketNote, error) {
	project, err := s.GetProject(ctx, projectKey)
	if err != nil {
		return domain.TicketNote{}, err
	}
	note := domain.TicketNote{TicketID: 1, Kind: domain.NoteKindNote, Body: body, Actor: actor, CreatedAt: time.Now().UTC()}
	note.Normalize()
	if err := note.Validate(); err != nil {
		return domain.TicketNote{}, err
	}
	return s.store.AddTicketNote(ctx, project.ID, normalizeTicketKey(key), note)
}

func (s *Service) ListTicketNotes(ctx context.Context, projectKey, key string) ([]domain.TicketNote, error) {
	project, err := s.GetProject(ctx, projectKey)
	if err != nil {
		return nil, err
	}
	return s.store.ListTicketNotes(ctx, project.ID, normalizeTicketKey(key))
}

func normalizeProjectKey(key string) (string, error) {
	key = domain.NormalizeProjectKey(key)
	if err := domain.ValidateProjectKey(key); err != nil {
		return "", err
	}
	return key, nil
}

func normalizeSlug(slug string) (string, error) {
	return domain.Slugify(slug)
}

func normalizeTicketKey(key string) string {
	return strings.ToUpper(strings.TrimSpace(key))
}

func normalizeTicketType(ticketType domain.TicketType) domain.TicketType {
	return domain.TicketType(strings.ToLower(strings.TrimSpace(string(ticketType))))
}

func normalizeStatus(status domain.Status) domain.Status {
	return domain.Status(strings.ToLower(strings.TrimSpace(string(status))))
}

func normalizePriority(priority domain.Priority) domain.Priority {
	return domain.Priority(strings.ToLower(strings.TrimSpace(string(priority))))
}

func validateTicketFields(title string, ticketType domain.TicketType, priority domain.Priority) error {
	if title == "" {
		return errors.New("ticket title is required")
	}
	if !ticketType.Valid() {
		return fmt.Errorf("invalid ticket type %q", ticketType)
	}
	if !priority.Valid() {
		return fmt.Errorf("invalid ticket priority %q", priority)
	}
	return nil
}

func canonicalDirectory(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("project context path is required")
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve project context path: %w", err)
	}
	canonicalPath, err := filepath.EvalSymlinks(absPath)
	if err != nil {
		return "", fmt.Errorf("resolve project context path: %w", err)
	}
	info, err := os.Stat(canonicalPath)
	if err != nil {
		return "", fmt.Errorf("stat project context path: %w", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("project context path %q is not a directory", canonicalPath)
	}
	return filepath.Clean(canonicalPath), nil
}
