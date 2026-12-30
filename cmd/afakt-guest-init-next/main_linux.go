// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"os"

	"go.tbhb.dev/afakt/internal/modules/workloads/afaktguestinit"
)

var version = "dev"

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		_, _ = os.Stdout.WriteString(version + "\n")

		return
	}

	var module afaktguestinit.Module

	module.Run()
}
