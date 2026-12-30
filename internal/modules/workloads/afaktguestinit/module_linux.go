// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktguestinit

import "go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/pid1"

// Module runs the guest program.
type Module struct{}

// Run runs process 1, or one of the checks and helpers of /init.
func (Module) Run() { pid1.Main() }
