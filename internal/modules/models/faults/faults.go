// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package faults declares the faults of model providers.
package faults

import "go.tbhb.dev/afakt/internal/platform/faults"

// ProviderUnreachable is a model provider that doesn't answer.
var ProviderUnreachable = faults.Declare(
	"provider-unreachable",
) //nolint:gochecknoglobals // A declaration of a fault is an exported value.

// All returns every fault of model providers.
func All() []faults.Fault { return []faults.Fault{ProviderUnreachable} }
