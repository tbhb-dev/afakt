// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package identity

import (
	"errors"
	"fmt"
)

// The errors of the module. None of them has a key, a token or a request in it.
var (
	ErrInvalid    = errors.New("invalid identity")
	ErrRequest    = errors.New("invalid certificate request")
	ErrNotStarted = errors.New("the module of identity hasn't started")

	// ErrCertificateUnknown means that the server didn't issue a certificate that it got,
	// or lists it no longer. Somebody else may have the authority's key.
	ErrCertificateUnknown = errors.New("the server doesn't know the certificate")

	ErrAFTokenNotFound  = errors.New("there's no such af token")
	ErrAFTokenUsed      = errors.New("the af token has been used")
	ErrAFSignInNotFound = errors.New("there's no such af sign-in")
	// ErrAFTokenRefused is for a token that ended, that isn't there, or that somebody
	// deleted: a caller of af can't do anything different for one of the three.
	ErrAFTokenRefused = errors.New("the af token has ended, or there's no such token")
	ErrAFRequest      = errors.New("the login of af is malformed")
	ErrAFNotSignedIn  = errors.New("not signed in")
	// ErrAFSignInEnded is the cause of a context that ended with its request's sign-in.
	ErrAFSignInEnded = errors.New("the request's sign-in has ended")

	ErrNoAuthority     = errors.New("the database has no authority")
	ErrAuthorityExists = errors.New("the database already has an authority")
	ErrTrustDomain     = errors.New("a deployment's trust domain never changes")
)

// Why the server can't use the authority's key. It never makes another authority for one
// of these.
var (
	ErrKeyLocked = errors.New("the secret store with the authority's key is locked")
	ErrKeyBroken = errors.New("the secret store refuses the authority's key, " +
		"or what it has isn't that key")
	ErrKeyMissing = errors.New("the database has an authority, " +
		"and the secret store is empty where its key should be")
	ErrKeyUnavailable = errors.New("the secret store can't answer for the authority's key")
	ErrNoKeyStore     = errors.New("this computer has no secret store for the authority's key: " +
		"a key file for the server's secrets helps")
)

// TrustDomainError is a configuration with another trust domain than the database has.
type TrustDomainError struct{ Configured, Kept string }

// Error names both.
func (e TrustDomainError) Error() string {
	return fmt.Sprintf("server.trust_domain is %q, and the database has %q: %v",
		e.Configured, e.Kept, ErrTrustDomain)
}

// Unwrap makes a TrustDomainError an ErrTrustDomain.
func (TrustDomainError) Unwrap() error { return ErrTrustDomain }
