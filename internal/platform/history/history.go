// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package history says who changed a record, when and why, and names the event for it.
package history

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// Kind is the kind of a record, as in the API, such as "forge-connection".
type Kind string

// Project is the kind of a project.
const Project Kind = "project"

// IDPrefix is what the IDs of this kind of record start with.
func (k Kind) IDPrefix() string { return strings.ReplaceAll(string(k), "-", "_") }

// ActorKind says what made a change.
type ActorKind string

// The kinds of actor.
const (
	Operator ActorKind = "operator"
	Server   ActorKind = "server"
	Agent    ActorKind = "agent"
	Account  ActorKind = "account"
)

// Actor is who made a change. Only an agent and an account have an ID.
type Actor struct {
	Kind ActorKind
	ID   string
}

// Field is a changed field, by its name in the API, with its whole new value. An
// empty value means that the change cleared the field, and never that the history
// left the value out.
type Field struct {
	Name  string
	Value string
}

// Change is one revision of a record.
type Change struct {
	Kind      Kind
	RecordID  string
	ProjectID string // Empty for a record of the server.
	Revision  uint64
	Actor     Actor
	Reason    string // Empty if nobody gave one.
	SourceURL string // Empty if the record began in afakt.

	HappenedAt time.Time
	StoredAt   time.Time // The database sets it.
	Fields     []Field
}

// ErrInvalid is a change that the history refuses.
var ErrInvalid = errors.New("invalid change")

const maxKind, maxReason, maxSourceURL = 63, 1024, 2048

var kindPattern = regexp.MustCompile(`^[a-z]+(-[a-z]+)*$`)

// Check names the first thing that's wrong with a change that's about to be
// stored. The kind comes before the record ID, whose form depends on it.
func (c Change) Check() error {
	for _, part := range []struct {
		what  string
		valid bool
	}{
		{"kind", len(c.Kind) <= maxKind && kindPattern.MatchString(string(c.Kind))},
		{"record ID", isID(c.Kind.IDPrefix(), c.RecordID)},
		{"project ID", c.ProjectID == "" || isID(Project.IDPrefix(), c.ProjectID)},
		{"revision", c.Revision > 0},
		{"actor", c.Actor.valid()},
		{"reason", fits(c.Reason, maxReason)},
		// Only the first revision can come from outside.
		{"source URL", fits(c.SourceURL, maxSourceURL) && (c.SourceURL == "" || c.Revision == 1)},
		{"time", !c.HappenedAt.IsZero()},
		{"fields", distinct(c.Fields)},
	} {
		if !part.valid {
			return fmt.Errorf("%w: %s", ErrInvalid, part.what)
		}
	}

	return nil
}

// EventType is the type of the event for this change.
func (c Change) EventType() string { return "dev.afakt." + string(c.Kind) + ".changed" }

// Subject is the NATS subject of the event for this change.
func (c Change) Subject() string {
	project := c.ProjectID
	if project == "" {
		project = "_operator"
	}

	return "afakt.events." + project + "." + string(c.Kind) + "." + c.RecordID
}

func (a Actor) valid() bool {
	switch a.Kind {
	case Operator, Server:
		return a.ID == ""
	case Agent, Account:
		return isID(string(a.Kind), a.ID)
	default:
		return false
	}
}

// isID accepts only the form with the prefix.
func isID(prefix, value string) bool {
	identifier, err := typeid.Parse(prefix, value)

	return err == nil && identifier == value
}

// fits accepts text that both databases keep whole. The limit counts characters.
func fits(text string, limit int) bool {
	return utf8.RuneCountInString(text) <= limit && !strings.ContainsRune(text, 0)
}

func distinct(fields []Field) bool {
	seen := map[string]bool{}

	for _, field := range fields {
		if field.Name == "" || seen[field.Name] {
			return false
		}

		seen[field.Name] = true
	}

	return true
}
