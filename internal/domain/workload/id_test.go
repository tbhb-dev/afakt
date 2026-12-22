// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"encoding/base32"
	"encoding/binary"
	"errors"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

func TestIDs(t *testing.T) {
	t.Parallel()

	now := time.UnixMilli(1765891200000)
	for _, row := range []struct {
		prefix string
		other  string
		create func(time.Time) string
		parse  func(string) (string, error)
	}{
		{"workload_", "workspace_", workload.NewID, workload.ParseID},
		{"workspace_", "workload_", workload.NewWorkspaceID, workload.ParseWorkspaceID},
	} {
		id := row.create(now)
		suffix, ok := strings.CutPrefix(id, row.prefix)
		if !ok || len(suffix) != 26 {
			t.Fatalf("invalid ID %q", id)
		}

		assertUUIDv7(t, suffix, now)

		for _, input := range []string{id, suffix} {
			got, err := row.parse(input)
			if err != nil || got != id {
				t.Errorf("parse %q: got %q, %v, want %q", input, got, err, id)
			}
		}

		for _, input := range []string{
			"", row.other + suffix, row.prefix + suffix[:25], "8" + suffix[1:],
			"o" + suffix[1:], suffix[:25] + "A", suffix + "0",
		} {
			got, err := row.parse(input)
			if !errors.Is(err, workload.ErrID) || got != "" {
				t.Errorf("parse %q: got %q, %v", input, got, err)
			}
		}
	}
}

func assertUUIDv7(t *testing.T, suffix string, now time.Time) {
	t.Helper()

	const alphabet = "0123456789abcdefghjkmnpqrstvwxyz"

	data, err := base32.NewEncoding(alphabet).DecodeString("000000" + suffix)
	if err != nil {
		t.Fatal(err)
	}

	if binary.BigEndian.Uint64(data[2:10]) != uint64(now.UnixMilli()) || data[10]>>4 != 7 || data[12]>>6 != 2 {
		t.Errorf("ID %q does not encode the supplied UUIDv7 timestamp and layout", suffix)
	}
}
