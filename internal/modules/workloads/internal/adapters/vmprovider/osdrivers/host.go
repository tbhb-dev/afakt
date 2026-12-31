// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package osdrivers reports whether this host system can run workloads from the
// server, and names the VM image that it boots.
package osdrivers

// CheckWorkloads returns the reason why this system can't run workloads, or nil.
func CheckWorkloads() error { return checkWorkloads() }

// VMImageName returns the name of the VM image that this system boots on a
// processor of the architecture arch.
func VMImageName(arch string) string { return vmImageName(arch) }
