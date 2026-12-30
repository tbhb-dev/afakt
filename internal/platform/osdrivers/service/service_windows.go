// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package host picks this system's service manager.
package service

import "go.tbhb.dev/afakt/internal/platform/osdrivers/service"

// New returns this system's driver.
func New() service.Unsupported { return service.Unsupported{} }
