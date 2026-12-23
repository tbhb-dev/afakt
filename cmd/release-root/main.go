// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command release-root makes and renews the root file of the signed release list.
package main

import (
	"os"

	releaseroot "go.tbhb.dev/afakt/internal/cmd/release-root/release-root"
)

func main() {
	os.Exit(releaseroot.Main(os.Args[1:], os.Stdout, os.Stderr, os.Getenv))
}
