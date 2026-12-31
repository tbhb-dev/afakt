// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package osdrivers

import (
	"context"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor/host"
)

// checkWorkloads is the driver's own check, which names what's missing.
func checkWorkloads() error { return host.New("", "").CheckHost(context.Background()) }

// Only an image for Hyper-V has its drivers.
func vmImageName(arch string) string { return "hyperv-" + arch }
