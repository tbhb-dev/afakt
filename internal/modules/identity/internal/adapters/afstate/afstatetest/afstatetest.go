// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afstatetest stands in for the server's part of a sign-in of af, and runs a
// whole sign-in over a system's store.
package afstatetest

import (
	"context"
	"crypto"
	"encoding/pem"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

// SignIn returns what the server's answer for this key makes, with a bundle of this
// sequence number.
func SignIn(
	tb testing.TB, authority *spiffetest.Authority, key spiffe.Key, sequence uint64,
) identity.LocalSignIn {
	tb.Helper()

	const client = "made-up-client"

	signer, signs := key.Reveal().(crypto.Signer)
	if !signs {
		tb.Fatal("not a key that signs")
	}

	party, errID := spiffe.AFID(authority.Domain, client)
	bundle, errBundle := spiffe.NewBundle(authority.Domain, sequence, authority.Certificate)
	trust, errTrust := bundle.Marshal()

	err := errors.Join(errID, errBundle, errTrust)
	if err != nil {
		tb.Fatal(err)
	}

	block := new(pem.Block)
	block.Type = "CERTIFICATE"

	block.Bytes = authority.IssueFor(tb, signer.Public(), []string{party.String()}).Raw

	return identity.LocalSignIn{
		Address: "https://af-api.example.com:8444", TrustDomain: authority.Domain.String(),
		TrustBundle: trust, ClientID: client, Certificate: string(pem.EncodeToMemory(block)),
		KeyInFile: false,
	}
}

// State is what Run needs of af's state on a computer.
type State interface {
	SignIn(ctx context.Context, wantFile bool, exchange func(
		context.Context, spiffe.Key, bool,
	) (identity.LocalSignIn, error)) error
	SignOut(
		ctx context.Context,
		revoke func(context.Context, identity.LocalSignIn, spiffe.Key) error,
	) (identity.LocalSignIn, error, error)
	Load(ctx context.Context) (identity.LocalSignIn, spiffe.Key, error)
}

// Run signs in, has 20 readers load the sign-in while daily sign-ins replace it,
// and signs out. The system has to keep a key in its store, and that store has to
// keep this run's item apart from every other.
func Run(t *testing.T, state State) {
	t.Helper()

	const readers, signIns = 20, 10

	authority := spiffetest.NewAuthority(t, "prod.example.com")
	signIn := func() {
		err := state.SignIn(t.Context(), false,
			func(_ context.Context, key spiffe.Key, _ bool) (identity.LocalSignIn, error) {
				return SignIn(t, authority, key, 1), nil
			})
		if err != nil {
			t.Error(err)
		}
	}

	t.Cleanup(func() {
		// The test's context has ended here.
		_, _, err := state.SignOut(context.WithoutCancel(t.Context()), nil)
		if err != nil {
			t.Error(err)
		}
	})

	signIn()

	var (
		group sync.WaitGroup
		done  atomic.Bool
	)

	for range readers {
		group.Go(func() { read(t, state, &done) })
	}

	for range signIns {
		signIn()
	}

	done.Store(true)
	group.Wait()

	_, _, err := state.SignOut(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}

	_, _, err = state.Load(t.Context())
	if !errors.Is(err, identity.ErrNotSignedIn) {
		t.Error(err)
	}
}

// read loads the sign-in, at least once, until done.
func read(t *testing.T, state State, done *atomic.Bool) {
	t.Helper()

	for again := true; again; again = !done.Load() {
		got, _, err := state.Load(t.Context())
		if err != nil || got.KeyInFile {
			t.Error(err, got.KeyInFile)

			return
		}
	}
}
