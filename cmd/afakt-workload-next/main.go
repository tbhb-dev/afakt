// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command afakt-workload-next supervises one claimed workload.
package main

import (
	"context"
	"os"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

var version = "dev" //nolint:gochecknoglobals // The release build stamps the version.

func main() {
	os.Exit(run(context.Background(), cli.Current(version), modules()))
}
