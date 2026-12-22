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
