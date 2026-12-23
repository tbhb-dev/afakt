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

	const interrupted = 2

	for name, test := range map[string]struct {
		args []string
		want int
	}{
		"cancelled command":  {[]string{"pr", "size", "HEAD", "HEAD"}, interrupted},
		"with another error": {[]string{"pr", "size"}, interrupted},
		"successful command": {[]string{"version"}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var stdout, stderr strings.Builder

			code := af.Main(ctx, test.args, &stdout, &stderr, "test")
			if code != test.want {
				t.Errorf("exit %d, want %d (stdout %q, stderr %q)",
					code, test.want, &stdout, &stderr)
			}
		})
	}
}
