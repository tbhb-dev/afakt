// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

// Package vmsandbox confines a hypervisor process on Linux with bubblewrap,
// Landlock and seccomp.
package vmsandbox
