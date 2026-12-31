// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktworker_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/afaktworker"
)

// A worker that starts with such a folder would refuse every instance.
func TestCheckDataDir(t *testing.T) {
	t.Parallel()

	root := filepath.VolumeName(os.TempDir()) + string(filepath.Separator)

	err := afaktworker.CheckDataDir(filepath.Join(root, "afakt"))
	if err != nil {
		t.Errorf("a short folder: %v", err)
	}

	long := filepath.Join(root, strings.Repeat("d", 80))

	err = afaktworker.CheckDataDir(long)
	if err == nil || !strings.Contains(err.Error(), "data folder "+long+" is too long") ||
		!strings.Contains(err.Error(), "control socket path") {
		t.Errorf("a long folder: %v", err)
	}
}
