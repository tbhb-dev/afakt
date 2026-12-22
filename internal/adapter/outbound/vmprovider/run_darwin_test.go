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

	err := errors.Join(
		rpc.Send(&log, rpc.Frame{Offset: 0, Kind: "stdout", Data: []byte("out")}),
		rpc.Send(&log, rpc.Frame{Offset: 1, Kind: "exit", Data: []byte("7")}),
	)

	var next uint64

	cut := bytes.NewReader(log.Bytes()[:log.Len()-1])

	_, cutErr := readOutput(cut, &out, &out, &next)
	if err != nil || !errors.Is(cutErr, errCut) || next != 1 || out.String() != "out" {
		t.Fatal(err, cutErr, next, out.String())
	}

	exit, err := readOutput(&log, &out, &out, &next)
	if exit.Code != 7 || err != nil {
		t.Fatal(exit.Code, err)
	}
}
