// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package signals_test

import (
	"context"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/signals"
)

func TestSignals(t *testing.T) {
	t.Parallel()

	var driver signals.Driver

	parent, end := context.WithCancel(t.Context())
	defer end()

	ctx, cancel, heard := driver.Hangup(parent)
	if ctx == nil || heard || ctx.Err() != nil {
		t.Fatalf("Windows has SIGHUP: %v, heard %t", ctx, heard)

		return
	}

	defer cancel()

	end()

	if ctx.Err() == nil {
		t.Error("the end of the parent doesn't cancel the context")
	}

	quits, stop := driver.Quit()
	stop()

	if sig, open := <-quits; open {
		t.Errorf("%v arrived", sig)
	}

	_, ignore := driver.Interrupts()
	ignore()
}
