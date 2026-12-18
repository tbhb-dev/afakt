// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"os"

	"go.tbhb.dev/afakt/internal/guest/pid1"
)

var version = "dev"

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		_, _ = os.Stdout.WriteString(version + "\n")

		return
	}

	pid1.Main()
}
