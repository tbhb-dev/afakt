// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package af_test

import (
	"context"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/cmd/af/af"
)

func TestInterrupted(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	var stdout, stderr strings.Builder

	const wantExit = 2

	code := af.Main(ctx, []string{"pr", "size", "HEAD", "HEAD"}, &stdout, &stderr, "test")
	if code != wantExit {
		t.Fatalf("exit %d, want %d (stdout %q, stderr %q)", code, wantExit, &stdout, &stderr)
	}
}
