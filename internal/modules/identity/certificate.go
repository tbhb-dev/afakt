// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package identity

import "time"

// ListedCertificate is the server's entry for a certificate that it issued to a worker. A
// certificate counts only if it agrees with its entry in all of the first three fields.
type ListedCertificate struct {
	WorkerID  string
	Serial    string // In hexadecimal.
	KeySHA256 string // Of the public key, in hexadecimal.
	// ValidUntil is the certificate's end, after which the entry goes.
	ValidUntil time.Time
}
