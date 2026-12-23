// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

// Package cloudhypervisor prepares VMs for Cloud Hypervisor, started without
// root through the launcher in vmsandbox. It runs only on Linux: no other
// system builds a file of it, so that nothing there can use it.
package cloudhypervisor
