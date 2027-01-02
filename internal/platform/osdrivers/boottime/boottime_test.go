// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package boottime_test

import (
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/boottime"
)

// The clock moves as time does, and never back.
func TestNowMovesWithTime(t *testing.T) {
	t.Parallel()

	const (
		pause = 100 * time.Millisecond
		// Windows moves this clock in steps of about 16 ms.
		step = 20 * time.Millisecond
	)

	before, err := boottime.Now()
	if err != nil {
		t.Fatal(err)
	}

	time.Sleep(pause)

	after, err := boottime.Now()
	if err != nil {
		t.Fatal(err)
	}

	if moved := after - before; moved < pause-step || moved > time.Minute {
		t.Errorf("the clock moved %s in %s", moved, pause)
	}
}
