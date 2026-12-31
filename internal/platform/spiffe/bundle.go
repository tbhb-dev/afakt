// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package spiffe

import (
	"crypto/x509"
	"errors"
	"slices"

	"github.com/spiffe/go-spiffe/v2/bundle/spiffebundle"
)

// ErrBundle is the error for a trust bundle that lacks a part.
var ErrBundle = errors.New("invalid trust bundle")

// Bundle is the trust bundle of one deployment: the certificates of its authority,
// and a sequence number that goes up with each change. Token keys aren't in it.
type Bundle struct {
	domain      TrustDomain
	sequence    uint64
	authorities []*x509.Certificate
}

// NewBundle returns a bundle with at least one authority.
func NewBundle(
	domain TrustDomain,
	sequence uint64,
	authorities ...*x509.Certificate,
) (Bundle, error) {
	if domain.zero() || len(authorities) == 0 || slices.Contains(authorities, nil) {
		return Bundle{}, ErrBundle
	}

	return Bundle{domain: domain, sequence: sequence, authorities: slices.Clone(authorities)}, nil
}

// ParseBundle reads a bundle as JSON in the SPIFFE format. The trust domain isn't in
// the JSON, so the caller gives it.
func ParseBundle(domain TrustDomain, data []byte) (Bundle, error) {
	parsed, err := spiffebundle.Parse(domain.domain, data)
	if err != nil {
		return Bundle{}, ErrBundle
	}

	sequence, ok := parsed.SequenceNumber()
	if !ok {
		return Bundle{}, ErrBundle
	}

	return NewBundle(domain, sequence, parsed.X509Authorities()...)
}

// Marshal returns the bundle as JSON in the SPIFFE format.
func (b Bundle) Marshal() ([]byte, error) {
	if len(b.authorities) == 0 {
		return nil, ErrBundle
	}

	bundle := spiffebundle.FromX509Authorities(b.domain.domain, b.authorities)
	bundle.SetSequenceNumber(b.sequence)

	data, err := bundle.Marshal()
	if err != nil {
		return nil, errors.Join(ErrBundle, err)
	}

	return data, nil
}

// TrustDomain returns the deployment of the bundle.
func (b Bundle) TrustDomain() TrustDomain { return b.domain }

// Sequence returns the number of this version of the bundle. A worker never accepts
// one with a lower number than its own.
func (b Bundle) Sequence() uint64 { return b.sequence }

// Authorities returns the certificates of the authority.
func (b Bundle) Authorities() []*x509.Certificate { return slices.Clone(b.authorities) }
