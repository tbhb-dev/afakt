// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afremote_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/adapters/afremote"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/adapters/afstate"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/adapters/afstate/afstatetest"
	"go.tbhb.dev/afakt/internal/platform/joinstring"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/secretstore/secret"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

type noStore struct{ afstate.SystemStore }

func (noStore) ForbidPrompts() error { return secret.ErrNoStore }

type preserveCase struct {
	name string
	want error
}

func TestKeepsSignInUntilConfirmed(t *testing.T) {
	t.Parallel()

	for _, trial := range []preserveCase{
		{trialRefused, identity.ErrAFRemoteTokenUsed},
		{trialWrongKey, identity.ErrAFAnswer},
		{trialWhoami, identity.ErrAFWhoami},
	} {
		t.Run(trial.name, func(t *testing.T) {
			t.Parallel()

			checkPreserved(t, trial)
		})
	}
}

func checkPreserved(t *testing.T, trial preserveCase) {
	t.Helper()

	authority := spiffetest.NewAuthority(t, domain)
	folder := filepath.Join(t.TempDir(), "af")
	state := afstate.New(folder, noStore{SystemStore: nil})

	err := state.SignIn(t.Context(), true, func(
		_ context.Context, key spiffe.Key, _ bool,
	) (identity.LocalSignIn, error) {
		return afstatetest.SignIn(t, authority, key, 1), nil
	})
	if err != nil {
		t.Fatal(err)
	}

	recordFile, keyFile := filepath.Join(
		folder,
		"signin.json",
	), filepath.Join(
		folder,
		"af.key",
	)
	before, keyBefore := fileBytes(t, recordFile), fileBytes(t, keyFile)

	_, key, err := state.Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	private, ok := key.Reveal().(*ecdsa.PrivateKey)
	if !ok {
		t.Fatal("the fixture did not make an ECDSA key")
	}

	server, _ := serve(t, authority, private.Public(), trial.name, nil)
	bundle := bundleAt(t, authority, 2)

	err = state.SignIn(t.Context(), true, func(
		ctx context.Context, key spiffe.Key, _ bool,
	) (identity.LocalSignIn, error) {
		return afremote.Exchange(ctx, joinstring.JoinString{
			Address: server.URL, TrustDomain: domain, TrustBundle: bundle,
			JoinToken: spiffe.NewSecret(sampleProof),
		}, clientID, "Lab.\n\x1b[2J-Desk", key)
	})
	if !errors.Is(err, trial.want) {
		t.Fatalf("sign-in = %v, want %v", err, trial.want)
	}

	if !bytes.Equal(before, fileBytes(t, recordFile)) ||
		!bytes.Equal(keyBefore, fileBytes(t, keyFile)) {
		t.Fatal("the unconfirmed exchange changed the sign-in or key")
	}
}

func fileBytes(t *testing.T, file string) []byte {
	t.Helper()

	data, err := os.ReadFile(filepath.Clean(file))
	if err != nil {
		t.Fatal(err)
	}

	return data
}
