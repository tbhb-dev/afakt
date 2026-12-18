// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command afakt-workload owns one workload for its lifetime.
package main

import (
	"log"
	"os"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
)

var version = "dev"

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		_, _ = os.Stdout.WriteString(version + "\n")

		return
	}

	err := vmprovider.Serve()
	if err != nil {
		log.Fatal(err)
	}
}
