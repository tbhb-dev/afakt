// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"net/netip"

	"go.tbhb.dev/afakt/internal/adapter/supervisor"
)

// Model is how a workload's guest gets to its model. The boot record has it, so
// it has no secret.
type Model struct {
	Profile string // The LLM profile, as PROVIDER:NAME.
	Socket  string // The server's link.sock.
	Log     string // The file for the guest's connections. A deletion keeps it.
}

// Connect configures public TCP for local workloads and access to their model.
type Connect struct {
	Local func(*supervisor.Config, ...netip.AddrPort)
	// Model returns a function that shuts down the workload's model proxy.
	Model func(string, Model, *supervisor.Config) (func(), error)
}
