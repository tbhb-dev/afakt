// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package secret describes the records afakt keeps about credentials and the
// format of a saved Codex sign-in.
package secret

import (
	"errors"
	"regexp"
	"slices"
	"time"

	"go.tbhb.dev/afakt/internal/domain/typeid"
)

const idPrefix = "secret"

// NewID creates a secret TypeID over a UUIDv7 of the supplied time and random bytes.
func NewID(now time.Time, random [10]byte) string { return typeid.New(idPrefix, now, random) }

// State says whether a secret's value can be used.
type State string

// Secret states. Deleted is final.
const (
	Ready         State = "ready"
	Unchecked     State = "unchecked" // Nothing has checked or used the value yet.
	NeedsRotation State = "needs-rotation"
	Missing       State = "missing" // The store has no value for the record.
	Deleted       State = "deleted"
)

// Deleting again changes only the reason, such as after a late cleanup.
var transitions = map[State][]State{ //nolint:gochecknoglobals // Allowed secret transitions.
	Ready:         {NeedsRotation, Missing, Deleted},
	Unchecked:     {Ready, NeedsRotation, Missing, Deleted},
	NeedsRotation: {Missing, Deleted},
	Missing:       {Deleted},
	Deleted:       {Deleted},
}

// Expiry says how sure afakt is about the time when a person has to act.
type Expiry string

// Expiry confidences. Only the first two come with a time.
const (
	ExpiryExact     Expiry = "exact"
	ExpiryEstimated Expiry = "estimated"
	ExpiryUnknown   Expiry = "unknown"
	ExpiryNone      Expiry = "none"
)

// Value describes one version of a secret's value, without the value.
type Value struct {
	Version   uint64
	State     State
	ExpiresAt time.Time
	Expiry    Expiry
}

// Secret is the record of a secret. Revision grows with every change to it.
// Times that haven't happened are zero.
type Secret struct {
	Value

	ID, ProjectID, Name  string
	Type                 Type
	StateReason          string // An error code.
	Revision             uint64
	CreatedAt, RotatedAt time.Time
}

// Errors from secret records.
var (
	ErrInvalidName = errors.New("invalid secret name")
	ErrNotFound    = errors.New("secret not found")
	ErrNameTaken   = errors.New("secret name already exists in the project")
	ErrStale       = errors.New("the secret changed or was deleted")
	ErrTransition  = errors.New("invalid secret state transition")
)

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)

// CheckName checks the name of a secret against the database's naming rule.
func CheckName(name string) error {
	if !namePattern.MatchString(name) {
		return ErrInvalidName
	}

	return nil
}

// CheckTransition rejects a state change that the lifecycle doesn't have.
func CheckTransition(from, next State) error {
	if !slices.Contains(transitions[from], next) {
		return ErrTransition
	}

	return nil
}
