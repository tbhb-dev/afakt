// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !linux

// Command guestprobe runs only on Linux.
package main

import "os"

func main() {
	os.Exit(1)
}
