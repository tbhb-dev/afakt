// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/secrets"
)

// SecretGranter hands out the value of a secret for an LLM profile. A call can
// wait for a person at a prompt.
type SecretGranter interface {
	GrantForProfile(ctx context.Context, secretID string) (secrets.Grant, error)
}

// Resolved is what an LLM profile stood for when a model request asked. Later
// changes to the profile or its secret don't reach it.
type Resolved struct {
	Profile       models.Ref
	SecretID      string
	SecretVersion uint64
	value         func() []byte // A function, so that printing shows no value.
}

// Value returns a copy of the secret's value.
func (r Resolved) Value() []byte { return bytes.Clone(r.value()) }

// Resolve returns the secret that the profile names right now. It reads the
// profile from the database each time, and the value from memory if it can.
//
// An error with [ErrLoadPaused] comes back for each call until the pause is over.
func (s *Service) Resolve(
	ctx context.Context, projectID string, ref models.Ref,
) (Resolved, error) {
	var key models.Lookup

	key.Ref = ref

	record, grant, err := s.load(ctx, projectID, key)
	if err != nil {
		return Resolved{}, fmt.Errorf("resolve LLM profile: %w", err)
	}

	// The grant names the version, because it can be newer than the record.
	return Resolved{record.Profile.Ref, grant.SecretID, grant.Version, grant.Value}, nil
}

// load reads the profile and gets its secret, from memory or from the store.
func (s *Service) load(
	ctx context.Context, projectID string, key models.Lookup,
) (models.Record, secrets.Grant, error) {
	record, err := s.readUsable(ctx, projectID, key)
	if err != nil {
		return record, secrets.Grant{}, err
	}

	secretID := record.Profile.SecretID

	grant, err := s.memory.get(ctx, loadKey{secretID, record.SecretVersion},
		func(ctx context.Context) (secrets.Grant, error) {
			return s.granter.GrantForProfile(ctx, secretID)
		})

	switch {
	case errors.Is(err, secrets.ErrSecretNotFound):
		err = fmt.Errorf("%w: %w", models.ErrSecretMissing, err)
	case errors.Is(err, secrets.ErrNotFound), errors.Is(err, secrets.ErrUnusable):
		// The secret changed after the first read, and the profile says how.
		latest, readErr := s.readUsable(ctx, projectID, key)
		if readErr != nil {
			err = readErr
		}

		if latest.Profile.ID != "" {
			record = latest
		}
	}

	return record, grant, err
}

// readUsable reads the profile. A secret that nobody can use anymore also leaves
// memory.
func (s *Service) readUsable(
	ctx context.Context, projectID string, key models.Lookup,
) (models.Record, error) {
	record, err := s.readRecord(ctx, projectID, key)
	if err != nil {
		return record, fmt.Errorf("read LLM profile: %w", err)
	}

	err = record.CheckSecret()
	if err != nil {
		s.memory.drop(record.Profile.SecretID)
	}

	return record, err
}
