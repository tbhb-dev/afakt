// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

// Package proxysandbox shuts afakt-workload-proxy in on Linux, with Landlock and a seccomp filter that allows a list
// of system calls and ends the process on every other one.
package proxysandbox
