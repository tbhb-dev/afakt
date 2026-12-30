// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"fmt"
	"os"

	"go.tbhb.dev/afakt/internal/modules/workloads/afaktguest"
)

var version = "dev"

//coverage:ignore A main function, which only the program's process runs.
func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		_, _ = os.Stdout.WriteString(version + "\n")

		return
	}

	err := afaktguest.Run(context.Background())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
