// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalworker

import (
	"context"
	"errors"
	"testing"
)

var errFirst, errSecond = errors.New("the first"), errors.New("the second")

func TestRunEndsWithTheFirstFatalError(t *testing.T) {
	t.Parallel()

	stopped := 0
	failed := &Worker{
		Registry: nil, sdk: nil, cancel: nil, fatal: make(chan error, 1),
		stop: func() { stopped++ },
	}

	failed.fail(errFirst)
	failed.fail(errSecond)

	err := failed.Run(context.Background())
	if !errors.Is(err, errFirst) || errors.Is(err, errSecond) || stopped != 1 {
		t.Errorf("Run() = %v after %d stops, want %v after one", err, stopped, errFirst)
	}
}
