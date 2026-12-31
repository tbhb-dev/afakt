// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package host

import "go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/windows/proxysandbox"

// Supervised says whether the supervisor of this system starts the proxy in a sandbox.
const Supervised = true

// Sandbox is [proxysandbox.Sandbox].
type Sandbox = proxysandbox.Sandbox

// New is [proxysandbox.New].
func New(instance, program string) (*Sandbox, error) { return proxysandbox.New(instance, program) }
