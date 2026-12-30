// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package errs

import "errors"

// Shared failures with distinct process exit classes.
var (
	ErrWriteRefused       = errors.New("content write refused")
	ErrMissingCredentials = errors.New("missing credentials")
	ErrTargetChanged      = errors.New("target changed")
)

// CodeError is a failure with a stable code of its own, such as
// server-unreachable. The code is a lowercase identifier with hyphens.
//
// A person reads Message as it is, without redaction. It must never have a
// value, such as a credential, or text from a vendor.
type CodeError struct{ Code, Message string }

// Error returns only the message, because the exit function puts the code in front.
func (e *CodeError) Error() string { return e.Message }
