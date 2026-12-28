// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package stackdump

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Catch opens the file for stack dumps in the folder, which must be private already, and
// writes one at each signal from quit until the caller calls what it returns. If it can't
// open the file, it still takes the signal, because that would end the server. Without a
// folder, it does nothing. Quit is [go.tbhb.dev/afakt/internal/driver/signals.Driver.Quit].
func Catch(
	ctx context.Context, log *slog.Logger, folder string,
	quit func() (<-chan os.Signal, func()),
) func() {
	if folder == "" {
		return func() {}
	}

	// Logs don't contain paths.
	reason := func(err error) string { return strings.ReplaceAll(err.Error(), folder, "FOLDER") }

	quits, stop := quit() // First, because the watchdog may already ask.
	ended := make(chan struct{})

	file, opened := Open(folder, time.Now())
	if opened != nil {
		log.WarnContext(ctx, "the server can't write stack dumps", "error", reason(opened))
	}

	go func() {
		defer close(ended)

		for range quits {
			err := opened
			if err == nil { // Without a file, it would collect the stacks for nothing.
				err = Write(file, time.Now())
			}

			// ast-grep-ignore: fault-handling-002 -- The server works without the dump, which only helps to find a cause.
			if err != nil {
				log.WarnContext(ctx, "no stack dump",
					"event", "stack-dump-failed", "error", reason(err))

				continue
			}

			log.InfoContext(ctx, "wrote a stack dump",
				"event", "stack-dump", "file.name", filepath.Base(file.Name()))
		}
	}()

	return func() {
		stop()
		<-ended

		_ = file.Close()
	}
}
