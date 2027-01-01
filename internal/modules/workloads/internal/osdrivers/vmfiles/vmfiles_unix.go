// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package vmfiles

// Host is the shape that this system's hypervisor takes.
func Host() Shape { return Raw }

// The hypervisors here take any file, and raw disks are already sparse.
func check(string) error       { return nil }
func materialize(string) error { return nil }
func release(string) error     { return nil }
