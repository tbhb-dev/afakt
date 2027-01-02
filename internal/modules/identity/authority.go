// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package identity

import (
	"crypto/x509"
	"time"
)

// Authority is what the database keeps of the server's authority. Its key is in the secret
// store.
type Authority struct {
	TrustDomain string
	Certificate []byte // DER.
	Sequence    uint64 // Of the trust bundle. It goes up with each change.
}

// Bundle is what belongs to the trust domain. It has no token keys and no secret.
type Bundle struct {
	TrustDomain string
	Authorities []*x509.Certificate
	Sequence    uint64
}

// TokenKey is what the database keeps of a key that signs tokens. Its private key is in
// the secret store.
type TokenKey struct {
	ID        string
	PublicKey []byte // PKIX, DER.
	MadeAt    time.Time
}
