// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// What a caller with a driver as its store can count on. The tests of a worker's key
// have the rest: the file, the failures of a store, and the printed forms.

package keystore_test

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/keystore"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/secretstore/secret"
)

const name = "made-up/name"

// store is a system's store in memory, which fails for a missing item as a driver can.
type store map[string][]byte

func (s store) Put(_ context.Context, name string, value []byte) error {
	s[name] = bytes.Clone(value)

	return nil
}

func (s store) Get(_ context.Context, name string) ([]byte, error) {
	value, found := s[name]
	if !found {
		return nil, secret.ErrNotFound
	}

	return bytes.Clone(value), nil
}

func (s store) Delete(_ context.Context, name string) error {
	if _, found := s[name]; !found {
		return secret.ErrNotFound
	}

	delete(s, name)

	return nil
}

func (s store) place() (keystore.Place, error) { return keystore.Item(s, name), nil }

// The key is under the caller's name, stays over a restart, and goes at a delete,
// which also succeeds without one.
func TestDriverAsStore(t *testing.T) {
	t.Parallel()

	var keeper keystore.Keeper

	kept := store{}
	first, errFirst := keeper.Key(t.Context(), kept.place)
	stored := bytes.Clone(kept[name])
	again, errAgain := new(keystore.Keeper).Key(t.Context(), kept.place)

	err := errors.Join(errFirst, errAgain,
		keeper.Delete(t.Context(), kept.place), keeper.Delete(t.Context(), kept.place))
	if err != nil {
		t.Fatal(err)
	}

	made, errMade := x509.MarshalPKCS8PrivateKey(first.Reveal())
	read, errRead := x509.MarshalPKCS8PrivateKey(again.Reveal())

	if errors.Join(errMade, errRead) != nil || !bytes.Equal(made, stored) ||
		!bytes.Equal(read, stored) || len(kept) != 0 {
		t.Error("the key isn't the stored one, or it stayed after the delete")
	}
}

// A broken key stays as it is, and no error or printed form has it.
func TestBrokenKeyIsNotInText(t *testing.T) {
	t.Parallel()

	var keeper keystore.Keeper

	broken := []byte("made-up broken key")
	kept := store{name: broken}

	got, err := keeper.Key(t.Context(), kept.place)
	if got.Reveal() != nil || !errors.Is(err, keystore.ErrBroken) ||
		!bytes.Equal(kept[name], broken) {
		t.Fatalf("a broken key: %v", err)
	}

	text := fmt.Sprintf("%v %+v %v %#v", err, err, &keeper, &keeper)
	if strings.Contains(text, string(broken)) ||
		strings.Contains(text, hex.EncodeToString(broken)) || !strings.Contains(text, "[secret]") {
		t.Error(text)
	}
}
