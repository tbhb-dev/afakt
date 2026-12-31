// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package actions declares what the audit log records about workers.
package actions

import "go.tbhb.dev/afakt/internal/modules/audit"

// TokenCreated is the action of making a token that lets a worker join.
func TokenCreated() audit.Action {
	return audit.Action{Name: "worker-tokens.create", Kind: audit.Change}
}

// TokenDeleted is the action of ending a token that nobody has used.
func TokenDeleted() audit.Action {
	return audit.Action{Name: "worker-tokens.delete", Kind: audit.After}
}

// Joined is the action of a worker that joins, also when it joins again.
func Joined() audit.Action { return audit.Action{Name: "workers.join", Kind: audit.Change} }

// Removed is the action of removing a worker.
func Removed() audit.Action { return audit.Action{Name: "workers.remove", Kind: audit.After} }

// All returns every action of workers.
func All() []audit.Action {
	return []audit.Action{TokenCreated(), TokenDeleted(), Joined(), Removed()}
}
