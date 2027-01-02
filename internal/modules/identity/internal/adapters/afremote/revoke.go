// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afremote

import (
	"context"
	"errors"
	"net/http"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

// Revoke asks the saved sign-in's server to end the session.
func Revoke(ctx context.Context, saved identity.LocalSignIn, key spiffe.Key, now time.Time) error {
	domain, err := spiffe.ParseTrustDomain(saved.TrustDomain)
	if err != nil {
		return identity.ErrBrokenSignIn
	}

	trust, err := spiffe.ParseBundle(domain, saved.TrustBundle)
	if err != nil {
		return identity.ErrBrokenSignIn
	}

	wanted, err := spiffe.AFID(domain, saved.ClientID)
	if err != nil {
		return identity.ErrBrokenSignIn
	}

	certificate, err := spiffe.ChainFor(saved.Certificate, wanted, key)
	if err != nil {
		return identity.ErrBrokenSignIn
	}

	if !now.Before(certificate.Leaf.NotAfter) {
		return identity.ErrAFExpired
	}

	client, closeClient, err := connect(saved.Address, trust, certificate)
	if err != nil {
		return identity.ErrAFNoAnswer
	}

	defer closeClient()

	response, err := client.DeleteSession(ctx)
	if _, refused := errors.AsType[*sdk.Error](err); refused {
		return identity.ErrAFRemoteRefused
	}

	if err != nil {
		return identity.ErrAFNoAnswer
	}

	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusNoContent {
		return identity.ErrAFRemoteRefused
	}

	return nil
}
