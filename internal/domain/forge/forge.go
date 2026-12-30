// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package forge has what goes into a call of a forge, such as GitHub, what comes back, and why one failed.
package forge

import (
	"time"

	"go.tbhb.dev/afakt/internal/domain/secret"
)

// App is a forge's App with its private key, in PEM as PKCS #1 or PKCS #8. Printing it doesn't show the key.
type App struct {
	ID  int64
	Key secret.Bytes
}

// Repository is a repository of a forge.
type Repository struct{ Owner, Name string }

// NewPull is a pull to open, from the branch Source into the branch Target of one repository.
type NewPull struct{ Source, Target, Title, Text string }

// Pull is an open pull. Head is its head commit, URL its address on the web, and ID the forge's own ID of it.
type Pull struct {
	Number    int
	ID        int64
	URL, Head string
}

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
	NotFound    Kind = "the forge has no such repository or branch"
	NotAllowed  Kind = "the forge doesn't allow this to the App"
	Rejected    Kind = "the forge refused the request"
	Blocked     Kind = "somebody else's open pull has these branches"
)

// Error is a failed call of a forge. It never holds a key, a statement, or a token. The only text from the forge in it
// is Message.
type Error struct {
	Kind      Kind
	NotBefore time.Time //exhaustruct:optional // When to call again, for NotBefore and Unavailable.
	Message   string    //exhaustruct:optional // The forge's message of a refusal, if the call keeps one.
}

// Error says which way it failed.
func (e *Error) Error() string { return string(e.Kind) }
