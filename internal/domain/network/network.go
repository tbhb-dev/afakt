// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package network defines why a connection to a destination is refused.
package network

import "errors"

var (
	// ErrDenied reports that a workload may not connect to a destination.
	ErrDenied = errors.New("egress destination denied")
	// ErrInvalidTarget reports a name or a port that no connection can have.
	ErrInvalidTarget = errors.New("invalid egress target")
)

// DeniedError is the [ErrDenied] for an address.
type DeniedError struct {
	// Kind says in a fixed text what the address is, such as "private address".
	Kind string
	// Reason wraps ErrDenied, and has the address and the rule.
	Reason error
}

func (e *DeniedError) Error() string { return e.Reason.Error() }

// Unwrap returns Reason.
func (e *DeniedError) Unwrap() error { return e.Reason }
