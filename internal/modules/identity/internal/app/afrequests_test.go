// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"context"
	"crypto/x509"
	"errors"
	"reflect"
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/actions"
)

// enter opens a request with a certificate, and returns its context.
func (w afWorld) enter(
	t *testing.T, afID string, certificate *x509.Certificate,
) context.Context {
	t.Helper()

	ctx, done := w.signIns.EnterRequest(t.Context(), afID, certificate)
	t.Cleanup(done)

	return ctx
}

func ended(ctx context.Context) bool {
	return errors.Is(context.Cause(ctx), identity.ErrAFSignInEnded)
}

// signInAgain signs A in with a new token, and returns the certificate.
func (w afWorld) signInAgain(t *testing.T, login identity.AFLogin) *x509.Certificate {
	t.Helper()

	token, _ := w.create(t)
	login.TokenID = token.ID
	certificate, _, err := w.login(t, login)

	return must(t, certificate, err)
}

// A login with another key ends the open requests of the sign-in, once it's
// committed. A login with the same key, and one that fails, end none.
func TestAFRequestsEndWithTheirKey(t *testing.T) {
	t.Parallel()

	world, login, first := loggedIn(t)
	open := world.enter(t, signInA, first)
	world.signInAgain(t, login)

	other := login
	other.Request = plainRequest(t)
	token, _ := world.create(t)
	other.TokenID, world.log.Err = token.ID, errCrash
	failed := world.refusal(t, other)
	world.log.Err = nil

	if !errors.Is(failed, errCrash) || open.Err() != nil {
		t.Fatalf("the same key, and a failed login: %v, %v", failed, context.Cause(open))
	}

	certificate, _, err := world.login(t, other)
	certificate = must(t, certificate, err)

	if !ended(open) || world.enter(t, signInA, certificate).Err() != nil {
		t.Errorf("another key: %v", context.Cause(open))
	}
}

// A deletion ends the open requests of its sign-in, unless it fails.
func TestAFRequestsEndWithADeletion(t *testing.T) {
	t.Parallel()

	world, _, certificate := loggedIn(t)
	other := world.signIn(t, signInB)
	open, others := world.enter(t, signInA, certificate), world.enter(t, signInB, other)
	world.log.Err = errCrash
	failed := world.signIns.DeleteSignIn(t.Context(), operator, signInA)
	world.log.Err = nil

	if !errors.Is(failed, errCrash) || open.Err() != nil {
		t.Fatalf("a failed deletion: %v, %v", failed, context.Cause(open))
	}

	err := world.signIns.DeleteSignIn(t.Context(), operator, signInA)
	if err != nil || !ended(open) || others.Err() != nil {
		t.Errorf("a deletion: %v, %v, %v", err, context.Cause(open), others.Err())
	}
}

// A logout ends its own sign-in and that one's open requests, and no other one.
func TestAFLogout(t *testing.T) {
	t.Parallel()

	world, _, certificate := loggedIn(t)
	other := world.signIn(t, signInB)
	open, others := world.enter(t, signInA, certificate), world.enter(t, signInB, other)

	err := world.signIns.Logout(t.Context(), signInA, certificate)
	_, checked := world.signIns.CheckRequest(t.Context(), signInA, certificate)

	if err != nil || !errors.Is(checked, identity.ErrAFNotSignedIn) ||
		!ended(open) || others.Err() != nil || len(world.listSignIns(t, signInB)) != 1 {
		t.Errorf("a logout: %v, %v, %v", err, checked, others.Err())
	}

	var want audit.Record

	want.Action, want.Actor = actions.AFSignInEnded(), superuser
	want.AFID, want.Computer = signInA, computer
	want.AFKind, want.Proof, want.Route = superuser, "certificate", "DELETE /v1/auth/session"

	if records := world.log.Records(); !reflect.DeepEqual(records[len(records)-1], want) {
		t.Errorf("the record %+v", records[len(records)-1])
	}
}

// A logout with a certificate of an earlier key, or after its sign-in is gone, ends
// nothing. One that fails says no less than that it failed.
func TestAFLogoutRefused(t *testing.T) {
	t.Parallel()

	world, login, earlier := loggedIn(t)
	login.Request = plainRequest(t)
	current := world.signInAgain(t, login)
	before := world.listSignIns(t, signInA)
	open := world.enter(t, signInA, current)

	for _, afID := range []string{signInA, signInB} {
		err := world.signIns.Logout(t.Context(), afID, earlier)
		if !errors.Is(err, identity.ErrAFNotSignedIn) {
			t.Errorf("an earlier key: %v", err)
		}
	}

	world.server.records.forget = errCrash
	failed := world.signIns.Logout(t.Context(), signInA, current)

	if !errors.Is(failed, errCrash) || errors.Is(failed, identity.ErrAFNotSignedIn) ||
		open.Err() != nil || !slices.Equal(world.listSignIns(t, signInA), before) {
		t.Errorf("afterwards: %v, %v", failed, context.Cause(open))
	}
}
