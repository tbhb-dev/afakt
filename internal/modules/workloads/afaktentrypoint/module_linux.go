// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktentrypoint

import "go.tbhb.dev/afakt/internal/modules/workloads/internal/entrypoint"

// Module runs the entrypoint program.
type Module struct{}

// Run applies the request in args and becomes the command, or returns an exit
// code and error on failure.
func (Module) Run(args []string) (int, error) { return entrypoint.Run(args) }
