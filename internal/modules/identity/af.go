// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package identity

import "time"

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
