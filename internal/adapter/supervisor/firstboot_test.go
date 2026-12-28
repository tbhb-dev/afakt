// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor_test

import (
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/supervisor"
)

func TestFirstBoot(t *testing.T) {
	t.Parallel()

	const cmd = supervisor.FirstBoot

	if !strings.HasPrefix(cmd, " rdinit=") || !strings.HasSuffix(cmd, `exec /init"`) {
		t.Fatalf("unexpected bounds: %q", cmd)
	}

	for i := range len(cmd) {
		if cmd[i] < 0x20 || cmd[i] > 0x7e {
			t.Fatalf("byte %d (%q) isn't printable ASCII", i, cmd[i])
		}
	}

	for _, want := range []string{
		"/guest disk work",
		"/guest disk base",
		"mkfs.ext4 -qF -J size=64 $work",
	} {
		if !strings.Contains(cmd, want) {
			t.Errorf("command line lacks %q: %q", want, cmd)
		}
	}

	if strings.Contains(cmd, "/sys/block") {
		t.Errorf("command line looks for disk serials directly: %q", cmd)
	}
}
