// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn

import (
	"bytes"
	"errors"
	"testing"
)

// Property: a frame that the host had read already when the call ended isn't
// written after that.
func TestTransferOver(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	incoming := newTransfer(&out, 10, func() {})
	before := incoming.take([]byte("a"))
	err := incoming.finish(nil, 1, "")
	after := incoming.take([]byte("b"))

	if !before || after || !errors.Is(err, ErrCutOff) || out.String() != "a" {
		t.Errorf("took %t and %t, wrote %q: %v", before, after, out.String(), err)
	}
}
