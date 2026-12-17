// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command afakt prints usage and version information.
package main

import (
	"fmt"
	"io"
	"os"
)

const version = "dev"

func usage(w io.Writer) {
	_, _ = fmt.Fprintf(w, "afakt %s\nUsage: afakt\n", version)
}

func main() { usage(os.Stdout) }
