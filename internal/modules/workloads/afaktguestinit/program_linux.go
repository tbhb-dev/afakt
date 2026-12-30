// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktguestinit

import "go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/pid1"

// Main runs process 1, or one of the checks and helpers of /init.
//
//coverage:ignore Only process 1 of a virtual machine runs it.
func Main() { pid1.Main() }
