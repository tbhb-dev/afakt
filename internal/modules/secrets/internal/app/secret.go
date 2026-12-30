// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package app has the use cases of secrets, and the interfaces that they call.
package app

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

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/actions"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/ownership"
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
	return &Service{
		records,
		values,
		audit,
		authority{lock},
		log,
		deployment,
		make(chan struct{}, 1),
	}
}

// authority is the server's hold on its database, as the service reads it. A server
// without a lock of its database can't use its secret store.
type authority struct{ Authority }

// Held asks whether the server still has it.
func (a authority) Held(ctx context.Context) error {
	err := a.Authority.Held(ctx)
	if errors.Is(err, ownership.ErrUnavailable) {
		return secrets.ErrSecretStoreUnavailable
	}

	return errors.Join(err)
}

// CheckNew checks whether a name is available in its project and the value store
// is accessible. It makes no changes and does not reserve the name.
func (s *Service) CheckNew(ctx context.Context, record secrets.Secret) error {
	if !slices.Contains(secrets.Types(), record.Type) {
		return secrets.ErrUnknownType
	}

	err := domain.CheckName(record.Name)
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
			return secrets.ErrNameTaken
		}
	}

	return nil
}

// Create keeps new data and then its record, whose project, name, type and
// expiry come from the caller.
func (s *Service) Create(
	ctx context.Context, actor string, record secrets.Secret, data secrets.Data,
) (secrets.Secret, error) {
	err := checkData(record.Type, data)
	if err != nil {
		return secrets.Secret{}, err
	}

	value, err := data.Encode()
	if err != nil {
		return secrets.Secret{}, fmt.Errorf("create secret: %w", err)
	}

	done, err := s.wait(ctx)
	if err != nil {
		return secrets.Secret{}, err
	}
	defer done()

	caps, err := s.storeStatus(ctx)
	if err != nil {
		return secrets.Secret{}, fmt.Errorf("create secret: %w", err)
	}

	if caps.MaxBytes > 0 && len(value) > caps.MaxBytes {
		return secrets.Secret{}, secrets.ErrSecretTooLarge
	}

	record.ID, record.Version, record.Revision = secrets.NewID(time.Now(), idbytes.New()), 1, 1
	if record.State != secrets.Ready {
		record.State = secrets.Unchecked
	}

	var entry audit.Entry

	entry.Event, entry.SecretID, entry.Version, entry.Actor = actions.Created, record.ID, 1, actor

	err = s.record(ctx, entry)
	if err != nil {
		return secrets.Secret{}, err
	}

	key := domain.Key(s.deployment, record.ID, record.Version)

	_, err = s.values.Put(ctx, key, value)
	if err != nil {
		return secrets.Secret{}, fmt.Errorf("create secret: %w", err)
	}

	return s.insertHeld(ctx, record, key)
}

// GrantModelRequests lets the LLM gateway use a secret for the model requests of
// one launch.
func (s *Service) GrantModelRequests(
	ctx context.Context, secretID, launchID string,
) (secrets.Grant, error) {
	grant, _, err := s.grantGateway(ctx, secretID, secrets.ModelRequests, launchID)

	return grant, err
}

// GrantForProfile lets the LLM gateway load the secret of an LLM profile, before
// any launch uses it.
func (s *Service) GrantForProfile(ctx context.Context, secretID string) (secrets.Grant, error) {
	grant, _, err := s.grantGateway(ctx, secretID, secrets.ProfileLoad, "")

	return grant, err
}

// GrantImagePull grants one pull of afakt's private image using the project's
// newest packages token that isn't deleted, unchecked or past an exact expiry;
// if that one isn't ready, it returns [secrets.ErrNoImageToken]. Check the local user first.
func (s *Service) GrantImagePull(ctx context.Context, projectID string) (secrets.Grant, error) {
	done, err := s.wait(ctx)
	if err != nil {
		return secrets.Grant{}, err
	}
	defer done()

	err = s.lock.Held(ctx)
	if err != nil {
		return secrets.Grant{}, fmt.Errorf("grant: %w", err)
	}

	records, err := s.List(ctx)
	if err != nil {
		return secrets.Grant{}, fmt.Errorf("grant: %w", err)
	}

	now := time.Now()

	tokens := slices.DeleteFunc(records, func(record secrets.Secret) bool {
		return imageTokenExcluded(record, projectID, now)
	})
	if len(tokens) == 0 {
		return secrets.Grant{}, secrets.ErrNoImageToken
	}

	// SQLite's times have milliseconds, so two records can have the same one.
	newest := slices.MaxFunc(tokens, func(a, b secrets.Secret) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), strings.Compare(a.ID, b.ID))
	})
	if newest.State != secrets.Ready {
		// An older token could be one that a person meant to replace.
		return secrets.Grant{}, secrets.ErrNoImageToken
	}

	grant, _, err := s.grantHeld(ctx, newest, secrets.ImageRegistry, secrets.ImagePull, "")
	if errors.Is(err, secrets.ErrSecretNotFound) {
		// An older token could be one that a person meant to replace.
		return secrets.Grant{}, secrets.ErrNoImageToken
	}

	return grant, err
}

func imageTokenExcluded(record secrets.Secret, projectID string, now time.Time) bool {
	expired := record.Expiry == secrets.ExpiryExact && !now.Before(record.ExpiresAt)

	return record.Type != secrets.GitHubPackagesToken || record.ProjectID != projectID ||
		record.State == secrets.Deleted || record.State == secrets.Unchecked || expired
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
) (secrets.Grant, secrets.Data, error) {
	var none secrets.Data

	done, err := s.wait(ctx)
	if err != nil {
		return secrets.Grant{}, none, err
	}
	defer done()

	record, err := s.readHeld(ctx, secretID)

	switch {
	case err != nil:
		return secrets.Grant{}, none, fmt.Errorf("grant: %w", err)
	case record.State == secrets.Deleted:
		return secrets.Grant{}, none, secrets.ErrNotFound
	case !record.Type.ForGateway():
		return secrets.Grant{}, none, secrets.ErrNotAllowed
	case record.State != secrets.Ready && record.State != secrets.Unchecked:
		return secrets.Grant{}, none, fmt.Errorf("%w: %s", secrets.ErrUnusable, record.State)
	}

	return s.grantHeld(ctx, record, secrets.LLMGateway, purpose, launchID)
}

// grantHeld hands out the value of a record that the caller allowed for this use,
// after the audit entry. It also returns all fields of the data, which a renewal
// needs and a grant doesn't have. The caller has the turn.
func (s *Service) grantHeld(
	ctx context.Context, record secrets.Secret, part, purpose, launchID string,
) (secrets.Grant, secrets.Data, error) {
	var (
		entry audit.Entry
		none  secrets.Data
	)

	entry.Event, entry.SecretID, entry.Version = actions.Granted, record.ID, record.Version
	entry.GrantID, entry.LaunchID = secrets.NewGrantID(time.Now(), idbytes.New()), launchID
	entry.Part, entry.Purpose = part, purpose

	err := s.record(ctx, entry)
	if err != nil {
		return secrets.Grant{}, none, err
	}

	data, err := s.openHeld(ctx, record)
	if err != nil {
		return secrets.Grant{}, none, fmt.Errorf("grant: %w", err)
	}

	// The last thing before the value leaves, because a prompt can take long.
	err = s.lock.Held(ctx)
	if err != nil {
		return secrets.Grant{}, none, fmt.Errorf("grant: %w", err)
	}

	value := []byte(data.Text(record.Type.Field()))

	return secrets.NewGrant(entry.GrantID, record.ID, record.Version, value), data, nil
}

// openHeld reads the data of a record's present version, and marks a record whose item
// can't be read as missing. The caller allowed this use, and has the turn.
func (s *Service) openHeld(ctx context.Context, record secrets.Secret) (secrets.Data, error) {
	item, err := s.values.Get(ctx, domain.Key(s.deployment, record.ID, record.Version))
	if err != nil {
		return secrets.Data{}, err
	}

	data, err := openItem(record.Type, item)
	if errors.Is(err, secrets.ErrSecretNotFound) {
		err = errors.Join(err, s.markMissing(ctx, record))
	}

	return data, err
}

func (s *Service) insertHeld(
	ctx context.Context,
	record secrets.Secret,
	key string,
) (secrets.Secret, error) {
	// Without the lock, another server's Recover can have taken the value.
	err := s.lock.Held(ctx)
	if err != nil {
		err = errors.Join(err, s.values.Delete(ctx, key))

		return secrets.Secret{}, fmt.Errorf("create secret: %w", err)
	}

	err = s.records.InsertSecret(ctx, record)
	if err != nil {
		// A write can fail after it happened. What stays unknown waits for Recover.
		_, readErr := s.records.ReadSecret(ctx, record.ID)
		if errors.Is(readErr, secrets.ErrNotFound) {
			err = errors.Join(err, s.values.Delete(ctx, key))
		}

		return secrets.Secret{}, fmt.Errorf("create secret: %w", err)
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
	if !errors.Is(err, secrets.ErrNotFound) {
		return err
	}

	created, err := s.audit.HasSecretCreation(ctx, secretID)

	switch {
	case err != nil:
		return fmt.Errorf("%w: %w", secrets.ErrAuditUnavailable, err)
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
		return nil, fmt.Errorf("%w: %w", secrets.ErrSecretStoreUnavailable, err)
	}

	select {
	case s.turn <- struct{}{}:
		return func() { <-s.turn }, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("%w: %w", secrets.ErrSecretStoreUnavailable, ctx.Err())
	}
}

// readHeld reads a record for a server that holds the lock, so that one without
// it reads nothing and logs no grant.
func (s *Service) readHeld(ctx context.Context, secretID string) (secrets.Secret, error) {
	err := s.lock.Held(ctx)
	if err != nil {
		return secrets.Secret{}, err
	}

	return s.records.ReadSecret(ctx, secretID)
}

func (s *Service) storeStatus(ctx context.Context) (secrets.StoreCapabilities, error) {
	err := s.lock.Held(ctx)
	if err != nil {
		return secrets.StoreCapabilities{}, err
	}

	return s.values.Status(ctx)
}

func (s *Service) record(ctx context.Context, entry audit.Entry) error {
	err := s.audit.AppendSecretAudit(ctx, entry)
	if err != nil {
		return fmt.Errorf("%w: %w", secrets.ErrAuditUnavailable, err)
	}

	return nil
}

// replaceHeld saves the next version of a secret. If the store can still finish the write
// after an error, the channel closes at its end. The caller waits for that without the turn.
func (s *Service) replaceHeld(
	ctx context.Context, record secrets.Secret, value []byte,
) (<-chan struct{}, error) {
	next := record.Version + 1

	late, err := s.values.Put(ctx, domain.Key(s.deployment, record.ID, next), value)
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

	var value secrets.Value

	value.Version, value.State, value.Expiry = next, secrets.Ready, secrets.ExpiryUnknown

	err = s.records.MoveSecretVersion(ctx, secretID, from, value)
	if err != nil {
		record, readErr := s.readHeld(ctx, secretID)
		if readErr != nil || record.Version != next || record.State == secrets.Deleted {
			return fmt.Errorf("move secret version: %w", errors.Join(err, readErr))
		}
	}

	return nil
}

// reconcileVersions promotes any saved replacement before a caller can spend the old
// token. With from set, it can also save a replacement of that version, and returns the
// channel of a write that may still finish.
func (s *Service) reconcileVersions(
	ctx context.Context, secretID string, from uint64, value []byte,
) (secrets.Secret, <-chan struct{}, error) {
	done, err := s.wait(ctx)
	if err != nil {
		return secrets.Secret{}, nil, err
	}
	defer done()

	record, err := s.readHeld(ctx, secretID)
	switch {
	case err != nil:
		return record, nil, fmt.Errorf("recover secret version: %w", err)
	case record.State == secrets.Deleted:
		return record, nil, secrets.ErrNotFound
	}

	prefix := strings.TrimSuffix(domain.Key(s.deployment, secretID, 0), "0")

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
		late, err = s.replaceHeld(ctx, record, value)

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
