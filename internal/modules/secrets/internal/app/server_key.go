// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"fmt"
	"strings"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/domain"
)

// WriteServerKey does what [secrets.ServerKeys] says.
func (s *Service) WriteServerKey(ctx context.Context, name string, key secrets.Bytes) error {
	return s.serverKey(ctx, name, func(item string) error {
		_, err := s.values.Put(ctx, item, key.Reveal())

		return err
	})
}

// ReadServerKey does what [secrets.ServerKeys] says.
func (s *Service) ReadServerKey(ctx context.Context, name string) (secrets.Bytes, error) {
	var key secrets.Bytes

	err := s.serverKey(ctx, name, func(item string) error {
		value, err := s.values.Get(ctx, item)
		key = secrets.NewBytes(value)

		return err
	})
	if err != nil {
		return secrets.Bytes{}, err
	}

	return key, nil
}

// DeleteServerKey does what [secrets.ServerKeys] says.
func (s *Service) DeleteServerKey(ctx context.Context, name string) error {
	return s.serverKey(ctx, name, func(item string) error { return s.values.Delete(ctx, item) })
}

// ListServerKeys does what [secrets.ServerKeys] says.
func (s *Service) ListServerKeys(ctx context.Context) ([]string, error) {
	var names []string

	// The item of the empty name is what the items of all names start with.
	err := s.serverKey(ctx, "", func(prefix string) error {
		items, err := s.values.List(ctx, prefix)
		for _, item := range items {
			names = append(names, strings.TrimPrefix(item, prefix))
		}

		return err
	})
	if err != nil {
		return nil, err
	}

	return names, nil
}

// serverKey takes the turn and checks the lock for one call about a key of the server.
func (s *Service) serverKey(
	ctx context.Context, name string, use func(item string) error,
) error {
	done, err := s.wait(ctx)
	if err != nil {
		return err
	}
	defer done()

	err = s.lock.Held(ctx)
	if err == nil {
		err = use(domain.ServerKey(s.deployment, name))
	}

	if err != nil {
		return fmt.Errorf("server key %s: %w", name, err)
	}

	return nil
}
