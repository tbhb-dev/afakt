// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package af

import (
	"context"
	"crypto/x509"
	"errors"
	"log/slog"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
)

var errIncomplete = errors.New("the af API needs the sign-ins, the authority, " +
	"the audit records, a log, and a clock")

// SignIns is what the module of identity does for the af API. The methods are those
// of its use cases of af's sign-ins.
type SignIns interface {
	// CheckRequest fails with [identity.ErrAFNotSignedIn] unless the certificate is
	// listed and has the key of a current sign-in.
	CheckRequest(
		ctx context.Context, afID string, presented *x509.Certificate,
	) (identity.AFCaller, error)
}

// Authority is what the checks need of the server's authority. The issuer of the
// module of identity has these methods.
type Authority interface {
	Bundle() (identity.Bundle, error)
}

// Audit writes the audit record of a refused proof. The request is refused whatever
// happens to the record.
type Audit interface {
	Refused(ctx context.Context, refusal Refusal) error
}

// Deps is what the handler calls.
type Deps struct {
	SignIns   SignIns
	Authority Authority
	Audit     Audit
	Log       *slog.Logger
	// Now is the clock that each certificate is checked by.
	Now func() time.Time
}

// Handler serves the af API.
type Handler struct{ deps Deps }

// NewHandler returns the handler.
func NewHandler(deps Deps) (*Handler, error) {
	if deps.SignIns == nil || deps.Authority == nil || deps.Audit == nil ||
		deps.Log == nil || deps.Now == nil {
		return nil, errIncomplete
	}

	return &Handler{deps: deps}, nil
}
