// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb_test

import (
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/bootstrap/kb"
)

func BenchmarkLoadRepo(b *testing.B) {
	dir, err := os.Getwd()
	if err != nil {
		b.Fatal(err)
	}

	root := filepath.Clean(filepath.Join(dir, "../../.."))
	ctx := b.Context()

	for b.Loop() {
		_, _, _, err := kb.Load(ctx, root, "", "HEAD", false, nil, nil)
		if err != nil {
			b.Fatal(err)
		}
	}
}
