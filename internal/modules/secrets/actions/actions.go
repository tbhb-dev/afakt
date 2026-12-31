// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package actions declares what the audit log records about secrets.
package actions

import (
	"go.tbhb.dev/afakt/internal/modules/audit"
)

// Created is the action of storing a new secret value.
func Created() audit.Action { return audit.Action{Name: "secrets.create", Kind: audit.Act} }

// Granted is the action of granting a part of afakt use of a secret.
func Granted() audit.Action { return audit.Action{Name: "secrets.grant", Kind: audit.HandOver} }

// All returns every action of secrets.
func All() []audit.Action { return []audit.Action{Created(), Granted()} }
