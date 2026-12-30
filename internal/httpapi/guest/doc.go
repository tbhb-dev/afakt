// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package guest serves the guest's HTTP API to the one host that the guest dialed. Its handlers decode, convert and
// call the guest's operations, and cmd/afakt-guest-next gives them those. api/guest/v1 defines the API.
package guest

//go:generate bazel run :generate
