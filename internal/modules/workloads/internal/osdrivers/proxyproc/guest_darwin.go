// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build cgo

package proxyproc

import (
	"net"
	"os"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/macos/vz"
)

func nativeGuestFile(conn net.Conn) (*os.File, error) { return vz.GuestFile(conn) }
