// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package audit

// Kind says what comes first, the record of an action or its effect, and what happens
// when the record can't be written. Each action has one kind.
type Kind string

// The kinds of action.
const (
	// After ends something that runs or is valid, or finds out what has happened
	// already. The effect comes first, and happens without the record too.
	After Kind = "after"
	// Change only changes rows in the server's database. One transaction has the change
	// and its record, so without the record neither happens.
	Change Kind = "change"
	// HandOver gives somebody a right or a value, or shows private content. The record
	// comes first, and without it the action fails.
	HandOver Kind = "hand-over"
	// Act does something outside the database, and has a result later. The record comes
	// first, and without it the action fails.
	Act Kind = "act"
)

// Action is what an audit record is about. The module that acts declares it, and only one
// module can claim its name.
type Action struct {
	Name string
	Kind Kind
}
