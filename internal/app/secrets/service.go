// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package secrets owns the use cases of secrets.
package secrets

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

// Refusals of the service. Its other errors come from the ports.
var (
	// ErrAuditUnavailable means that the audit entry couldn't be written, so
	// nothing else happened.
	ErrAuditUnavailable = errors.New("audit-unavailable")
	// ErrEmptyValue means that the field that a user of the secret gets is empty.
	ErrEmptyValue = errors.New("empty-value")
	// ErrUnknownType means that the secret's type isn't one of afakt's.
	ErrUnknownType = errors.New("unknown-type")
	// ErrNotAllowed means that the type doesn't allow this use.
	ErrNotAllowed = errors.New("not-allowed")
	// ErrUnusable means that the secret's state rules out its value.
	ErrUnusable = errors.New("secret-unusable")
)

// Service is the only part of the server that reaches secret values. It makes one
// call at a time, because a call to the store can wait for a person at a prompt.
type Service struct {
	records    Records
	values     ValueStore
	audit      AuditLog
	lock       Authority
	log        *slog.Logger
	deployment string
	turn       chan struct{}
}

// New returns the service of the deployment with this ID. The lock is the
// server's hold on the database, without which the service hands out no value.
func New(
	records Records, values ValueStore, audit AuditLog,
	lock Authority, log *slog.Logger, deployment string,
) *Service {
	return &Service{records, values, audit, lock, log, deployment, make(chan struct{}, 1)}
}

// CheckNew checks whether a name is available in its project and the value store
// is accessible. It makes no changes and does not reserve the name.
func (s *Service) CheckNew(ctx context.Context, record secret.Secret) error {
	if !slices.Contains(secret.Types(), record.Type) {
		return ErrUnknownType
	}

	err := secret.CheckName(record.Name)
	if err != nil {
		return fmt.Errorf("check new secret: %w", err)
	}

	done, err := s.wait(ctx)
	if err != nil {
		return err
	}
	defer done()

	_, err = s.storeStatus(ctx)
	if err != nil {
		return fmt.Errorf("check new secret: %w", err)
	}

	records, err := s.List(ctx)
	if err != nil {
		return fmt.Errorf("check new secret: %w", err)
	}

	for _, existing := range records {
		if existing.ProjectID == record.ProjectID && existing.Name == record.Name {
			return secret.ErrNameTaken
		}
	}

	return nil
}

// Create keeps new data and then its record, whose project, name, type and
// expiry come from the caller.
func (s *Service) Create(
	ctx context.Context, actor string, record secret.Secret, data secret.Data,
) (secret.Secret, error) {
	err := checkNewData(record.Type, data)
	if err != nil {
		return secret.Secret{}, err
	}

	item := data.Encode()

	done, err := s.wait(ctx)
	if err != nil {
		return secret.Secret{}, err
	}
	defer done()

	caps, err := s.storeStatus(ctx)
	if err != nil {
		return secret.Secret{}, fmt.Errorf("create secret: %w", err)
	}

	if caps.MaxBytes > 0 && len(item) > caps.MaxBytes {
		return secret.Secret{}, secret.ErrSecretTooLarge
	}

	record.ID, record.Version, record.Revision = secret.NewID(time.Now(), idbytes.New()), 1, 1
	if record.State != secret.Ready {
		record.State = secret.Unchecked
	}

	var entry secret.AuditEntry

	entry.Event, entry.SecretID, entry.Version, entry.Actor = secret.Created, record.ID, 1, actor

	err = s.record(ctx, entry)
	if err != nil {
		return secret.Secret{}, err
	}

	key := secret.Key(s.deployment, record.ID, record.Version)

	_, err = s.values.Put(ctx, key, item)
	if err != nil {
		return secret.Secret{}, fmt.Errorf("create secret: %w", err)
	}

	return s.insertHeld(ctx, record, key)
}

// Grant lets one part of the server use one version of a secret for one purpose.
type Grant struct {
	ID, SecretID string
	Version      uint64
	value        func() []byte // A function, so that printing a grant shows no value.
	data         secret.Data   // All of it, for a renewal.
}

// Value returns the field of the secret's data that its user needs.
func (g Grant) Value() []byte { return g.value() }

// GrantModelRequests lets the LLM gateway use a secret for the model requests of
// one launch.
func (s *Service) GrantModelRequests(
	ctx context.Context, secretID, launchID string,
) (Grant, error) {
	return s.grantGateway(ctx, secretID, secret.ModelRequests, launchID)
}

// GrantForProfile lets the LLM gateway load the secret of an LLM profile, before
// any launch uses it.
func (s *Service) GrantForProfile(ctx context.Context, secretID string) (Grant, error) {
	return s.grantGateway(ctx, secretID, secret.ProfileLoad, "")
}

// GrantImagePull grants one pull of afakt's private image using the project's
// newest packages token that isn't deleted, unchecked or past an exact expiry;
// if that one isn't ready, it returns [workload.ErrNoImageToken]. Check the local user first.
func (s *Service) GrantImagePull(ctx context.Context, projectID string) (Grant, error) {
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

	now := time.Now()

	tokens := slices.DeleteFunc(records, func(record secret.Secret) bool {
		return imageTokenExcluded(record, projectID, now)
	})
	if len(tokens) == 0 {
		return Grant{}, workload.ErrNoImageToken
	}

	// SQLite's times have milliseconds, so two records can have the same one.
	newest := slices.MaxFunc(tokens, func(a, b secret.Secret) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), strings.Compare(a.ID, b.ID))
	})
	if newest.State != secret.Ready {
		// An older token could be one that a person meant to replace.
		return Grant{}, workload.ErrNoImageToken
	}

	grant, err := s.grantHeld(ctx, newest, secret.ImageRegistry, secret.ImagePull, "")
	if errors.Is(err, secret.ErrSecretNotFound) {
		// An older token could be one that a person meant to replace.
		return Grant{}, workload.ErrNoImageToken
	}

	return grant, err
}

func imageTokenExcluded(record secret.Secret, projectID string, now time.Time) bool {
	expired := record.Expiry == secret.ExpiryExact && !now.Before(record.ExpiresAt)

	return record.Type != secret.GitHubPackagesToken || record.ProjectID != projectID ||
		record.State == secret.Deleted || record.State == secret.Unchecked || expired
}

// Recover deletes the values that an interrupted Create left without a record.
// A value that the audit log can't explain stays, because an older backup of the
// database can lack its record.
func (s *Service) Recover(ctx context.Context) error {
	done, err := s.wait(ctx)
	if err != nil {
		return err
	}
	defer done()

	prefix := "afakt/" + s.deployment + "/"

	keys, err := s.values.List(ctx, prefix)
	if err != nil {
		return fmt.Errorf("recover secrets: %w", err)
	}

	// Holding the lock after the list means that no key in it belongs to another
	// server's unfinished Create.
	err = s.lock.Held(ctx)
	if err != nil {
		return fmt.Errorf("recover secrets: %w", err)
	}

	var failures []error

	for _, key := range keys {
		id, _, _ := strings.Cut(strings.TrimPrefix(key, prefix), "/")
		failures = append(failures, s.sweep(ctx, id, key))
	}

	return errors.Join(failures...)
}

func (s *Service) grantGateway(
	ctx context.Context, secretID, purpose, launchID string,
) (Grant, error) {
	done, err := s.wait(ctx)
	if err != nil {
		return Grant{}, err
	}
	defer done()

	record, err := s.readHeld(ctx, secretID)

	switch {
	case err != nil:
		return Grant{}, fmt.Errorf("grant: %w", err)
	case record.State == secret.Deleted:
		return Grant{}, secret.ErrNotFound
	case !record.Type.ForGateway():
		return Grant{}, ErrNotAllowed
	case record.State != secret.Ready && record.State != secret.Unchecked:
		return Grant{}, fmt.Errorf("%w: %s", ErrUnusable, record.State)
	}

	return s.grantHeld(ctx, record, secret.LLMGateway, purpose, launchID)
}

// grantHeld hands out the value of a record that the caller allowed for this use,
// after the audit entry. The caller has the turn.
func (s *Service) grantHeld(
	ctx context.Context, record secret.Secret, part, purpose, launchID string,
) (Grant, error) {
	var entry secret.AuditEntry

	entry.Event, entry.SecretID, entry.Version = secret.Granted, record.ID, record.Version
	entry.GrantID, entry.LaunchID = secret.NewGrantID(time.Now(), idbytes.New()), launchID
	entry.Part, entry.Purpose = part, purpose

	err := s.record(ctx, entry)
	if err != nil {
		return Grant{}, err
	}

	item, err := s.values.Get(ctx, secret.Key(s.deployment, record.ID, record.Version))
	if err != nil {
		return Grant{}, fmt.Errorf("grant: %w", err)
	}

	data, err := s.itemData(ctx, record, item)
	if err != nil {
		return Grant{}, fmt.Errorf("grant: %w", err)
	}

	// The last thing before the value leaves, because a prompt can take long.
	err = s.lock.Held(ctx)
	if err != nil {
		return Grant{}, fmt.Errorf("grant: %w", err)
	}

	value := data.Text(record.Type.Field()).Reveal()

	return Grant{
		entry.GrantID, record.ID, record.Version, func() []byte { return value }, data,
	}, nil
}

// itemData reads a stored item. One that isn't data of its type, such as a value that an
// older afakt saved, counts as missing, and nothing converts or deletes it. The record
// says so too, so that no command offers the secret for use. The caller has the turn.
func (s *Service) itemData(
	ctx context.Context, record secret.Secret, item []byte,
) (secret.Data, error) {
	data, err := secret.DecodeData(item)
	if err == nil && CheckData(record.Type, data) == nil {
		return data, nil
	}

	s.log.WarnContext(ctx, "secret needs a new sign-in: its item isn't data of its type",
		"secret_id", record.ID)

	err = s.lock.Held(ctx)
	if err == nil {
		err = s.records.SetSecretState(ctx, record, secret.Missing, "secret-missing")
	}

	return secret.Data{}, errors.Join(secret.ErrSecretNotFound, err)
}

// checkNewData refuses data that doesn't fit its type, or whose secret field is empty.
func checkNewData(kind secret.Type, data secret.Data) error {
	err := CheckData(kind, data)
	if err == nil && len(data.Text(kind.Field()).Reveal()) == 0 {
		err = ErrEmptyValue
	}

	return err
}

func (s *Service) insertHeld(
	ctx context.Context,
	record secret.Secret,
	key string,
) (secret.Secret, error) {
	// Without the lock, another server's Recover can have taken the value.
	err := s.lock.Held(ctx)
	if err != nil {
		err = errors.Join(err, s.values.Delete(ctx, key))

		return secret.Secret{}, fmt.Errorf("create secret: %w", err)
	}

	err = s.records.InsertSecret(ctx, record)
	if err != nil {
		// A write can fail after it happened. What stays unknown waits for Recover.
		_, readErr := s.records.ReadSecret(ctx, record.ID)
		if errors.Is(readErr, secret.ErrNotFound) {
			err = errors.Join(err, s.values.Delete(ctx, key))
		}

		return secret.Secret{}, fmt.Errorf("create secret: %w", err)
	}

	stored, err := s.records.ReadSecret(ctx, record.ID)
	if err == nil {
		return stored, nil
	}

	// The insert succeeded. Use an approximate timestamp if the read fails.
	record.CreatedAt = time.Now().UTC()

	return record, nil
}

func (s *Service) sweep(ctx context.Context, secretID, key string) error {
	_, err := s.records.ReadSecret(ctx, secretID)
	if !errors.Is(err, secret.ErrNotFound) {
		return err
	}

	created, err := s.audit.HasSecretCreation(ctx, secretID)

	switch {
	case err != nil:
		return fmt.Errorf("%w: %w", ErrAuditUnavailable, err)
	case !created:
		s.log.WarnContext(ctx, "kept a secret value without a record", "secret", secretID)

		return nil
	}

	// Re-check immediately before deleting, in case an earlier step stalled.
	err = s.lock.Held(ctx)
	if err != nil {
		return err
	}

	return s.values.Delete(ctx, key)
}

// wait blocks until it's the caller's turn, and returns what ends the turn.
func (s *Service) wait(ctx context.Context) (func(), error) {
	err := ctx.Err()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", secret.ErrSecretStoreUnavailable, err)
	}

	select {
	case s.turn <- struct{}{}:
		return func() { <-s.turn }, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("%w: %w", secret.ErrSecretStoreUnavailable, ctx.Err())
	}
}

// readHeld reads a record for a server that holds the lock, so that one without
// it reads nothing and logs no grant.
func (s *Service) readHeld(ctx context.Context, secretID string) (secret.Secret, error) {
	err := s.lock.Held(ctx)
	if err != nil {
		return secret.Secret{}, err
	}

	return s.records.ReadSecret(ctx, secretID)
}

func (s *Service) storeStatus(ctx context.Context) (secret.StoreCapabilities, error) {
	err := s.lock.Held(ctx)
	if err != nil {
		return secret.StoreCapabilities{}, err
	}

	return s.values.Status(ctx)
}

func (s *Service) record(ctx context.Context, entry secret.AuditEntry) error {
	err := s.audit.AppendSecretAudit(ctx, entry)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrAuditUnavailable, err)
	}

	return nil
}

// checkRoom refuses a renewal whose result the store might not take, before the
// vendor's tool spends the refresh token.
func (s *Service) checkRoom(ctx context.Context, size int) error {
	done, err := s.wait(ctx)
	if err != nil {
		return err
	}
	defer done()

	caps, err := s.storeStatus(ctx)
	if err == nil && caps.MaxBytes > 0 && caps.MaxBytes < size {
		err = secret.ErrSecretTooLarge
	}

	if err != nil {
		return fmt.Errorf("check the store: %w", err)
	}

	return nil
}

// replaceHeld saves the next version of a secret. If the store can still finish the write
// after an error, the channel closes at its end. The caller waits for that without the turn.
func (s *Service) replaceHeld(
	ctx context.Context, record secret.Secret, item []byte,
) (<-chan struct{}, error) {
	next := record.Version + 1

	late, err := s.values.Put(ctx, secret.Key(s.deployment, record.ID, next), item)
	if err != nil {
		return late, fmt.Errorf("save replacement: %w", err)
	}

	return nil, s.moveVersion(ctx, record.ID, record.Version, next)
}

func (s *Service) moveVersion(ctx context.Context, secretID string, from, next uint64) error {
	err := s.lock.Held(ctx)
	if err != nil {
		return fmt.Errorf("move secret version: %w", err)
	}

	var value secret.Value

	value.Version, value.State, value.Expiry = next, secret.Ready, secret.ExpiryUnknown

	err = s.records.MoveSecretVersion(ctx, secretID, from, value)
	if err != nil {
		record, readErr := s.readHeld(ctx, secretID)
		if readErr != nil || record.Version != next || record.State == secret.Deleted {
			return fmt.Errorf("move secret version: %w", errors.Join(err, readErr))
		}
	}

	return nil
}

// reconcileVersions promotes any saved replacement before a caller can spend the old
// token. With from set, it can also save a replacement of that version, and returns the
// channel of a write that may still finish.
func (s *Service) reconcileVersions(
	ctx context.Context, secretID string, from uint64, item []byte,
) (secret.Secret, <-chan struct{}, error) {
	done, err := s.wait(ctx)
	if err != nil {
		return secret.Secret{}, nil, err
	}
	defer done()

	record, err := s.readHeld(ctx, secretID)
	switch {
	case err != nil:
		return record, nil, fmt.Errorf("recover secret version: %w", err)
	case record.State == secret.Deleted:
		return record, nil, secret.ErrNotFound
	}

	prefix := strings.TrimSuffix(secret.Key(s.deployment, secretID, 0), "0")

	keys, err := s.values.List(ctx, prefix)
	if err != nil {
		return record, nil, fmt.Errorf("list secret versions: %w", err)
	}

	var late <-chan struct{}

	latest := record.Version
	for _, key := range keys {
		latest = max(latest, versionOf(key, prefix))
	}

	switch {
	case latest > record.Version:
		err = s.moveVersion(ctx, secretID, record.Version, latest)
	case from == latest:
		late, err = s.replaceHeld(ctx, record, item)

		latest++
	}

	if err == nil {
		s.deleteOlder(ctx, keys, prefix, latest)
		record.Version = latest
	}

	return record, late, err
}

func versionOf(key, prefix string) uint64 {
	number, err := strconv.ParseUint(strings.TrimPrefix(key, prefix), 10, 64)
	if err != nil {
		return 0
	}

	return number
}

func (s *Service) deleteOlder(ctx context.Context, keys []string, prefix string, latest uint64) {
	for _, key := range keys {
		if number := versionOf(key, prefix); number != 0 && number < latest {
			err := s.values.Delete(ctx, key)
			if err != nil {
				s.log.WarnContext(ctx, "remove old secret version", "error", err)
			}
		}
	}
}
