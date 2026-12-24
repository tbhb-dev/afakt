// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !darwin

package localworkload_test

import (
	"io"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/bootstrap/localworkload"
)

func TestUnsupported(t *testing.T) {
	t.Parallel()

	var local localworkload.Workloads

	_, createErr := local.Create(t.Context(), "", nil)
	_, execErr := local.Exec(t.Context(), "example", []string{"uname"}, nil, io.Discard, io.Discard)
	_, shellErr := local.Shell(t.Context(), "example", "", nil, io.Discard, io.Discard)
	deleteErr := local.Delete(t.Context(), "example")

	for _, err := range []error{createErr, execErr, shellErr, deleteErr} {
		if err == nil || !strings.Contains(err.Error(), "local workloads require macOS") {
			t.Fatalf("unexpected error: %v", err)
		}
	}
}
