// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package guestclient is the host's end of the link to a workload's guest. The guest dials and the host never does.
// The host is the TLS client's peer and the HTTP client: it asks, and the guest answers. Only the workload proxy holds
// the guest's connection. It passes the supervisor's calls on with [Session.Relay], and the supervisor makes them with
// the same client, from [ConnectPlain].
//
// Treat each answer of the guest as a claim. The transport under the generated client holds the limits on what the
// guest sends, so no caller can leave them out, and a guest that breaks one of them loses its session.
package guestclient

import (
	// Bazel makes gen.go, and go mod vendor doesn't see the imports of a file
	// that Git ignores. This names the one that vendor/ would otherwise lack.
	_ "github.com/oapi-codegen/runtime"
)

//go:generate bazel run :generate
