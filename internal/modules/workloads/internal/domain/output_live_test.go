// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// Safety: however long a command prints, the short parts leave room for every
// full part and for the last one. Liveness: while they do, output that has waited
// long enough goes.
func TestShortOutputPartDue(t *testing.T) {
	t.Parallel()

	// 320 parts, less 64 full ones of 128 KiB in 8 MiB, less the last one.
	const most = 255

	for _, test := range []struct {
		sent   int
		waited time.Duration
		want   bool
	}{
		{0, time.Second, true},
		{0, time.Second - 1, false},
		{31, time.Second, true},
		{32, time.Second, false},
		{32, 2 * time.Second, true},
		{most - 1, 128 * time.Second, true},
		{most, 24 * time.Hour, false},
	} {
		got := domain.ShortOutputPartDue(test.sent, test.waited)
		if got != test.want {
			t.Errorf("after %d short parts and %v: due %v", test.sent, test.waited, got)
		}
	}
}
