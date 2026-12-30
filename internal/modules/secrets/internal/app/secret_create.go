// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/platform/ownership"
)

// The limit for the encoded data of a new secret. A renewed one may be longer, because
// losing it would lose the sign-in.
const maxSecretBytes = 32 * 1024

// renewedLimit is the longest item that a renewal can make: a provider takes a file of at
// most 32 KiB, and JSON can write each of its bytes as six.
const renewedLimit = 6*maxSecretBytes + 64

// SaveLimit is how long an admitted save can take.
const SaveLimit = time.Minute

// ErrTypeUnavailable means that no provider is configured for the secret's type.
var ErrTypeUnavailable = errors.New("type-unavailable")

// ErrPostgres means that the server uses PostgreSQL with the system's store of secrets,
// so it can't create any.
var ErrPostgres = fmt.Errorf("%w: the database is PostgreSQL", secrets.ErrSecretStoreUnavailable)

// Homes manages private temporary folders for vendor tools. vendortool.Homes satisfies it.
type Homes interface {
	Make() (string, error)
	Remove(home string) error
}

// NewSecret is a request to check and store a new secret.
type NewSecret struct {
	Record    secrets.Secret // Project, name and type.
	Data      secrets.Data
	SkipCheck bool
	Actor     string
}

// Creator validates a new secret through a provider and stores it.
type Creator struct {
	service   *Service
	providers map[secrets.Type]Provider
	homes     Homes
	refusal   error
	mu        sync.Mutex
	stopping  bool
	stopped   chan struct{}
	saving    sync.WaitGroup
	renewals  map[string]*renewal
}

// Refusal says why a server can create no secrets, or returns nil. postgres says that its
// database is PostgreSQL, withKey that it has a key to keep values there, and prepared is
// what preparing the folders for vendors' tools returned. The server's log has that error,
// and the reason doesn't, because it can name a path.
func Refusal(postgres, withKey bool, prepared error) error {
	switch {
	case postgres && !withKey:
		return ErrPostgres
	case prepared != nil:
		return secrets.ErrSecretStoreUnavailable
	default:
		return nil
	}
}

// NewCreator returns a Creator backed by service, providers, and homes. A non-nil
// refusal is the reason why this server can create no secrets.
func NewCreator(
	svc *Service, provs map[secrets.Type]Provider, homes Homes, refusal error,
) *Creator {
	var creator Creator

	creator.service, creator.homes, creator.refusal = svc, homes, refusal
	creator.providers, creator.renewals = maps.Clone(provs), make(map[string]*renewal)
	creator.stopped = make(chan struct{})

	return &creator
}

// Prepare says whether Create could store a secret like record, and stores nothing. It
// returns the absolute path of the program for the person's sign-in, or "" if skipCheck
// is set or the provider needs no program.
func (c *Creator) Prepare(
	ctx context.Context, record secrets.Secret, skipCheck bool,
) (string, error) {
	if skipCheck && record.Type.NeedsCheck() {
		return "", errCheckRequired()
	}

	provider, err := c.target(ctx, record)
	if err != nil {
		return "", err
	}

	preparer, ok := provider.(Preparer)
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

// Create checks request.Data, asks its provider to confirm it unless SkipCheck is set,
// and stores the new secret record and data.
func (c *Creator) Create(ctx context.Context, request NewSecret) (secrets.Secret, error) {
	if request.SkipCheck && request.Record.Type.NeedsCheck() {
		return secrets.Secret{}, errCheckRequired()
	}

	c.mu.Lock()
	stopping := c.stopping
	c.mu.Unlock()

	err := checkData(request.Record.Type, request.Data)
	if err != nil {
		return secrets.Secret{}, err
	}

	encoded, err := request.Data.Encode()

	switch {
	case err != nil:
		return secrets.Secret{}, fmt.Errorf("create secret: %w", err)
	case len(encoded) > maxSecretBytes:
		return secrets.Secret{}, secrets.ErrSecretTooLarge
	case stopping:
		return secrets.Secret{}, errCancelled()
	}

	provider, err := c.target(ctx, request.Record)
	if err != nil {
		return secrets.Secret{}, err
	}

	result, state, err := c.validateNew(ctx, provider, request.Data, request.SkipCheck)
	if err != nil {
		return secrets.Secret{}, err
	}

	return c.save(ctx, request, result, state)
}

// Shutdown stops admitting saves and renewals, and waits for both within ctx.
func (c *Creator) Shutdown(ctx context.Context) error {
	c.mu.Lock()
	if !c.stopping {
		c.stopping = true
		close(c.stopped)
	}
	c.mu.Unlock()

	done := make(chan struct{})
	go func() { defer close(done); c.saving.Wait() }()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		c.CancelRenewals()
		c.service.log.WarnContext(context.WithoutCancel(ctx), "new sign-in unsaved at shutdown")

		return fmt.Errorf("wait for sign-in saves: %w", ctx.Err())
	}
}

// CancelRenewals interrupts renewals when their server loses the database lock.
func (c *Creator) CancelRenewals() {
	c.mu.Lock()
	defer c.mu.Unlock()

	for _, run := range c.renewals {
		run.cancel()
	}
}

type renewal struct {
	done   chan struct{}
	err    error // Published when done closes.
	retry  time.Time
	cancel context.CancelFunc
}

// Refresh renews the secret if this version is still current and due.
func (c *Creator) Refresh(ctx context.Context, secretID string, version uint64) error {
	c.mu.Lock()
	run := c.renewals[secretID]

	if run == nil || (!run.retry.IsZero() && !time.Now().Before(run.retry)) {
		if c.stopping || ctx.Err() != nil {
			c.mu.Unlock()

			return errCancelled()
		}

		work, cancel := context.WithCancel(context.WithoutCancel(ctx))
		run = &renewal{done: make(chan struct{}), err: nil, retry: time.Time{}, cancel: cancel}
		c.renewals[secretID] = run
		c.saving.Go(func() {
			defer cancel()

			err := c.renew(work, secretID, version, run)
			c.mu.Lock()
			defer c.mu.Unlock()

			c.report(context.WithoutCancel(ctx), secretID, run, err)

			if err == nil {
				delete(c.renewals, secretID)
			} else {
				run.retry = time.Now().Add(time.Minute)
			}
		})
	}

	c.mu.Unlock()

	select {
	case <-run.done:
		return run.err
	case <-ctx.Done():
		return fmt.Errorf("wait for sign-in renewal: %w", ctx.Err())
	}
}

func (c *Creator) removeHome(ctx context.Context, home string) {
	err := c.homes.Remove(home)
	if err != nil {
		c.service.log.WarnContext(context.WithoutCancel(ctx), "remove home", "error", err)
	}
}

//nolint:ireturn // Returns the configured provider interface for Create and Prepare.
func (c *Creator) target(ctx context.Context, rec secrets.Secret) (Provider, error) {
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
		return nil, secrets.ErrSecretStoreUnavailable
	default:
		return prov, nil
	}
}

func passesRefusal(err error) bool {
	return errors.Is(err, secrets.ErrNoSecretStore) ||
		errors.Is(err, secrets.ErrUnknownType) ||
		errors.Is(err, secrets.ErrInvalidName) ||
		errors.Is(err, context.Canceled) ||
		errors.Is(err, context.DeadlineExceeded)
}

func (c *Creator) validateNew(
	ctx context.Context, prov Provider, data secrets.Data, skip bool,
) (secrets.Result, secrets.State, error) {
	res, err := Complete(ctx, prov, data)
	if err != nil || skip {
		return res, secrets.Unchecked, err
	}

	home, err := c.homes.Make()
	if err != nil {
		return secrets.Result{}, "", fmt.Errorf("create secret: %w", err)
	}
	defer c.removeHome(ctx, home)

	res.Account, err = Check(ctx, prov, home, res.Data)
	if err != nil {
		return secrets.Result{}, "", err
	}

	return res, secrets.Ready, nil
}

func (c *Creator) save(
	ctx context.Context, req NewSecret, res secrets.Result, state secrets.State,
) (secrets.Secret, error) {
	c.mu.Lock()
	if c.stopping || ctx.Err() != nil {
		c.mu.Unlock()

		return secrets.Secret{}, errCancelled()
	}

	c.saving.Add(1)
	c.mu.Unlock()

	defer c.saving.Done()

	var rec secrets.Secret

	rec.ProjectID, rec.Name, rec.Type = req.Record.ProjectID, req.Record.Name, req.Record.Type
	rec.State, rec.ExpiresAt, rec.Expiry = state, res.Expires, secrets.ExpiryUnknown

	switch {
	case !res.Account.Expires.IsZero():
		rec.ExpiresAt, rec.Expiry = res.Account.Expires, secrets.ExpiryExact
	case !res.Expires.IsZero():
		rec.Expiry = secrets.ExpiryEstimated
	}

	saveCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), SaveLimit)
	defer stop()

	return c.service.Create(saveCtx, req.Actor, rec, res.Data)
}

func errCheckRequired() error {
	return &secrets.Error{
		Code:   secrets.ValueInvalid,
		Detail: "this type requires a check before it can be stored",
	}
}

func errCancelled() error {
	return &secrets.Error{Code: secrets.Cancelled, Detail: ""}
}

// report publishes the first result for callers. Only the renewal worker calls it.
func (c *Creator) report(ctx context.Context, secretID string, run *renewal, err error) {
	if run.err != nil {
		return
	}

	if err != nil {
		message := "sign-in-not-renewed"

		failure, known := errors.AsType[*secrets.Error](err)
		if known && failure.Code == secrets.SignInUnusable {
			message = "new-sign-in-probably-needed"
		}

		c.service.log.WarnContext(ctx, message, "secret_id", secretID, "error", err)
	}

	run.err = err
	close(run.done)
}

func (c *Creator) renew(ctx context.Context, secretID string, version uint64, run *renewal) error {
	current, _, err := c.service.reconcileVersions(ctx, secretID, 0, nil)
	if err != nil || current.Version != version || refreshLimit(current.Type) == 0 {
		return err
	}

	grant, data, err := c.service.grantGateway(ctx, secretID, secrets.ProfileLoad, "")
	if err != nil || grant.Version != version {
		return err
	}

	end, err := accessEnd(current.Type, grant.Value())
	if err != nil || !secrets.Due(end, time.Now()) {
		return err
	}

	return c.refreshGrant(ctx, current.Type, grant, data, run)
}

// accessEnd returns when the access token of a sign-in that the server renews ends.
func accessEnd(kind secrets.Type, value []byte) (time.Time, error) {
	var (
		end    time.Time
		signIn secrets.AgySignIn
		err    error
	)

	if kind == secrets.CodexLogin {
		_, _, end, err = secrets.ParseCodexLogin(value)
	} else {
		signIn, err = secrets.ParseAgySignIn(value)
		end = signIn.Expiry
	}

	if err != nil {
		return end, fmt.Errorf("read sign-in: %w", err) // Names a field, and no value.
	}

	return end, nil
}

func (c *Creator) refreshGrant(
	ctx context.Context, kind secrets.Type, grant secrets.Grant, data secrets.Data, run *renewal,
) error {
	provider, ok := c.providers[kind].(Refresher)
	if !ok || c.homes == nil || c.refusal != nil {
		return errors.Join(ErrTypeUnavailable, c.refusal)
	}

	// The tool spends the saved refresh token, so the store has to take what comes of it.
	err := c.service.checkRoom(ctx, renewedLimit)
	if err != nil {
		return fmt.Errorf("renew sign-in: %w", err)
	}

	home, err := c.homes.Make()
	if err != nil {
		return fmt.Errorf("renew sign-in: %w", err)
	}
	defer c.removeHome(ctx, home)

	result, err := Refresh(ctx, provider, refreshLimit(kind), home, data)
	if err != nil {
		return err
	}

	// No limit for new secrets applies here, only the store's own.
	value, err := result.Data.Encode()
	if err != nil {
		return err
	}

	return c.saveRenewal(ctx, grant, value, run)
}

func (c *Creator) saveRenewal(
	ctx context.Context,
	grant secrets.Grant,
	value []byte,
	run *renewal,
) error {
	// The replacement may contain the only usable refresh token.
	for {
		_, late, err := c.service.reconcileVersions(ctx, grant.SecretID, grant.Version, value)
		switch {
		case err == nil || errors.Is(err, secrets.ErrNotFound):
			return nil
		case errors.Is(err, ownership.ErrServerLockLost):
			return err
		}

		c.report(context.WithoutCancel(ctx), grant.SecretID, run, err)

		if !c.retrySave(ctx, late) {
			return err
		}
	}
}

// retrySave waits until the next attempt to save a replacement, and reports whether there
// is one. Nothing else writes the secret meanwhile, because its renewal still runs. While
// the last write can still finish, only its end leads to the next one.
func (c *Creator) retrySave(ctx context.Context, late <-chan struct{}) bool {
	if late != nil {
		select {
		case <-late:
			return true
		case <-ctx.Done():
			return false
		}
	}

	select {
	case <-time.After(time.Minute):
		return true
	case <-ctx.Done():
	case <-c.stopped:
	}

	return false
}
