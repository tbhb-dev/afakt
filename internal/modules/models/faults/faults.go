// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package faults declares the faults of model providers.
package faults

import "go.tbhb.dev/afakt/internal/modules/faults"

// ProviderUnreachable is a model provider that doesn't answer.
func ProviderUnreachable() faults.FailureMode {
	return faults.NewFailureMode("provider-unreachable")
}

// ServerHangs is an afakt server that stopped answering on an open connection.
func ServerHangs() faults.FailureMode {
	return faults.NewFailureMode("server-hangs")
}

// All returns every fault of model providers.
func All() []faults.FailureMode {
	return []faults.FailureMode{ProviderUnreachable(), ServerHangs()}
}
