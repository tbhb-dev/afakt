// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/actions"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/ownership"
)

func TestServerKey(t *testing.T) {
	t.Parallel()

	fix := newFixture()
	ctx, key := t.Context(), secrets.NewBytes([]byte(madeUpValue))

	_, err := fix.service.ReadServerKey(ctx, "authority")
	if !errors.Is(err, secrets.ErrSecretNotFound) {
		t.Errorf("a key that nobody wrote: %v", err)
	}

	err = fix.service.WriteServerKey(ctx, "authority", key)
	if err != nil {
		t.Fatal(err)
	}

	err = fix.service.WriteServerKey(ctx, "authority", secrets.NewBytes([]byte("another")))
	if !errors.Is(err, secrets.ErrSecretExists) || strings.Contains(fmt.Sprint(err), "another") {
		t.Errorf("a second key of one name: %v", err)
	}

	read, err := fix.service.ReadServerKey(ctx, "authority")
	if err != nil || string(read.Reveal()) != madeUpValue {
		t.Errorf("ReadServerKey() = %v, %v", read, err)
	}

	if printed := fmt.Sprintf("%v %+v", read, read); strings.Contains(printed, madeUpValue) {
		t.Error("a key prints as it is")
	}
}

func TestDeleteServerKey(t *testing.T) {
	t.Parallel()

	fix := newFixture()
	ctx := t.Context()

	err := fix.service.WriteServerKey(ctx, "authority", secrets.NewBytes([]byte(madeUpValue)))
	if err != nil {
		t.Fatal(err)
	}

	for range 2 {
		err = fix.service.DeleteServerKey(ctx, "authority")
		if err != nil {
			t.Error(err)
		}
	}

	_, err = fix.service.ReadServerKey(ctx, "authority")
	if !errors.Is(err, secrets.ErrSecretNotFound) {
		t.Errorf("a deleted key: %v", err)
	}
}

// The list has the names of the server's keys, and nothing of the values of secrets.
func TestListServerKeys(t *testing.T) {
	t.Parallel()

	fix := newFixture()
	ctx := t.Context()

	names, err := fix.service.ListServerKeys(ctx)
	if err != nil || len(names) != 0 {
		t.Errorf("a store without a key: %q, %v", names, err)
	}

	for _, name := range []string{"token-b", "authority"} {
		err = fix.service.WriteServerKey(ctx, name, secrets.NewBytes([]byte(madeUpValue)))
		if err != nil {
			t.Fatal(err)
		}
	}

	_, err = fix.values.Put(ctx, domain.Key("d1", "secret", 1), []byte("a secret's value"))
	if err == nil {
		_, err = fix.values.Put(ctx, domain.ServerKey("d2", "authority"), []byte("another's"))
	}

	if err != nil {
		t.Fatal(err)
	}

	names, err = fix.service.ListServerKeys(ctx)
	if err != nil || !slices.Equal(names, []string{"authority", "token-b"}) {
		t.Errorf("ListServerKeys() = %q, %v", names, err)
	}

	fix.values.Fail(secrets.ErrSecretStoreLocked)

	_, err = fix.service.ListServerKeys(ctx)
	if !errors.Is(err, secrets.ErrSecretStoreLocked) {
		t.Errorf("a locked store: %v", err)
	}
}

// Recover deletes the value of a create that stopped before its record. The server's key
// has no record either, and stays.
func TestRecoverLeavesServerKeys(t *testing.T) {
	t.Parallel()

	fix := newFixture()
	ctx := t.Context()

	err := fix.service.WriteServerKey(ctx, "authority", secrets.NewBytes([]byte(madeUpValue)))
	if err != nil {
		t.Fatal(err)
	}

	var entry audit.Record

	entry.Action, entry.SecretID = actions.Created(), secrets.NewID(time.Unix(1, 0), idbytes.New())
	fix.database.entries = append(fix.database.entries, entry)
	orphan := domain.Key("d1", entry.SecretID, 1)

	_, err = fix.values.Put(ctx, orphan, []byte("left behind"))
	if err != nil {
		t.Fatal(err)
	}

	err = fix.service.Recover(ctx)
	if err != nil {
		t.Fatal(err)
	}

	_, err = fix.values.Get(ctx, orphan)
	if !errors.Is(err, secrets.ErrSecretNotFound) {
		t.Errorf("the orphan: %v", err)
	}

	read, err := fix.service.ReadServerKey(ctx, "authority")
	if err != nil || string(read.Reveal()) != madeUpValue {
		t.Errorf("after Recover: %v", err)
	}

	if strings.Contains(fix.output.String(), "kept a secret value") {
		t.Error("Recover saw the server's key")
	}
}

// A server without the lock of its database reaches none of its keys.
func TestServerKeyNeedsTheLock(t *testing.T) {
	t.Parallel()

	fix := newFixture()
	ctx := t.Context()

	for _, state := range []struct{ held, want error }{
		{ownership.ErrServerLockLost, ownership.ErrServerLockLost},
		{ownership.ErrUnavailable, secrets.ErrSecretStoreUnavailable},
	} {
		fix.lock.err = state.held

		write := fix.service.WriteServerKey(ctx, "authority", secrets.NewBytes([]byte("k")))
		_, read := fix.service.ReadServerKey(ctx, "authority")

		_, list := fix.service.ListServerKeys(ctx)

		for _, err := range []error{
			write, read, list, fix.service.DeleteServerKey(ctx, "authority"),
		} {
			if !errors.Is(err, state.want) {
				t.Errorf("with %v: %v", state.held, err)
			}
		}
	}

	fix.check(t, 0)
}
