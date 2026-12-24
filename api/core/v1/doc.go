// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package corev1 holds the bodies of the server's API. The JSON files define them. Bazel writes types.gen.go from
// those files, and go generate has it copy the file here for the other Go tools.
package corev1

//go:generate bazel run :generate
