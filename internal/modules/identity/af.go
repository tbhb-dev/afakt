// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package identity

import (
	"time"

	"go.tbhb.dev/afakt/internal/modules/secrets"
)

// AFJoinPrefix starts the pasted string that signs af in to a server.
const AFJoinPrefix = "afakt_af_"

// AFToken is the server's record of one sign-in token of af, which works once. It has
// neither the signed token nor a hash of it.
type AFToken struct {
	ID        string // From a random version 4 UUID, as the token's subject has it.
	CreatedAt time.Time
	ExpiresAt time.Time
	// The rest is empty until a sign-in has used the token, and stays when that
	// sign-in is gone.
	UsedAt    time.Time
	AFID      string // The sign-in's ID.
	KeySHA256 string // Of the sign-in's public key, as [ListedCertificate] has it.
	Computer  string // The computer's name.
}

// AFSignIn is one current sign-in of af.
type AFSignIn struct {
	ID         string // The version 5 UUID that af derived, in its canonical form.
	SignedInAt time.Time
	KeySHA256  string // Of the current public key, as [ListedCertificate] has it.
	Computer   string // The computer's name.
	// CertificateUntil is the end of the newest listed certificate, and zero without
	// one. Reading fills it from the list, and writing ignores it.
	CertificateUntil time.Time
}

// AFLogin is one request of af to exchange a sign-in token for a certificate. The caller
// has checked the token's signature, subject, audience and end.
type AFLogin struct {
	TokenID string
	AFID    string // The sign-in's ID, as af derived it.
	// Computer is the computer's name, and Address is the caller's network address.
	Computer, Address string
	Request           secrets.Bytes // The certificate request, in PEM.
}

// AFCaller is the sign-in that a request on the af API comes from.
type AFCaller struct {
	ID, Computer     string
	Kind             string    // From the current sign-in, which can only be superuser.
	CertificateUntil time.Time // The end of the certificate that the request has.
}
