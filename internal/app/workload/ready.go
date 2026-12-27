// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// WaitWorker waits for the last supervisor of the worker with this name.
type WaitWorker func(ctx context.Context, log func(string, ...any), name string) error

// ReadyWorker returns once the worker with this name may start. On a platform that
// can't run a named worker, it refuses before it waits for anything. An empty name
// is an unnamed worker, which runs everywhere and has nothing to wait for.
func ReadyWorker(
	ctx context.Context, platform string, log func(string, ...any), name string, wait WaitWorker,
) error {
	if name == "" {
		return nil
	}

	err := workload.CheckWorkerPlatform(platform)
	if err != nil {
		return err //nolint:wrapcheck // It says all there is to say.
	}

	return wait(ctx, log, name)
}
