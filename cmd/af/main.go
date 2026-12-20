// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command af provides the agent command line.
package main

import (
	"os"

	"go.tbhb.dev/afakt/internal/cmd/af/af"
)

var version = "dev"

func main() {
	os.Exit(af.Main(os.Args[1:], os.Stdout, os.Stderr, version))
}
