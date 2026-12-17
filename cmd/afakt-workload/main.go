// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command afakt-workload owns one workload for its lifetime.
package main

import (
	"log"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
)

func main() {
	err := vmprovider.Serve()
	if err != nil {
		log.Fatal(err)
	}
}
