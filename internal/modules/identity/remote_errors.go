// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package identity

import "errors"

// Failures of the remote sign-in exchange. None includes content from the server.
var (
	ErrAFUntrusted       = errors.New("the server failed the check against the trust bundle")
	ErrAFBundle          = errors.New("the sign-in string has an invalid trust bundle")
	ErrAFUncertain       = errors.New("the connection ended after the sign-in was sent")
	ErrAFNoAnswer        = errors.New("the server could not be reached")
	ErrAFAnswer          = errors.New("the server returned an invalid sign-in")
	ErrAFWhoami          = errors.New("the server did not confirm the new certificate")
	ErrAFRemoteRefused   = errors.New("the server refused the sign-in")
	ErrAFRemoteToken     = errors.New("the sign-in token is invalid or expired")
	ErrAFRemoteTokenUsed = errors.New("another sign-in has used this token")
	ErrAFExpired         = errors.New("the saved sign-in certificate has expired")
)

// AFUsedTokenError reports the public ID of a one-time token the server already used.
type AFUsedTokenError struct{ ID string }

func (e *AFUsedTokenError) Error() string { return ErrAFRemoteTokenUsed.Error() }
func (e *AFUsedTokenError) Unwrap() error { return ErrAFRemoteTokenUsed }
