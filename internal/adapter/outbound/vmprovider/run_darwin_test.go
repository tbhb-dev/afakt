// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider //nolint:testpackage // Exercise the private replay of a main process.

import (
	"bytes"
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/guest/rpc"
)

// A stream that ends inside the log leaves the offset for the next call.
func TestReplayOffset(t *testing.T) {
	t.Parallel()

	var log, out bytes.Buffer

	err := rpc.Send(&log, rpc.Frame{Offset: 4, Kind: "stdout", Data: []byte("out")})

	var next uint64

	_, cut := readOutput(&log, &out, &out, &next)
	if err != nil || !errors.Is(cut, errCut) || next != 5 || out.String() != "out" {
		t.Fatal(err, cut, next, out.String())
	}
}
