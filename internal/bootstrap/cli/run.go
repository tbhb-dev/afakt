// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strconv"
	"time"

	"go.tbhb.dev/afakt/internal/config"
)

// Runner wires a service after argument parsing.
type Runner func(context.Context, *slog.Logger, config.Config) error

// Run dispatches a service command and reports failures on stderr.
func Run(
	ctx context.Context,
	args []string,
	stdout, stderr io.Writer,
	lookup func(string) (string, bool),
	server, worker Runner,
) int {
	const (
		usageError = 2
		usage      = "Usage: afakt {server [start]|worker} [--port PORT] [--no-user-config]"
	)
	if len(args) == 0 || args[0] == "--help" {
		_, _ = fmt.Fprintln(stdout, "afakt dev\n"+usage)

		return 0
	}

	var (
		run  Runner
		port uint16
	)

	probe := slices.Equal(args, []string{"server", "healthcheck"})
	if probe {
		args = args[:1]
	}

	switch args[0] {
	case "server":
		run, port = server, 8080

		args = serverArgs(args)
	case "worker":
		run, port = worker, 8081
	default:
		_, _ = fmt.Fprintln(stderr, usage)

		return usageError
	}

	cfg, err := config.Load(args[1:], lookup, port, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}

	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)

		return usageError
	}

	if probe {
		return healthcheck(ctx, cfg)
	}

	return runService(ctx, run, cfg, stderr)
}

func runService(ctx context.Context, run Runner, cfg config.Config, stderr io.Writer) int {
	log := slog.New(slog.NewJSONHandler(stderr, nil))

	err := run(ctx, log, cfg)
	if err != nil {
		if errors.Is(err, config.ErrBind) {
			_, _ = fmt.Fprintln(stderr, "error:", err)
		} else {
			log.ErrorContext(ctx, "service failed", "error", err)
		}

		return 1
	}

	return 0
}

func serverArgs(args []string) []string {
	if len(args) > 1 && args[1] == "start" {
		return args[1:]
	}

	return args
}

func healthcheck(ctx context.Context, cfg config.Config) int {
	const timeout = 4 * time.Second

	address := net.JoinHostPort(cfg.Server.API, strconv.Itoa(int(cfg.Port)))

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+address+"/readyz", nil)
	if err != nil {
		return 1
	}

	var client http.Client

	client.Timeout = timeout

	resp, err := client.Do(req)
	if err != nil {
		return 1
	}

	_ = resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return 1
	}

	return 0
}
