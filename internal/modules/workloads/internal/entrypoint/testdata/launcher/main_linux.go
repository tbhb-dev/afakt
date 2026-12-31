// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command launcher is the program that the tests of package entrypoint run, built
// from that package as the guest's entrypoint is.
package main

import (
	"fmt"
	"os"
	"runtime"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/entrypoint"
)

// The kernel ties the signal for the death of a parent to one thread of the
// parent and to one of the child. Without this, main can move to another one.
func init() { //nolint:gochecknoinits // Only init runs on the first thread.
	runtime.LockOSThread()
}

func main() {
	code, err := entrypoint.Run(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "afakt-entrypoint:", err)
	}

	os.Exit(code)
}
