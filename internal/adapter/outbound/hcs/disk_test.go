// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hcs_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/hcs"
)

const diskSize = 1 << 20

// withFooter makes a raw disk of size bytes, adds its footer, and reads it back.
func withFooter(t *testing.T, size int) (string, []byte, error) {
	t.Helper()

	path := filepath.Join(t.TempDir(), "disk.vhd")

	err := os.WriteFile(path, make([]byte, size), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	added := hcs.AddFooter(path)

	data, err := os.ReadFile(path) //nolint:gosec // The test's own file.
	if err != nil {
		t.Fatal(err)
	}

	return path, data, added //nolint:wrapcheck // The tests read it.
}

// checkFooter reads the fields of a fixed disk's footer.
func checkFooter(t *testing.T, sector []byte) {
	t.Helper()

	order := binary.BigEndian

	if string(sector[:8]) != "conectix" || order.Uint64(sector[48:]) != diskSize ||
		order.Uint32(sector[60:]) != 2 {
		t.Errorf("footer = %x", sector[:84])
	}

	// The checksum is the complement of the sum of all other bytes.
	sum := uint32(0)

	for i, value := range sector {
		if i < 64 || i >= 68 {
			sum += uint32(value)
		}
	}

	if order.Uint32(sector[64:]) != ^sum {
		t.Errorf("checksum = %x, want %x", order.Uint32(sector[64:]), ^sum)
	}
}

func TestAddFooter(t *testing.T) {
	t.Parallel()

	path, data, err := withFooter(t, diskSize)
	if err != nil || data == nil || len(data) != diskSize+512 {
		t.Fatalf("the disk has %d bytes: %v", len(data), err)

		return // nilaway doesn't know that Fatalf stops.
	}

	sector := data[diskSize:]
	checkFooter(t, sector)

	err = hcs.AddFooter(path)
	again, readErr := os.ReadFile(path) //nolint:gosec // The test's own file.

	if err != nil || readErr != nil || !bytes.Equal(again, data) {
		t.Errorf("a second footer changed the disk: %v, %v", err, readErr)
	}

	_, other, err := withFooter(t, diskSize)
	if err != nil || bytes.Equal(other[diskSize+68:diskSize+84], sector[68:84]) {
		t.Errorf("two disks share an identity: %v", err)
	}
}

func TestAddFooterRefuses(t *testing.T) {
	t.Parallel()

	for _, size := range []int{0, 100, diskSize + 1} {
		_, data, err := withFooter(t, size)
		if !errors.Is(err, os.ErrInvalid) || len(data) != size {
			t.Errorf("%d bytes: now %d, %v", size, len(data), err)
		}
	}
}
