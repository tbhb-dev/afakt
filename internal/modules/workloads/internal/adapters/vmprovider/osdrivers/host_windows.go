// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package osdrivers

import "errors"

var errWorkloads = errors.New("workloads require macOS or Linux")

func checkWorkloads() error { return errWorkloads }

// Only an image for Hyper-V has its drivers.
func vmImageName(arch string) string { return "hyperv-" + arch }
