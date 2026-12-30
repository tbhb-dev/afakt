// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver

import (
	"errors"
	"net"
	"syscall"
	"testing"
)

// The errortype analyzer needs this to know how syscall.Errno is used.
var _ error = syscall.Errno(0)

// Safety: an address where something answers is taken, and one with a closed port isn't.
func TestListenUnanswered(t *testing.T) {
	t.Parallel()

	other, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)

		return
	}

	address := other.Addr().String()
	_, taken := listenUnanswered(t.Context(), "tcp", address)
	closed := other.Close()

	free, err := listenUnanswered(t.Context(), "tcp", address)
	if err == nil {
		err = free.Close()
	}

	if !errors.Is(taken, syscall.EADDRINUSE) || closed != nil || err != nil ||
		taken.Error() != "something answers there already: address already in use" {
		t.Error(taken, closed, err)
	}
}
