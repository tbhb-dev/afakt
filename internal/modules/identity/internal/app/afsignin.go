// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/actions"
)

// AFRecords keeps the records of af's sign-in tokens and sign-ins.
type AFRecords interface {
	// InTx runs work in a transaction that the context it gets carries.
	InTx(ctx context.Context, work func(context.Context) error) error
	AFTokenRecords

	// UseAFToken writes what used a token. It fails with identity.ErrAFTokenUsed.
	UseAFToken(ctx context.Context, token identity.AFToken) error
	// ReadAFSignIn fails with identity.ErrAFSignInNotFound.
	ReadAFSignIn(ctx context.Context, afID string) (identity.AFSignIn, error)
	// LockAFSignIn is ReadAFSignIn inside InTx, and locks the sign-in's row.
	LockAFSignIn(ctx context.Context, afID string) (identity.AFSignIn, error)
	// WriteAFSignIn writes a sign-in, over one with the same ID.
	WriteAFSignIn(ctx context.Context, signIn identity.AFSignIn) error
	ListAFSignIns(ctx context.Context) ([]identity.AFSignIn, error)
	// DeleteAFSignIn returns the computer's name of the sign-in that it deleted. It
	// fails with identity.ErrAFSignInNotFound.
	DeleteAFSignIn(ctx context.Context, afID string) (string, error)
}

// AFSignIns creates, lists and deletes the sign-in tokens and the sign-ins of af. Each
// change and its audit record are one transaction, so without the record neither happens.
type AFSignIns struct {
	records  AFRecords
	issuer   *Issuer
	log      audit.Logger
	requests *identity.AFRequests
}

// NewAFSignIns takes the records of the database that the issuer lists certificates in.
func NewAFSignIns(records AFRecords, issuer *Issuer, log audit.Logger) *AFSignIns {
	return &AFSignIns{
		records: records, issuer: issuer, log: log, requests: new(identity.AFRequests),
	}
}

// ListSignIns returns every sign-in, the one that signed in longest ago first.
func (a *AFSignIns) ListSignIns(ctx context.Context) ([]identity.AFSignIn, error) {
	signIns, err := a.records.ListAFSignIns(ctx)
	if err != nil {
		return nil, fmt.Errorf("list af sign-ins: %w", err)
	}

	return signIns, nil
}

// EnterRequest adds a request with this verified certificate to the open ones. Its
// context ends when the sign-in ends or gets another key. Call done when the request
// is over, and check the request with [AFSignIns.CheckRequest] after this call.
func (a *AFSignIns) EnterRequest(
	ctx context.Context, afID string, presented *x509.Certificate,
) (context.Context, func()) {
	return a.requests.Enter(ctx, afID, keyHash(presented))
}

// DeleteSignIn ends a sign-in on behalf of actor: its record and the entries of its
// certificates go in one transaction, and then its open requests end.
func (a *AFSignIns) DeleteSignIn(ctx context.Context, actor, afID string) error {
	var record audit.Record

	record.Actor, record.AFID = actor, afID

	err := a.end(ctx, record, func(context.Context) error { return nil })
	if err != nil {
		return fmt.Errorf("delete an af sign-in: %w", err)
	}

	return nil
}

// Logout ends the sign-in of a request's certificate, as [AFSignIns.DeleteSignIn] does.
// It fails with identity.ErrAFNotSignedIn, and ends nothing, unless that certificate's
// key is still the sign-in's. So a login with another key, right after the request's
// check, keeps its sign-in.
func (a *AFSignIns) Logout(
	ctx context.Context, afID string, presented *x509.Certificate,
) error {
	var record audit.Record

	record.Actor, record.AFID = afKind, afID
	record.AFKind, record.Proof, record.Route = afKind, "certificate", "DELETE /v1/auth/session"

	err := a.end(ctx, record, func(ctx context.Context) error {
		signIn, err := a.records.LockAFSignIn(ctx, afID)
		if errors.Is(err, identity.ErrAFSignInNotFound) ||
			err == nil && signIn.KeySHA256 != keyHash(presented) {
			return identity.ErrAFNotSignedIn
		}

		return err
	})
	if err != nil {
		return fmt.Errorf("sign af out: %w", err)
	}

	return nil
}

// end deletes a sign-in if allowed lets it, inside the transaction of the deletion.
func (a *AFSignIns) end(
	ctx context.Context, record audit.Record, allowed func(context.Context) error,
) error {
	afID := record.AFID

	err := a.records.InTx(ctx, func(ctx context.Context) error {
		err := allowed(ctx)
		if err != nil {
			return err
		}

		// The record goes first: its row's lock keeps another writer of this sign-in
		// waiting until the certificates are gone too.
		computer, err := a.records.DeleteAFSignIn(ctx, afID)
		if err != nil {
			return err
		}

		err = a.issuer.ForgetAFCertificates(ctx, afID)
		if err != nil {
			return err
		}

		record.Action, record.Computer = actions.AFSignInEnded(), computer

		return a.log.Log(ctx, record)
	})
	if err != nil {
		return err
	}

	// After the commit, as [identity.AFRequests] asks.
	a.requests.End(afID, "")

	return nil
}
