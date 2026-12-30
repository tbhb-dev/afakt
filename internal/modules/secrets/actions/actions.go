// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package actions declares what the audit log records about secrets.
package actions

import (
	"go.tbhb.dev/afakt/internal/modules/audit"
)

// The actions on secrets that the audit log records.
//
//nolint:gochecknoglobals // A struct can't be a constant.
var (
	Created = audit.Action{Name: "secrets.create", Kind: audit.Act}
	Granted = audit.Action{Name: "secrets.grant", Kind: audit.HandOver}
)

// All returns every action of secrets.
func All() []audit.Action { return []audit.Action{Created, Granted} }
