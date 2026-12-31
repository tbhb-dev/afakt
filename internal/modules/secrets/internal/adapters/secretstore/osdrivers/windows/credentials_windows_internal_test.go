// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build windows

package windows

import (
	"crypto/rand"
	"errors"
	"slices"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/secretstore/osdrivers/secret"
)

// errortype can't tell how this type is used otherwise.
var _ error = syscall.Errno(0)

func TestFailureKinds(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		code windows.Errno
		want error
	}{
		{windows.ERROR_NOT_FOUND, secret.ErrNotFound},
		{windows.ERROR_NO_SUCH_LOGON_SESSION, secret.ErrNoStore}, // 1312
		{windows.ERROR_ACCESS_DENIED, secret.ErrDenied},
		{windows.ERROR_INVALID_PARAMETER, secret.ErrUnavailable},
	} {
		err := failure(test.code)
		if !errors.Is(err, test.want) || !errors.Is(err, test.code) {
			t.Errorf("failure(%d) = %v, want %v", test.code, err, test.want)
		}
	}
}

// The test writes into the real store, under names of its own, and deletes them.
func TestListHasOnlyAfaktsItems(t *testing.T) {
	t.Parallel()

	own := "test_" + strings.ToLower(rand.Text())
	ours, theirs, outside := "afakt/"+own+"/ours", "afakt/"+own+"/theirs", own+"/outside"
	serverKey := "afakt-server/" + own + "/ours"

	t.Cleanup(func() {
		for _, target := range []string{ours, serverKey, theirs, outside} {
			err := remove(target)
			if err != nil && !errors.Is(err, secret.ErrNotFound) {
				t.Errorf("remove %s: %v", target, err)
			}
		}
	})

	manager := NewCredentialManager()

	err := errors.Join(
		manager.Put(t.Context(), ours, []byte("made-up")),
		manager.Put(t.Context(), serverKey, []byte("made-up")),
		write(item{target: theirs, user: "somebody", head: nil, blob: []byte("made-up")}),
		write(item{target: outside, user: owner, head: nil, blob: []byte("made-up")}),
	)
	if err != nil {
		t.Fatal(err)
	}

	listed, err := manager.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Contains(listed, ours) || !slices.Contains(listed, serverKey) ||
		slices.Contains(listed, theirs) || slices.Contains(listed, outside) {
		t.Fatalf("List = %q, want %q and %q without %q and %q",
			listed, ours, serverKey, theirs, outside)
	}
}
