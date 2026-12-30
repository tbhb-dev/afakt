// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command launcher is the program that the tests of package launch run, built
// from that package as the guest's launcher is.
package main

import (
	"fmt"
	"os"
	"runtime"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/launch"
)

// The kernel ties the signal for the death of a parent to one thread of the
// parent and to one of the child. Without this, main can move to another one.
func init() { //nolint:gochecknoinits // Only init runs on the first thread.
	runtime.LockOSThread()
}

func main() {
	code, err := launch.Run(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "afakt-launch:", err)
	}

	os.Exit(code)
}
