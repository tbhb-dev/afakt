// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package temporalworker says what a part of a program registers on a Temporal
// worker.
package temporalworker

// Registry takes what a worker runs.
type Registry interface {
	RegisterWorkflow(wf any)
	RegisterActivity(act any)
}
