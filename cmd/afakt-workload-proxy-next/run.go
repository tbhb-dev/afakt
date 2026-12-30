// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

var errArguments = errors.New("afakt-workload-proxy-next takes no argument but --version. " +
	"The supervisor of a workload starts it")

// run reads the supervisor's handover, builds the proxy, and runs it until the workload's end.
func run(ctx context.Context, process cli.Process) int {
	var plain cli.OutputMode

	return cli.Exit(start(ctx, process), process.Stderr, plain)
}

func start(ctx context.Context, process cli.Process) error {
	if len(process.Args) == 1 && process.Args[0] == "--version" {
		_, err := fmt.Fprintln(process.Stdout, process.Version)
		if err != nil {
			return fmt.Errorf("write the version: %w", err)
		}

		return nil
	}

	if len(process.Args) != 0 {
		refused := new(cli.FlagError)
		refused.Err = errArguments

		return refused
	}

	proxy, err := build(process, slog.New(slog.NewTextHandler(process.Stderr, nil)))
	if err != nil {
		return err
	}

	err = proxy.Run(ctx)
	if err != nil {
		return fmt.Errorf("run the workload proxy: %w", err)
	}

	return nil
}
