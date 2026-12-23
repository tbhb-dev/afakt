// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command afakt-workload owns one workload for its lifetime.
package main

import (
	"context"
	"log"
	"os"

	"go.tbhb.dev/afakt/internal/bootstrap/workload"
)

var version = "dev"

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		_, _ = os.Stdout.WriteString(version + "\n")

		return
	}

	err := workload.Run(context.Background(), os.Args[1:])
	if err != nil {
		log.Fatal(err)
	}
}
