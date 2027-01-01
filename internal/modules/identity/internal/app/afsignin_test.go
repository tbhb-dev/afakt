// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"crypto/sha256"
	"crypto/x509"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/audit/audittest"
	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/actions"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/app"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/store"
)

const (
	signInA  = "0b6f0a57-6a2d-5c4e-9d3b-1f2a3c4d5e6a"
	signInB  = "0b6f0a57-6a2d-5c4e-9d3b-1f2a3c4d5e6b"
	operator = "uid:501"
	computer = "studio-2.local"
)

// afWorld is a running server with the use cases of af's sign-ins.
type afWorld struct {
	server  *server
	issuer  *app.Issuer
	store   *store.Store
	log     *audittest.Logger
	signIns *app.AFSignIns
}

func newAFWorld(t *testing.T) afWorld {
	t.Helper()

	server := newServer(t)
	issuer := server.start(t)
	records, log := store.New(server.db.For("identity")), new(audittest.Logger)

	return afWorld{
		server: server, issuer: issuer, store: records, log: log,
		signIns: app.NewAFSignIns(records, issuer, log),
	}
}

// signIn writes what the exchange of a token will: the record and a certificate.
func (w afWorld) signIn(t *testing.T, afID string) *x509.Certificate {
	t.Helper()

	var signIn identity.AFSignIn

	signIn.ID, signIn.SignedInAt = afID, *w.server.now
	signIn.KeySHA256, signIn.Computer = strings.Repeat("0", 2*sha256.Size), computer

	err := w.store.WriteAFSignIn(t.Context(), signIn)
	if err != nil {
		t.Fatal(err)
	}

	certificate, err := w.issuer.AFCertificate(t.Context(), afID, plainRequest(t))

	return must(t, certificate, err)
}

// signedInTwice has the sign-in A with two certificates, the latest an hour after the
// earlier one, the sign-in B, and a worker whose ID is A's.
type signedInTwice struct {
	afWorld

	earlier, latest, other, worker *x509.Certificate
}

func newSignedInTwice(t *testing.T) signedInTwice {
	t.Helper()

	var made signedInTwice

	made.afWorld = newAFWorld(t)
	made.earlier, made.other = made.signIn(t, signInA), made.signIn(t, signInB)
	made.server.advance(time.Hour)
	made.latest = made.signIn(t, signInA)
	worker, err := made.issuer.WorkerCertificate(t.Context(), signInA, plainRequest(t))
	made.worker = must(t, worker, err)

	return made
}

func (w afWorld) listSignIns(t *testing.T, want ...string) []identity.AFSignIn {
	t.Helper()

	signIns, err := w.signIns.ListSignIns(t.Context())
	got := make([]string, 0, len(signIns))

	for _, signIn := range signIns {
		got = append(got, signIn.ID)
	}

	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("ListSignIns() = %+v, %v, want %v", signIns, err, want)
	}

	return signIns
}

// Without the record, or while the certificates can't go, nothing goes.
func TestDeleteAFSignInFails(t *testing.T) {
	t.Parallel()

	world := newSignedInTwice(t)
	ctx := t.Context()

	for _, listed := range world.listSignIns(t, signInB, signInA) {
		if listed.ID == signInA && (!listed.CertificateUntil.Equal(world.latest.NotAfter) ||
			!listed.SignedInAt.Equal(*world.server.now) || listed.Computer != computer) {
			t.Errorf("the listed sign-in: %+v", listed)
		}
	}

	world.log.Err = errCrash
	unrecorded := world.signIns.DeleteSignIn(ctx, operator, signInA)
	world.log.Err, world.server.records.forget = nil, errCrash
	kept := world.signIns.DeleteSignIn(ctx, operator, signInA)

	world.listSignIns(t, signInB, signInA)

	err := world.issuer.CheckAFCertificate(ctx, signInA, world.latest)
	if !errors.Is(unrecorded, errCrash) || !errors.Is(kept, errCrash) || err != nil {
		t.Errorf("a deletion that failed: %v, %v, %v", unrecorded, kept, err)
	}
}

// A deleted sign-in has no certificate that still counts, and takes nobody with it,
// not even a worker with the same ID.
func TestDeleteAFSignIn(t *testing.T) {
	t.Parallel()

	world := newSignedInTwice(t)
	ctx := t.Context()

	err := world.signIns.DeleteSignIn(ctx, operator, signInA)
	if err != nil {
		t.Fatal(err)
	}

	for _, certificate := range []*x509.Certificate{world.earlier, world.latest} {
		err = world.issuer.CheckAFCertificate(ctx, signInA, certificate)
		if !errors.Is(err, identity.ErrCertificateUnknown) {
			t.Errorf("a certificate of the deleted sign-in: %v", err)
		}
	}

	err = errors.Join(
		world.issuer.CheckAFCertificate(ctx, signInB, world.other),
		world.issuer.CheckWorkerCertificate(ctx, signInA, world.worker),
	)
	if err != nil {
		t.Errorf("another party's certificate: %v", err)
	}

	world.listSignIns(t, signInB)

	var want audit.Record

	want.Action, want.Actor = actions.AFSignInEnded(), operator
	want.AFID, want.Computer = signInA, computer

	err = world.signIns.DeleteSignIn(ctx, operator, signInA)
	if !errors.Is(err, identity.ErrAFSignInNotFound) ||
		!reflect.DeepEqual(world.log.Records(), []audit.Record{want}) {
		t.Errorf("again: %v, and the records %+v", err, world.log.Records())
	}
}
