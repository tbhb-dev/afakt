// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command release-list publishes releases to the signed list.
package main

import (
	"os"

	releaselist "go.tbhb.dev/afakt/internal/cmd/release-list/release-list"
)

func main() {
	os.Exit(releaselist.Main(os.Args[1:], os.Stdout, os.Stderr, os.Getenv))
}
