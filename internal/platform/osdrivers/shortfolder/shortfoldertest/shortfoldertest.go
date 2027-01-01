// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package shortfoldertest makes the folder of a server that a test runs, whose sockets
// need a short path. Each system has Data in a file of its own.
package shortfoldertest

import (
	"fmt"
	"os"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/shortfolder"
)

const prefix = "af"

// create makes a temporary folder whose path is short enough for a Unix socket in it.
// t.TempDir uses the test's temporary folder, which under Bazel exceeds the socket limit.
func create() (string, error) {
	folder, err := os.MkdirTemp(shortfolder.Parent(os.TempDir(), prefix), prefix)
	if err != nil {
		return "", fmt.Errorf("create a short folder: %w", err)
	}

	return folder, nil
}
