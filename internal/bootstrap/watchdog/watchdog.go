// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package watchdog looks at the server on this computer once and keeps what it saw.
package watchdog

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"go.tbhb.dev/afakt/internal/domain/watchdog"
	"go.tbhb.dev/afakt/internal/support/files"
	"go.tbhb.dev/afakt/internal/support/process"
)

// The server has this long to answer /healthz, with at most this many bytes.
const timeout, maxAnswer = 5 * time.Second, 4 << 10

var errUsage = errors.New("it needs --service, --address and --folder, and nothing else")

// Run does one check. It compares the server with the record that the last check
// left in the folder, and leaves a new one. Its log goes to stderr.
func Run(ctx context.Context, args []string, stderr io.Writer) error {
	flags := flag.NewFlagSet("afakt-watchdog", flag.ContinueOnError)
	flags.SetOutput(io.Discard) // The caller reports the error.

	service := flags.String("service", "", "the server's name in the service manager")
	folder := flags.String("folder", "", "the folder of the record")

	var server netip.AddrPort

	flags.TextVar(&server, "address", server, "the server's IP address and port")

	err := flags.Parse(args)
	if err != nil {
		return fmt.Errorf("read the options: %w", err)
	}

	if *service == "" || *folder == "" || !server.IsValid() || flags.NArg() > 0 {
		return errUsage
	}

	log := slog.New(slog.NewJSONHandler(stderr, nil)).With("service", "watchdog")

	return check(ctx, log, server, filepath.Join(*folder, "watchdog.json"))
}

func check(ctx context.Context, log *slog.Logger, server netip.AddrPort, path string) error {
	var last watchdog.Record

	data, err := os.ReadFile(path) //nolint:gosec // The caller chose the folder.

	switch {
	case errors.Is(err, os.ErrNotExist): // The first check finds no record.
	case err != nil:
		return fmt.Errorf("read the record: %w", err)
	default:
		var record watchdog.Record

		err = json.Unmarshal(data, &record)
		if err != nil {
			log.WarnContext(ctx, "the record is damaged, so this check starts a new one",
				"event", "record-damaged", "error", err)

			break // The record can have some of the fields.
		}

		last = record
	}

	next := look(ctx, server, last)

	// A check that a signal cut short says nothing about the server.
	err = ctx.Err()
	if err != nil {
		return fmt.Errorf("check the server: %w", err)
	}

	data, _ = json.Marshal(next) //nolint:errchkjson // Only strings, numbers and times.

	err = files.Replace(path, data)
	if err != nil {
		return fmt.Errorf("write the record: %w", err)
	}

	if next.State != last.State {
		level := slog.LevelWarn
		if next.State == watchdog.Answers {
			level = slog.LevelInfo
		}

		log.Log(ctx, level, "the server's state changed",
			"event", "server-"+string(next.State),
			"afakt.server.previous_state", string(last.State),
			"process.pid", next.PID,
			"afakt.server.answered_at", next.AnsweredAt)
	}

	return nil
}

func look(ctx context.Context, server netip.AddrPort, record watchdog.Record) watchdog.Record {
	seen := watchdog.Silent

	answered := ask(ctx, server)
	pid := cmp.Or(answered, record.PID)

	identity, err := process.Identity(pid)

	switch {
	case err != nil, answered == 0 && identity != record.Process:
		// It ended, and a new one may be starting. A server that never answered is
		// down too, because its record has no process.
		seen = watchdog.Down
	case answered > 0:
		record.PID, record.Process = pid, identity
		seen = watchdog.Answers
	case paused(ctx, pid):
		seen = watchdog.Paused
	}

	return record.Next(seen, time.Now().UTC())
}

// ask returns the ID of the process that answers for the server, or 0.
//
//nolint:forbidigo // Older than the check. See tbhb-dev/afakt#918.
func ask(ctx context.Context, server netip.AddrPort) int {
	//nolint:exhaustruct_v5 // Go's defaults for the rest.
	client := http.Client{
		Timeout:   timeout,
		Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"http://"+server.String()+"/healthz", nil)
	if err != nil {
		return 0
	}

	response, err := client.Do(request)
	if err != nil {
		return 0
	}
	defer func() { _ = response.Body.Close() }()

	// A newer server can send more fields, and it doesn't hang.
	var answer struct {
		PID int `json:"pid"`
	}

	err = json.NewDecoder(io.LimitReader(response.Body, maxAnswer)).Decode(&answer)
	if err != nil || response.StatusCode != http.StatusOK {
		return 0
	}

	return max(answer.PID, 0)
}

// paused reports whether a signal or a debugger has stopped the process. Without
// ps, as on Windows, none counts as stopped.
func paused(ctx context.Context, pid int) bool {
	//nolint:gosec // A fixed program and a number.
	state, err := exec.CommandContext(ctx, "ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()

	return err == nil && bytes.ContainsAny(state, "TtX")
}
