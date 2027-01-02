// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"strings"
	"time"
	"uuid"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/actions"
)

const (
	// afKind is the only kind of sign-in of af, and the actor of its records.
	afKind = "superuser"
	// afIDVersion is the version of the UUID that af derives, as RFC 0027 has it.
	afIDVersion = 5
	// A computer's name has at most so many of these.
	maxComputer   = 63
	computerRunes = "abcdefghijklmnopqrstuvwxyz0123456789.-"
)

// Login exchanges a sign-in token for a certificate of 24 hours, and returns it with
// the current trust bundle. One transaction uses the token, writes the sign-in, lists
// the certificate and writes the audit record, so a login that fails leaves the token
// and an earlier sign-in as they were. The same token, ID and key get a certificate
// again until the token ends, while that sign-in is the current one.
//
// It fails with identity.ErrAFRequest, identity.ErrAFTokenRefused, or
// identity.ErrAFTokenUsed, which each get an audit record too.
func (a *AFSignIns) Login(
	ctx context.Context, login identity.AFLogin,
) (*x509.Certificate, identity.Bundle, error) {
	var (
		certificate *x509.Certificate
		bundle      identity.Bundle
	)

	key, err := a.checkLogin(login)
	if err == nil {
		// Before the transaction, because it takes the issuer's mutex.
		bundle, err = a.issuer.Bundle()
	}

	if err == nil {
		err = a.records.InTx(ctx, func(ctx context.Context) error {
			certificate, err = a.exchange(ctx, login, key)

			return err
		})
	}

	if err != nil {
		err = a.refused(ctx, login, key, err)

		return nil, identity.Bundle{}, fmt.Errorf("sign af in: %w", err)
	}

	// After the commit, the requests with an earlier key of this sign-in end.
	a.requests.End(login.AFID, key)

	return certificate, bundle, nil
}

// checkLogin checks the form of what af sent, and returns the hash of its public key.
// No error quotes any of it, because a caller can put a secret into each field.
func (a *AFSignIns) checkLogin(login identity.AFLogin) (string, error) {
	// It checks the request's own signature and that the key is ECDSA P-256.
	public, err := a.issuer.deps.PKI.RequestKey(login.Request)
	if err != nil {
		return "", fmt.Errorf("%w: %w", identity.ErrAFRequest, err)
	}

	parsed, err := uuid.Parse(login.AFID)
	if err != nil || parsed.String() != login.AFID || parsed[6]>>4 != afIDVersion ||
		parsed[8]>>6 != 2 {
		return "", fmt.Errorf("%w: the ID isn't a version 5 UUID", identity.ErrAFRequest)
	}

	if login.Computer == "" || len(login.Computer) > maxComputer ||
		strings.Trim(login.Computer, computerRunes) != "" {
		return "", fmt.Errorf("%w: the computer's name", identity.ErrAFRequest)
	}

	// A key that RequestKey took always has this form.
	der, err := x509.MarshalPKIXPublicKey(public)

	return hashKey(der), err
}

// exchange is the part of [AFSignIns.Login] inside its transaction. Nothing here waits
// for the issuer's mutex.
func (a *AFSignIns) exchange(
	ctx context.Context, login identity.AFLogin, key string,
) (*x509.Certificate, error) {
	token, use, err := a.judge(ctx, login, key)
	if err != nil {
		return nil, err
	}

	// The lock keeps a deletion and another key waiting until the certificate is listed.
	signIn, err := a.records.LockAFSignIn(ctx, login.AFID)
	if err != nil && !errors.Is(err, identity.ErrAFSignInNotFound) {
		return nil, err
	}

	switch {
	case use == identity.TokenFresh:
		err = a.replace(ctx, token, signIn.KeySHA256)
		if err != nil {
			return nil, err
		}
	case signIn.KeySHA256 != key: // Deleted, or another key has replaced it.
		return nil, tokenUsed(token.ID)
	}

	certificate, err := a.issuer.AFCertificate(ctx, login.AFID, login.Request)
	if err != nil {
		return nil, err
	}

	record := loginRecord(login, key)
	record.Actor, record.Serial = afKind, certificate.SerialNumber.Text(serialBase)
	record.AFKind, record.Proof = afKind, "sign-in-token"

	return certificate, a.log.Log(ctx, record)
}

// judge locks the token, and says whether it's fresh for this caller or a repeat. It
// returns a fresh one as this login uses it.
func (a *AFSignIns) judge(
	ctx context.Context, login identity.AFLogin, key string,
) (identity.AFToken, identity.TokenUse, error) {
	// Every other login with this token waits here.
	token, err := a.records.LockAFToken(ctx, login.TokenID)
	if errors.Is(err, identity.ErrAFTokenNotFound) {
		return token, 0, identity.ErrAFTokenRefused
	}

	if err != nil {
		return token, 0, err
	}

	// After the lock, so that a login that waited for it can't pass the end.
	now := a.issuer.deps.Now().UTC().Truncate(time.Microsecond)
	// The caller is the ID and the key together.
	use := identity.JudgeTokenUse(identity.OneTimeToken{
		ExpiresAt: token.ExpiresAt, UsedAt: token.UsedAt,
		UsedBy: []byte(token.AFID + " " + token.KeySHA256),
	}, []byte(login.AFID+" "+key), now)

	switch use {
	case identity.TokenUsedByOther:
		return token, use, tokenUsed(token.ID)
	case identity.TokenEnded:
		return token, use, identity.ErrAFTokenRefused
	case identity.TokenFresh:
		token.UsedAt, token.AFID = now, login.AFID
		token.KeySHA256, token.Computer = key, login.Computer
	case identity.TokenRepeat:
	}

	return token, use, nil
}

// tokenUsed names the token that another login used.
func tokenUsed(tokenID string) error {
	return fmt.Errorf("%w: %s", identity.ErrAFTokenUsed, tokenID)
}

// replace uses a fresh token up, and writes its sign-in. before is the key of the
// sign-in with this ID, or empty without one.
func (a *AFSignIns) replace(ctx context.Context, token identity.AFToken, before string) error {
	var signIn identity.AFSignIn

	signIn.ID, signIn.SignedInAt = token.AFID, token.UsedAt
	signIn.KeySHA256, signIn.Computer = token.KeySHA256, token.Computer

	err := a.records.UseAFToken(ctx, token)
	if err == nil {
		// The row comes before the certificates: its lock makes another writer of this
		// ID wait, also one that had no row to lock.
		err = a.records.WriteAFSignIn(ctx, signIn)
	}

	if err != nil || before == token.KeySHA256 {
		return err
	}

	// Another key's certificates go, and also any that have no sign-in.
	return a.issuer.ForgetAFCertificates(ctx, token.AFID)
}

// refused writes the record of a login that was refused, and returns err. A failure of
// the server has none.
func (a *AFSignIns) refused(
	ctx context.Context, login identity.AFLogin, key string, err error,
) error {
	record := loginRecord(login, key)

	switch {
	case errors.Is(err, identity.ErrAFTokenUsed):
		record.Rule = "token-used"
	case errors.Is(err, identity.ErrAFTokenRefused):
		record.Rule = "token-refused"
	case errors.Is(err, identity.ErrAFRequest):
		// Only what has its form goes into a record.
		record.Rule, record.AFID, record.Computer = "request-malformed", "", ""
	default:
		return err
	}

	// The record also gets written when the caller has gone.
	return errors.Join(err, a.log.Log(context.WithoutCancel(ctx), record))
}

func loginRecord(login identity.AFLogin, key string) audit.Record {
	var record audit.Record

	record.Action, record.Address, record.Route = actions.AFSignedIn(), login.Address, "POST /v1/auth/login"
	record.AFTokenID, record.AFID = login.TokenID, login.AFID
	record.Computer, record.KeySHA256 = login.Computer, key

	return record
}

// CheckRequest returns the sign-in of a request on the af API, by the verified
// certificate of its connection. The caller has checked the certificate's signature,
// times and ID, and passes that ID. It fails with identity.ErrAFNotSignedIn unless the
// certificate is listed and has the key of a current sign-in. It reads the tables each
// time.
func (a *AFSignIns) CheckRequest(
	ctx context.Context, afID string, presented *x509.Certificate,
) (identity.AFCaller, error) {
	var caller identity.AFCaller

	err := a.issuer.CheckAFCertificate(ctx, afID, presented)
	if errors.Is(err, identity.ErrCertificateUnknown) {
		// The cause stays, because only such a certificate can be a forged one.
		return caller, fmt.Errorf("%w: %w", identity.ErrAFNotSignedIn, err)
	}

	if err != nil {
		return caller, fmt.Errorf("check a request of af: %w", err)
	}

	signIn, err := a.records.ReadAFSignIn(ctx, afID)

	switch {
	case errors.Is(err, identity.ErrAFSignInNotFound):
		return caller, identity.ErrAFNotSignedIn
	case err != nil:
		return caller, fmt.Errorf("check a request of af: %w", err)
	case signIn.KeySHA256 != keyHash(presented):
		return caller, identity.ErrAFNotSignedIn
	}

	caller.ID, caller.Computer, caller.Kind = signIn.ID, signIn.Computer, afKind
	caller.CertificateUntil = presented.NotAfter

	return caller, nil
}
