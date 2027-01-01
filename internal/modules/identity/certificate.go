// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package identity

import "time"

// ListedCertificate is the server's entry for a certificate that it issued. A
// certificate counts only if it agrees with its entry in all of the first three fields.
type ListedCertificate struct {
	SubjectID string // The path of the SPIFFE ID, such as "worker/ID".
	Serial    string // In hexadecimal.
	KeySHA256 string // Of the public key, in hexadecimal.
	// ValidUntil is the certificate's end, after which the entry goes.
	ValidUntil time.Time
}
