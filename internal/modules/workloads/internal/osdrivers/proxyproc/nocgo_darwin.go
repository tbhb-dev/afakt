// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !cgo

package proxyproc

import (
	"errors"
	"net"
	"os"
)

func nativeGuestFile(net.Conn) (*os.File, error) { return nil, errors.ErrUnsupported }
