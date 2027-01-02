// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package installation

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/platform/capture"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
)

const (
	// onTrial is set for a program that tryProgram runs.
	onTrial = "AFAKTUP_NEXT_TRIAL"
	// presentOnTrial is the guard variable of the present afaktup. Setting both
	// keeps a released program on trial from trying another one before the switch.
	presentOnTrial = "AFAKTUP_TRIAL"

	trialLimit       = time.Minute
	pipeDelay        = time.Second // For output that a process outside the group keeps open.
	trialStderrLimit = 200
)

var errOnTrial = errors.New("a program on trial can't try another one")

// trialContext ends with the time that one program on trial has.
func trialContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, trialLimit)
}

// tryProgram runs the program at path for at most one minute, and returns its standard
// output, also when the program fails. The program gets only the variables in env,
// and the trial guard variables that keep it from trying another program in turn.
func tryProgram(ctx context.Context, env []string, path string, args ...string) (string, error) {
	_, nested := os.LookupEnv(onTrial)
	_, presentNested := os.LookupEnv(presentOnTrial)

	if nested || presentNested {
		return "", errOnTrial
	}

	ctx, cancel := trialContext(ctx)
	defer cancel()

	var stdout, stderr strings.Builder

	command := exec.CommandContext(ctx, path, args...) //nolint:gosec // The caller's program.

	command.Env = append(slices.Clone(env), onTrial+"=1", presentOnTrial+"=1")
	command.Stdout, command.Stderr = &stdout, capture.Limit(&stderr, trialStderrLimit)
	command.WaitDelay = pipeDelay
	process.Group(command)

	err := process.Start(command)
	if err == nil {
		err = command.Wait()
	}

	if err == nil {
		return stdout.String(), nil
	}

	if ctx.Err() != nil {
		err = fmt.Errorf("%w (%w)", ctx.Err(), err)
	}

	reason := strings.TrimSpace(stderr.String())
	if reason != "" {
		err = fmt.Errorf("%w: %q", err, reason)
	}

	return stdout.String(), fmt.Errorf("try %s: %w", path, err)
}
