// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn

import "errors"

// IsViolation reports whether a reason that Config.Ended got says that the
// guest broke the protocol. Being slow or late, losing the connection, and
// failing the handshake don't: an honest guest can do each of them.
func IsViolation(reason error) bool {
	return errors.Is(reason, ErrLimit) ||
		errors.Is(reason, ErrStream) ||
		errors.Is(reason, ErrViolation)
}
