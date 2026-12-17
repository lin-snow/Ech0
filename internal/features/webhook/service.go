package webhook

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"google.golang.org/protobuf/encoding/protojson"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/secret"
)

const (
	webhookNameMax  = 64
	webhookTestTime = 5 * time.Second
)

type urlValidator interface {
	ValidateURL(ctx context.Context, raw string) error
}

// WebhookService owns endpoint validation and the in-memory
// registry swap. It never performs a delivery; the dispatcher does.
type WebhookService struct {
	repo     WebhookStore
	cipher   *secret.Cipher
	registry *Registry
	sender   *Sender
	guard    urlValidator
	now      func() time.Time
}

func NewWebhookService(
	repo WebhookStore,
	cipher *secret.Cipher,
	registry *Registry,
	sender *Sender,
	guard urlValidator,
) *WebhookService {
	if repo == nil || cipher == nil || registry == nil || sender == nil || guard == nil {
		panic("service: incomplete webhook dependencies")
	}
	return &WebhookService{
		repo:     repo,
		cipher:   cipher,
		registry: registry,
		sender:   sender,
		guard:    guard,
		now:      time.Now,
	}
}

type CreateWebhookInput struct {
	Name    string
	URL     string
	Events  []string
	Enabled *bool
}

type UpdateWebhookInput struct {
	Name            string
	URL             string
	Events          []string
	Enabled         bool
	ExpectedVersion *uint64
}

type WebhookTestResult struct {
	OK         bool
	StatusCode int32
	LatencyMS  int64
	Error      string
}

func (s *WebhookService) List(ctx context.Context, actor authz.Actor) ([]entity.Webhook, error) {
	if err := authz.Authorize(actor, authz.WebhookRead, authz.Resource{}); err != nil {
		return nil, err
	}
	items, err := s.repo.List(ctx)
	if err != nil {
		return nil, apierror.Internal(err)
	}
	return items, nil
}

// Get returns one endpoint. The repo lookup bypasses the list view so a
// caller can read the stored values it has to merge into a field-masked write.
func (s *WebhookService) Get(ctx context.Context, actor authz.Actor, id entity.WebhookID) (entity.Webhook, error) {
	if err := authz.Authorize(actor, authz.WebhookRead, authz.Resource{}); err != nil {
		return entity.Webhook{}, err
	}
	hook, err := s.repo.Get(ctx, id)
	if err != nil {
		return entity.Webhook{}, webhookRepoError(err, id)
	}
	return hook, nil
}

func (s *WebhookService) Create(ctx context.Context, actor authz.Actor, in CreateWebhookInput) (entity.Webhook, string, error) {
	if err := authz.Authorize(actor, authz.WebhookCreate, authz.Resource{}); err != nil {
		return entity.Webhook{}, "", err
	}
	name, err := validateWebhookName(in.Name)
	if err != nil {
		return entity.Webhook{}, "", err
	}
	url, err := s.validateURL(ctx, in.URL)
	if err != nil {
		return entity.Webhook{}, "", err
	}
	events, err := validateEvents(in.Events)
	if err != nil {
		return entity.Webhook{}, "", err
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	now := s.now().UTC()
	secretValue, err := GenerateSecret()
	if err != nil {
		return entity.Webhook{}, "", apierror.Internal(err)
	}
	id := entity.NewWebhookID()
	sealed, err := s.cipher.Seal([]byte(secretValue), SecretAAD(id))
	if err != nil {
		return entity.Webhook{}, "", apierror.Internal(err)
	}
	hook := entity.Webhook{
		Mutable: entity.Mutable[entity.WebhookID]{
			Base:      entity.Base[entity.WebhookID]{ID: id, CreatedAt: now},
			UpdatedAt: now,
			Version:   1,
		},
		Name:      name,
		URL:       url,
		Secret:    sealed,
		Events:    events,
		Enabled:   enabled,
		LastError: "",
	}
	if err := s.repo.Create(ctx, hook); err != nil {
		if errors.Is(err, entity.ErrDuplicate) || errors.Is(err, entity.ErrConflict) {
			return entity.Webhook{}, "", apierror.AlreadyExists("webhook", name)
		}
		return entity.Webhook{}, "", webhookRepoError(err, id)
	}
	if err := s.reload(ctx); err != nil {
		return entity.Webhook{}, "", err
	}
	return hook, secretValue, nil
}

func (s *WebhookService) Update(ctx context.Context, actor authz.Actor, id entity.WebhookID, in UpdateWebhookInput) (entity.Webhook, error) {
	if err := authz.Authorize(actor, authz.WebhookUpdate, authz.Resource{}); err != nil {
		return entity.Webhook{}, err
	}
	name, err := validateWebhookName(in.Name)
	if err != nil {
		return entity.Webhook{}, err
	}
	url, err := s.validateURL(ctx, in.URL)
	if err != nil {
		return entity.Webhook{}, err
	}
	events, err := validateEvents(in.Events)
	if err != nil {
		return entity.Webhook{}, err
	}
	current, err := s.repo.Get(ctx, id)
	if err != nil {
		return entity.Webhook{}, webhookRepoError(err, id)
	}
	expected := current.Version
	if in.ExpectedVersion != nil {
		expected = *in.ExpectedVersion
	}
	if expected != current.Version {
		return entity.Webhook{}, apierror.Aborted(apierror.ReasonConflict, "webhook was modified")
	}
	next := current
	next.Name = name
	next.URL = url
	next.Events = events
	next.Enabled = in.Enabled
	next.UpdatedAt = s.now().UTC()
	next.Version = expected
	if err := s.repo.Update(ctx, next); err != nil {
		return entity.Webhook{}, webhookRepoError(err, id)
	}
	next.Version++
	if err := s.reload(ctx); err != nil {
		return entity.Webhook{}, err
	}
	return next, nil
}

func (s *WebhookService) Delete(ctx context.Context, actor authz.Actor, id entity.WebhookID) error {
	if err := authz.Authorize(actor, authz.WebhookDelete, authz.Resource{}); err != nil {
		return err
	}
	if err := s.repo.Delete(ctx, id); err != nil {
		return webhookRepoError(err, id)
	}
	return s.reload(ctx)
}

func (s *WebhookService) Test(ctx context.Context, actor authz.Actor, id entity.WebhookID) (WebhookTestResult, error) {
	if err := authz.Authorize(actor, authz.WebhookTest, authz.Resource{}); err != nil {
		return WebhookTestResult{}, err
	}
	endpoint, ok := s.registry.Get(id)
	if !ok {
		return WebhookTestResult{}, apierror.NotFound("webhook", id.String())
	}
	now := s.now().UTC()
	envelope := TestEnvelope(id.String(), "Ech0 webhook test", now)
	body, err := protojson.Marshal(envelope)
	if err != nil {
		return WebhookTestResult{}, apierror.Internal(err)
	}
	ctx, cancel := context.WithTimeout(ctx, webhookTestTime)
	defer cancel()
	result := s.sender.Send(ctx, endpoint, envelope.Id, envelope.Type, body)
	return WebhookTestResult{
		OK:         result.OK(),
		StatusCode: int32(result.StatusCode),
		LatencyMS:  result.Latency.Milliseconds(),
		Error:      result.ErrorString(),
	}, nil
}

func (s *WebhookService) RotateSecret(ctx context.Context, actor authz.Actor, id entity.WebhookID) (string, error) {
	if err := authz.Authorize(actor, authz.WebhookRotateSecret, authz.Resource{}); err != nil {
		return "", err
	}
	current, err := s.repo.Get(ctx, id)
	if err != nil {
		return "", webhookRepoError(err, id)
	}
	secretValue, err := GenerateSecret()
	if err != nil {
		return "", apierror.Internal(err)
	}
	sealed, err := s.cipher.Seal([]byte(secretValue), SecretAAD(id))
	if err != nil {
		return "", apierror.Internal(err)
	}
	if err := s.repo.SetSecret(ctx, id, current.Version, sealed, s.now().UTC()); err != nil {
		return "", webhookRepoError(err, id)
	}
	if err := s.reload(ctx); err != nil {
		return "", err
	}
	return secretValue, nil
}

func (s *WebhookService) reload(ctx context.Context) error {
	rows, err := s.repo.List(ctx)
	if err != nil {
		return apierror.Internal(err)
	}
	endpoints, err := Build(rows, s.cipher)
	if err != nil {
		return apierror.Internal(err)
	}
	s.registry.Replace(endpoints)
	return nil
}

func (s *WebhookService) validateURL(ctx context.Context, raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", apierror.InvalidField("url", "must not be empty")
	}
	if err := s.guard.ValidateURL(ctx, raw); err != nil {
		return "", apierror.InvalidField("url", err.Error())
	}
	return raw, nil
}

func validateWebhookName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", apierror.InvalidField("name", "must not be empty")
	}
	if utf8.RuneCountInString(name) > webhookNameMax {
		return "", apierror.InvalidField("name", "must be at most 64 characters")
	}
	return name, nil
}

func validateEvents(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, apierror.InvalidField("events", "must not be empty; disable the endpoint instead")
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, eventType := range raw {
		if !Valid(eventType) {
			return nil, apierror.InvalidField("events", fmt.Sprintf("unknown event type %q", eventType))
		}
		if _, ok := seen[eventType]; ok {
			continue
		}
		seen[eventType] = struct{}{}
		out = append(out, eventType)
	}
	return out, nil
}

func webhookRepoError(err error, id entity.WebhookID) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, entity.ErrNotFound):
		return apierror.NotFound("webhook", id.String())
	case errors.Is(err, entity.ErrDuplicate):
		return apierror.AlreadyExists("webhook", id.String())
	case errors.Is(err, entity.ErrConflict):
		return apierror.Aborted(apierror.ReasonConflict, "webhook was modified")
	default:
		slog.Warn("webhook: repository", "webhook_id", id.String(), "error", err)
		return apierror.Internal(err)
	}
}
