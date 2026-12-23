// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command apigen checks one folder of api/ and writes the documents that the builds derive from it.
package main

import (
	"os"

	"go.tbhb.dev/afakt/internal/cmd/apigen/apigen"
)

func main() {
	os.Exit(apigen.Main(os.Args[1:], os.Stderr))
}
