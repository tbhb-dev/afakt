// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"fmt"

	serversecretsv1 "go.tbhb.dev/afakt/api/server/secrets/v1"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/domain"
)

// checkData checks data against the schema of the type. Data that doesn't fit is a
// *secrets.Error.
func checkData(kind secrets.Type, data secrets.Data) error {
	file, err := serversecretsv1.Schemas.ReadFile(string(kind) + ".json")
	if err != nil {
		return secrets.ErrUnknownType
	}

	schema, err := secrets.ParseSchema(file)
	if err != nil {
		return fmt.Errorf("check data: %w", err)
	}

	return schema.Check(data)
}

// openItem reads a stored item as data of the type. An item from before a secret had data
// doesn't fit the schema, and counts as missing. Nothing converts it.
func openItem(kind secrets.Type, item []byte) (secrets.Data, error) {
	data, err := secrets.DecodeData(item)
	if err == nil {
		err = checkData(kind, data)
	}

	if _, unfit := errors.AsType[*secrets.Error](err); unfit {
		err = secrets.ErrSecretNotFound
	}

	return data, err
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

// markMissing records that an item can't be read and never will be, so that a command no
// longer offers its secret, and asks a person to sign in again. It deletes nothing.
func (s *Service) markMissing(ctx context.Context, record secrets.Secret) error {
	err := s.lock.Held(ctx)
	if err == nil {
		err = s.records.SetSecretState(ctx, record, secrets.Missing, "secret-missing")
	}

	if err != nil {
		return fmt.Errorf("mark secret as missing: %w", err)
	}

	return nil
}

// checkRoom fails if the store can't take an item of size bytes.
func (s *Service) checkRoom(ctx context.Context, size int) error {
	done, err := s.wait(ctx)
	if err != nil {
		return err
	}
	defer done()

	caps, err := s.values.Status(ctx)
	if err == nil && caps.MaxBytes > 0 && size > caps.MaxBytes {
		err = secrets.ErrSecretTooLarge
	}

	return err
}
