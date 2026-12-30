// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command afakt-dev has the tools for the build. For now, it's gen-faults, which writes
// the declarations of a module's faults.
package main

import (
	"context"
	"os"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

var version = "dev"

func main() {
	os.Exit(run(context.Background(), cli.Current(version)))
}
