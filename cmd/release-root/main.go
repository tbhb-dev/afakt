// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command release-root makes and renews the root file of the signed release list.
package main

import (
	"os"
	"os/signal"
	"syscall"

	releaseroot "go.tbhb.dev/afakt/internal/cmd/release-root/release-root"
)

func main() {
	// A reader that has gone then fails the write of the keys, so that the root
	// file is removed, and doesn't end the process.
	signal.Ignore(syscall.SIGPIPE)
	os.Exit(releaseroot.Main(os.Args[1:], os.Stdout, os.Stderr, os.Getenv))
}
