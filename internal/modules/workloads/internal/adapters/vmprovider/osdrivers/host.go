// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package osdrivers names the VM image that this host system boots.
package osdrivers

// VMImageName returns the name of the VM image that this system boots on a
// processor of the architecture arch.
func VMImageName(arch string) string { return vmImageName(arch) }
