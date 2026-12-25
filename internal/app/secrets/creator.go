// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const maxSecretBytes = 32 * 1024

// SaveLimit is how long an admitted save can take.
const SaveLimit = time.Minute

// ErrTypeUnavailable means that no provider is configured for the secret's type.
var ErrTypeUnavailable = errors.New("type-unavailable")

// Reasons why a server can create no secrets. Each wraps port.ErrSecretStoreUnavailable.
var (
	// ErrPostgres means that the server uses PostgreSQL.
	ErrPostgres = fmt.Errorf("%w: the database is PostgreSQL", port.ErrSecretStoreUnavailable)
	// ErrMemoryDatabase means that the server's database is only in memory.
	ErrMemoryDatabase = fmt.Errorf("%w: the database is in memory", port.ErrSecretStoreUnavailable)
	// ErrOpenFolder means that another user can change the data folder or one above it.
	ErrOpenFolder = fmt.Errorf(
		"%w: another user can change the folder", port.ErrSecretStoreUnavailable,
	)
)

// Homes manages private temporary folders for vendor tools. vendortool.Homes satisfies it.
type Homes interface {
	Make() (string, error)
	Remove(home string) error
}

// NewSecret is a request to check and store a new secret value.
type NewSecret struct {
	Record    secret.Secret // Project, name and type.
	Value     port.SecretValue
	SkipCheck bool
	Actor     string
}

// Creator validates a new secret value through a provider and stores it.
type Creator struct {
	service   *Service
	providers map[secret.Type]port.SecretProvider
	homes     Homes
	refusal   error
	mu        sync.Mutex
	stopping  bool
	saving    sync.WaitGroup
}

// NewCreator returns a Creator backed by service, providers, and homes. A non-nil
// refusal is the reason why this server can create no secrets.
func NewCreator(
	svc *Service, provs map[secret.Type]port.SecretProvider, homes Homes, refusal error,
) *Creator {
	return &Creator{svc, maps.Clone(provs), homes, refusal, sync.Mutex{}, false, sync.WaitGroup{}}
}

// Prepare says whether Create could store a secret like record, and stores nothing. It
// returns the absolute path of the program for the person's sign-in, or "" if skipCheck
// is set or the provider needs no program.
func (c *Creator) Prepare(
	ctx context.Context, record secret.Secret, skipCheck bool,
) (string, error) {
	if skipCheck && record.Type.NeedsCheck() {
		return "", errCheckRequired()
	}

	provider, err := c.target(ctx, record)
	if err != nil {
		return "", err
	}

	preparer, ok := provider.(port.SecretPreparer)
	if skipCheck || !ok {
		return "", nil
	}

	home, err := c.homes.Make()
	if err != nil {
		return "", fmt.Errorf("prepare secret: %w", err)
	}
	defer c.removeHome(ctx, home)

	return Prepare(ctx, preparer, home)
}

// Create checks request.Value, asks its provider to confirm it unless SkipCheck is set,
// and stores the new secret record and value.
func (c *Creator) Create(ctx context.Context, request NewSecret) (secret.Secret, error) {
	if request.SkipCheck && request.Record.Type.NeedsCheck() {
		return secret.Secret{}, errCheckRequired()
	}

	c.mu.Lock()
	stopping := c.stopping
	c.mu.Unlock()

	switch size := len(request.Value.Reveal()); {
	case size == 0:
		return secret.Secret{}, ErrEmptyValue
	case size > maxSecretBytes:
		return secret.Secret{}, port.ErrSecretTooLarge
	case stopping:
		return secret.Secret{}, errCancelled()
	}

	provider, err := c.target(ctx, request.Record)
	if err != nil {
		return secret.Secret{}, err
	}

	home, err := c.homes.Make()
	if err != nil {
		return secret.Secret{}, fmt.Errorf("create secret: %w", err)
	}
	defer c.removeHome(ctx, home)

	result, state, err := validateNew(ctx, provider, home, request.Value, request.SkipCheck)
	if err != nil {
		return secret.Secret{}, err
	}

	return c.save(ctx, request, result, state)
}

// Shutdown stops admitting new saves and waits for admitted saves to finish within ctx.
func (c *Creator) Shutdown(ctx context.Context) error {
	c.mu.Lock()
	c.stopping = true
	c.mu.Unlock()

	done := make(chan struct{})
	go func() { defer close(done); c.saving.Wait() }()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err() //nolint:wrapcheck // Callers inspect context errors directly.
	}
}

func (c *Creator) removeHome(ctx context.Context, home string) {
	err := c.homes.Remove(home)
	if err != nil {
		c.service.log.WarnContext(context.WithoutCancel(ctx), "remove home", "error", err)
	}
}

//nolint:ireturn // Returns the configured provider interface for Create and Prepare.
func (c *Creator) target(ctx context.Context, rec secret.Secret) (port.SecretProvider, error) {
	err := c.service.CheckNew(ctx, rec)
	if c.refusal != nil && !passesRefusal(err) {
		return nil, c.refusal
	}

	if err != nil {
		return nil, err
	}

	prov, ok := c.providers[rec.Type]
	switch {
	case !ok || prov == nil:
		return nil, ErrTypeUnavailable
	case c.homes == nil:
		return nil, port.ErrSecretStoreUnavailable
	default:
		return prov, nil
	}
}

func passesRefusal(err error) bool {
	return errors.Is(err, port.ErrNoSecretStore) ||
		errors.Is(err, ErrUnknownType) ||
		errors.Is(err, secret.ErrInvalidName) ||
		errors.Is(err, context.Canceled) ||
		errors.Is(err, context.DeadlineExceeded)
}

func validateNew(
	ctx context.Context, prov port.SecretProvider, home string, val port.SecretValue, skip bool,
) (port.SecretResult, secret.State, error) {
	person := &givenPerson{sync.Mutex{}, val, false}
	opts := port.SecretOptions{Browser: false}
	res, err := Create(ctx, prov, 0, home, person, opts)

	switch {
	case err != nil:
		return port.SecretResult{}, "", err
	case skip:
		return res, secret.Unchecked, nil
	}

	res.Account, err = Check(ctx, prov, home, res.Value)
	if err != nil {
		return port.SecretResult{}, "", err
	}

	return res, secret.Ready, nil
}

func (c *Creator) save(
	ctx context.Context, req NewSecret, res port.SecretResult, state secret.State,
) (secret.Secret, error) {
	c.mu.Lock()
	if c.stopping || ctx.Err() != nil {
		c.mu.Unlock()

		return secret.Secret{}, errCancelled()
	}

	c.saving.Add(1)
	c.mu.Unlock()

	defer c.saving.Done()

	var rec secret.Secret

	rec.ProjectID, rec.Name, rec.Type = req.Record.ProjectID, req.Record.Name, req.Record.Type
	rec.State, rec.ExpiresAt, rec.Expiry = state, res.Expires, secret.ExpiryUnknown

	switch {
	case !res.Account.Expires.IsZero():
		rec.ExpiresAt, rec.Expiry = res.Account.Expires, secret.ExpiryExact
	case !res.Expires.IsZero():
		rec.Expiry = secret.ExpiryEstimated
	}

	saveCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), SaveLimit)
	defer stop()

	return c.service.Create(saveCtx, req.Actor, rec, res.Value.Reveal())
}

func errCheckRequired() error {
	return &port.SecretError{
		Code:    port.SecretValueInvalid,
		Detail:  "this type can't be stored without the check of its account and scope",
		Granted: false,
	}
}

func errCancelled() error {
	return &port.SecretError{Code: port.SecretCancelled, Detail: "", Granted: false}
}

type givenPerson struct {
	mu    sync.Mutex
	value port.SecretValue
	asked bool
}

func (*givenPerson) Show(context.Context, string) error         { return nil }
func (*givenPerson) Open(context.Context, string, string) error { return nil }

func (p *givenPerson) Ask(context.Context, port.SecretQuestion) (port.SecretValue, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.asked {
		return port.SecretValue{}, &port.SecretError{
			Code: port.SecretValueInvalid, Detail: "", Granted: false,
		}
	}

	p.asked = true

	return p.value, nil
}
