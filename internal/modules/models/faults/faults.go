// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package faults declares the faults of model providers.
package faults

import "go.tbhb.dev/afakt/internal/platform/faults"

// ProviderUnreachable is a model provider that doesn't answer.
//
//nolint:gochecknoglobals // A declaration of a fault is an exported value.
var ProviderUnreachable = faults.Declare("provider-unreachable")

// All returns every fault of model providers.
func All() []faults.Fault { return []faults.Fault{ProviderUnreachable} }
