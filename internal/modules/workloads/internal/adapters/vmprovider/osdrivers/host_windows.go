// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package osdrivers

// Only an image for Hyper-V has its drivers.
func vmImageName(arch string) string { return "hyperv-" + arch }
