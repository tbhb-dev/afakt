// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"testing"
)

// Property: a frame that the host had read already when the call ended isn't
// written after that.
func TestTransferOver(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	//nolint:exhaustruct_v5 // nothing has arrived
	incoming := &transfer{
		out: &out, left: 10, sum: sha256.New(), abort: func() {}, over: make(chan struct{}),
	}
	before := incoming.take([]byte("a"))
	err := incoming.finish(nil, 1, "")
	after := incoming.take([]byte("b"))

	if !before || after || !errors.Is(err, ErrCutOff) || out.String() != "a" {
		t.Errorf("took %t and %t, wrote %q: %v", before, after, out.String(), err)
	}
}
