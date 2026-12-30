// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package transparent_test

import (
	"errors"
	"syscall"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/osdrivers/linux/transparent"
)

// The errortype analyzer needs this to check errors.Is with an Errno.
var _ error = syscall.Errno(0)

func TestListenUnsupportedNetwork(t *testing.T) {
	t.Parallel()

	listener, err := transparent.Listen(t.Context(), "udp4", "127.0.0.1:0")
	if !errors.Is(err, transparent.ErrNetwork) {
		if listener != nil {
			_ = listener.Close()
		}

		t.Fatalf("got %v, want ErrNetwork", err)
	}
}

func TestListenTCP(t *testing.T) {
	t.Parallel()

	for _, network := range []string{"tcp4", "tcp6"} {
		address := "127.0.0.1:0"
		if network == "tcp6" {
			address = "[::1]:0"
		}

		listener, err := transparent.Listen(t.Context(), network, address)
		if err == nil {
			_ = listener.Close()

			continue
		}

		if !errors.Is(err, syscall.EPERM) && !errors.Is(err, syscall.EADDRNOTAVAIL) {
			t.Fatalf("%s: unexpected error %v", network, err)
		}
	}
}
