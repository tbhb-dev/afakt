// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"fmt"
)

// publishMode is the mode of the log and the report.
const publishMode = 0o644

// publish writes gomutants' output and then the report. It writes neither when
// ctx has ended: a stopped run has no result, and Bazel would cache one.
func publish(ctx context.Context, config runConfig, outcome result, output []byte) error {
	report := []byte(outcome.format())

	err := ctx.Err()
	if err != nil {
		return fmt.Errorf("stopped before the report: %w", err)
	}

	err = runnerWriteFile(config.log, output, publishMode)
	if err != nil {
		return err
	}

	return runnerWriteFile(config.report, report, publishMode)
}
