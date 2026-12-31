// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktworker

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/secretstore"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/secretstore/osdrivers/secret"
)

// memory is a driver with one item at most, or one that fails.
type memory struct {
	secret.Unavailable

	items map[string][]byte
	err   error
}

func (m *memory) Status(context.Context) (secret.Capabilities, error) {
	var none secret.Capabilities

	return none, m.err
}

func (m *memory) Put(_ context.Context, key string, value []byte) error {
	if _, there := m.items[key]; there {
		return secret.ErrExists
	}

	m.items[key] = bytes.Clone(value)

	return m.err
}

func (m *memory) Get(_ context.Context, key string) ([]byte, error) {
	value, there := m.items[key]
	if !there && m.err == nil {
		return nil, secret.ErrNotFound
	}

	return value, m.err
}

func (m *memory) Delete(_ context.Context, key string) error {
	delete(m.items, key)

	return m.err
}

func TestModule(t *testing.T) {
	t.Parallel()

	const name, value = "afakt-worker/made-up", "made-up-value"

	ctx, driver := t.Context(), &memory{
		Unavailable: secret.Unavailable{}, items: map[string][]byte{}, err: nil,
	}
	module := &Module{secretstore.New(driver)}

	written := module.Write(ctx, name, []byte(value))
	again := module.Write(ctx, name, []byte("another"))
	read, err := module.Read(ctx, name)

	if errors.Join(written, err) != nil || string(read) != value ||
		!errors.Is(again, secrets.ErrSecretExists) {
		t.Fatalf("write: %v, again: %v, read: %q, %v", written, again, read, err)
	}

	err = errors.Join(module.Delete(ctx, name), module.Delete(ctx, name))
	_, missing := module.Read(ctx, name)

	if err != nil || !errors.Is(missing, secrets.ErrSecretNotFound) {
		t.Fatalf("delete: %v, read after it: %v", err, missing)
	}

	driver.err = secret.ErrLocked
	_, read1 := module.Read(ctx, name)

	for call, failed := range map[string]error{
		"Write":  module.Write(ctx, name, []byte(value)),
		"Read":   read1,
		"Delete": module.Delete(ctx, name),
	} {
		if !errors.Is(failed, secrets.ErrSecretStoreLocked) {
			t.Errorf("%s of a locked store: %v", call, failed)
		}
	}
}
