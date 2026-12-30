// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package forge says why a call of a forge, such as GitHub, failed.
package forge

import "time"

// Kind names what a caller has to do something about. Its text is in afakt's own words.
type Kind string

// The ways in which a call fails.
const (
	KeyRefused  Kind = "the forge refused the App's key"
	Refused     Kind = "the forge refused: check that the App has the repository and permissions"
	Moved       Kind = "the repository was renamed or moved"
	NotBefore   Kind = "the forge allows no more calls for now"
	Unavailable Kind = "the forge doesn't answer or failed"
	Invalid     Kind = "the request can't be sent"
)

// Error is a failed call of a forge. It never holds a key, a statement, a token, or text from the forge.
type Error struct {
	Kind      Kind
	NotBefore time.Time //exhaustruct:optional // When to call again, for NotBefore and Unavailable.
}

// Error says which way it failed.
func (e *Error) Error() string { return string(e.Kind) }
