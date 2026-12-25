// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import "go.tbhb.dev/afakt/internal/adapter/supervisor"

// Model is how a workload's guest gets to its model. The boot record has it, so
// it has no secret.
type Model struct {
	Profile string // The LLM profile, as PROVIDER:NAME.
	Socket  string // The server's link.sock.
	Log     string // The file for the guest's connections. A deletion keeps it.
}

// Connect lets the guest that config describes use its model, and nothing else. The
// function that it returns ends that, and waits until nothing of it runs anymore.
type Connect func(workloadID string, model Model, config *supervisor.Config) (func(), error)
