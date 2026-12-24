// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command faultgen writes the Go name of each fault from its page.
package main

import (
	"os"

	"go.tbhb.dev/afakt/internal/cmd/faultgen/faultgen"
)

func main() {
	os.Exit(faultgen.Main(os.Args[1:], os.Stderr))
}
