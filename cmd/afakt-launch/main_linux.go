// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"fmt"
	"os"

	"go.tbhb.dev/afakt/internal/guest/launch"
)

func main() {
	code, err := launch.Run(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "afakt-launch:", err)
	}

	os.Exit(code)
}
