// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package capture_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/capture"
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

func TestLimitReportsAFailedWrite(t *testing.T) {
	t.Parallel()

	closed, err := os.Create(filepath.Join(t.TempDir(), "output"))
	if err != nil {
		t.Fatal(err)
	}

	err = closed.Close()
	if err != nil {
		t.Fatal(err)
	}

	n, err := io.WriteString(capture.Limit(closed, 5), "abc")
	if n != 0 || !errors.Is(err, os.ErrClosed) {
		t.Errorf("wrote %d to a closed file: %v", n, err)
	}
}
