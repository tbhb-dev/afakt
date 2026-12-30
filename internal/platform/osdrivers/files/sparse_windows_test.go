// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package files_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
)

// Windows only reports a hole in a file that's marked as sparse. A search has to skip
// the hole before the data, and the one after it. Windows can give the end of a file
// room on the disk, so the search may stop there.
func TestNextDataSkipsHoles(t *testing.T) {
	t.Parallel()

	const (
		data = 3 << 20
		past = 5 << 20
		size = 8 << 20
		tail = size - 1<<16
	)

	file, err := os.Create(filepath.Join(t.TempDir(), "disk"))
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = file.Close() }()

	err = files.MarkSparse(file)
	if err != nil {
		t.Fatal(err)
	}

	_, err = file.WriteAt([]byte("data"), data)

	err = errors.Join(err, file.Truncate(size))
	if err != nil {
		t.Fatal(err)
	}

	next, err := files.NextData(file, 0)
	if err != nil || next <= 0 || next > data {
		t.Errorf("data from 0 is at %d: %v; want it after 0, and at most at %d", next, err, data)
	}

	next, err = files.NextData(file, past)
	if !errors.Is(err, io.EOF) && (err != nil || next < tail) {
		t.Errorf(
			"data from %d is at %d: %v; want %v, or at least %d",
			past,
			next,
			err,
			io.EOF,
			tail,
		)
	}
}
