// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package faults_test

import (
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/faults"
	modulefaults "go.tbhb.dev/afakt/internal/platform/faults/testdata/module/faults"
)

// What fault_declarations makes from the list of a faults folder.
func TestDeclaredFromList(t *testing.T) {
	t.Parallel()

	want := []faults.Fault{imageDownloadSlow, imageRegistryUnreachable}
	if got := modulefaults.All(); !slices.Equal(got, want) {
		t.Errorf("All returns %v, want %v", got, want)
	}

	if modulefaults.ImageDownloadSlow != imageDownloadSlow {
		t.Errorf("ImageDownloadSlow is %s", modulefaults.ImageDownloadSlow)
	}
}
