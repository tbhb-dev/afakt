// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command afakt-workload owns one workload for its lifetime.
package main

import (
	"context"
	"os"

	afaktworkload "go.tbhb.dev/afakt/internal/cmd/afakt-workload/afakt-workload"
)

var version = "dev"

func main() {
	// Other programs cancel their context on a signal. This one owns a running
	// workload, and the code that runs the workload decides how a signal ends it.
	os.Exit(afaktworkload.Main(context.Background(), version, os.Args[1:], os.Stdout, os.Stderr))
}
