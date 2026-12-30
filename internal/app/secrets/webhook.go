// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"go.tbhb.dev/afakt/internal/domain/secret"
)

// ErrNoWebhookSecret means that the project has no secret for the webhook receiver.
var ErrNoWebhookSecret = errors.New("the project has no github-webhook-secret")

// GrantWebhookCheck lets the webhook receiver check signatures with the project's newest
// github-webhook-secret that isn't deleted. If that one is past an exact expiry, or isn't
// ready or unchecked, there's no grant. It never takes an older one, which a person can
// have meant to replace.
func (s *Service) GrantWebhookCheck(ctx context.Context, projectID string) (Grant, error) {
	done, err := s.wait(ctx)
	if err != nil {
		return Grant{}, err
	}
	defer done()

	err = s.lock.Held(ctx)
	if err != nil {
		return Grant{}, fmt.Errorf("grant: %w", err)
	}

	records, err := s.List(ctx)
	if err != nil {
		return Grant{}, fmt.Errorf("grant: %w", err)
	}

	records = slices.DeleteFunc(records, func(record secret.Secret) bool {
		return record.Type != secret.GitHubWebhookKey || record.ProjectID != projectID
	})
	if len(records) == 0 {
		return Grant{}, ErrNoWebhookSecret
	}

	newest := newestOf(records)

	switch {
	case newest.State != secret.Ready && newest.State != secret.Unchecked:
		return Grant{}, fmt.Errorf("%w: %s", ErrUnusable, newest.State)
	case newest.Expiry == secret.ExpiryExact && !time.Now().Before(newest.ExpiresAt):
		return Grant{}, fmt.Errorf("%w: expired", ErrUnusable)
	}

	return s.grantHeld(ctx, newest, secret.WebhookReceiver, secret.WebhookSignature, "")
}

// WebhookKey is the webhook receiver's copy of its secret, in memory. A request reads only
// the copy, so no request causes a grant, an audit entry, or a call to the store.
type WebhookKey struct {
	service *Service
	project string
	// Held for a whole read, so the read that stores last also started last, and saw the
	// newest records.
	reading chan struct{}
	value   atomic.Pointer[secret.Bytes]
}

// NewWebhookKey returns the copy for the project, which is empty before the first Read.
func NewWebhookKey(service *Service, project string) *WebhookKey {
	var key WebhookKey

	key.service, key.project, key.reading = service, project, make(chan struct{}, 1)

	return &key
}

// Follow reads the key beside the caller, and again after each new secret for it that
// creator stores. Call it before the first Create. The function that it returns ends the
// first read, and waits for it.
func (k *WebhookKey) Follow(ctx context.Context, creator *Creator) func() {
	creator.webhook = k

	ctx, cancel := context.WithCancel(ctx)

	var reading sync.WaitGroup
	reading.Go(func() { k.Read(ctx) })

	return func() {
		cancel()
		reading.Wait()
	}
}

// Value returns the secret, or nothing if the receiver has none.
func (k *WebhookKey) Value() secret.Bytes {
	if value := k.value.Load(); value != nil {
		return *value
	}

	return secret.Bytes{}
}

// Read replaces the copy with the value of a new grant. Without a grant, the copy is empty,
// and the log says why. Nothing tries again by itself, because each try can open a prompt.
func (k *WebhookKey) Read(ctx context.Context) {
	k.reading <- struct{}{}
	defer func() { <-k.reading }()

	grant, err := k.service.GrantWebhookCheck(ctx, k.project)
	// ast-grep-ignore: fault-handling-002 -- The receiver refuses every webhook until another read.
	if err != nil {
		k.value.Store(new(secret.Bytes))
		k.service.log.WarnContext(ctx,
			"the webhook receiver has no secret, so it refuses every webhook", "error", err)

		return
	}

	value := secret.NewBytes(grant.Value())
	k.service.log.InfoContext(ctx, "the webhook receiver has its secret",
		"secret_id", grant.SecretID)
	k.value.Store(&value)
}
