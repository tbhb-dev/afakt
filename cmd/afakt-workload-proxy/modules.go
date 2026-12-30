// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"log/slog"

	"go.tbhb.dev/afakt/internal/modules/workloads/afaktworkloadproxy"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

// build puts the proxy together from its modules.
//
// The module models isn't joined here yet, and the proxy doesn't run without it. Its wiring makes the workload's
// certificate authority and the endpoint of llm.afakt.internal from workloads.Workload() and workloads.Hosts(), and
// then workloads.RegisterModels takes it.
func build(p cli.Process, log *slog.Logger) (*afaktworkloadproxy.Module, error) {
	return afaktworkloadproxy.New(afaktworkloadproxy.Deps{
		Handover: p.Stdin, Ready: p.Stdout, Log: log,
		Guest: nil, Control: nil, Outside: nil, Roots: nil,
	})
}
