// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package guest serves the guest's HTTP API to the one host that the guest dialed. Its handlers decode, convert and
// call the guest's operations, and the workloads module supplies them. api/guest/v1 defines the API.
package guest

import (
	// Bazel makes gen.go, and go-arch-lint doesn't see the imports of a file
	// that Git ignores. This names the one that its handlers use.
	_ "github.com/oapi-codegen/runtime"
)

//go:generate bazel run :generate
