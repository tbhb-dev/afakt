// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package capture_test

import (
	"io"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/support/capture"
)

func TestLimit(t *testing.T) {
	t.Parallel()

	var kept strings.Builder

	writer := capture.Limit(&kept, 5)

	for _, text := range []string{"abc", "def", "ghi"} {
		n, err := io.WriteString(writer, text)
		if n != len(text) || err != nil {
			t.Errorf("wrote %d of %q: %v", n, text, err)
		}
	}

	if kept.String() != "abcde" {
		t.Errorf("kept %q", kept.String())
	}
}
