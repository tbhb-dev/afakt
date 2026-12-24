// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider //nolint:testpackage // Feed guest bytes to the host's private readers.

import (
	"bytes"
	"testing"
)

func FuzzReadOutput(f *testing.F) {
	f.Fuzz(func(t *testing.T, data []byte) {
		var out, stderr bytes.Buffer

		exit, _ := readOutput(bytes.NewReader(data), &out, &stderr)

		if out.Len()+stderr.Len() > len(data) {
			t.Fatalf("wrote %d bytes from %d", out.Len()+stderr.Len(), len(data))
		}

		if exit.Code != 0 && !bytes.Contains(data, []byte("exit")) {
			t.Fatalf("exit status %d without an exit frame", exit.Code)
		}
	})
}
