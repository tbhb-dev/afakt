// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package confirm asks a yes-or-no question at the person's terminal, even while
// standard input carries piped data.
package confirm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cliprompt"
)

// Terminal opens the terminal that the person is at.
type Terminal func() (keyboard, screen *os.File, err error)

// Ask shows text at the person's terminal, and asks the question there. Standard input
// can have something else, such as a pasted string. Only y answers yes. Without a
// person who can answer, it fails with [cliprompt.ErrInteractiveRequired] and shows
// nothing. The mode is the command's, resolved as for a terminal.
func Ask(
	ctx context.Context,
	getenv func(string) string,
	terminal Terminal,
	mode cli.OutputMode,
	text, question string,
) (bool, error) {
	if mode.Agent || mode.Format != cli.ModeHuman || getenv("CI") != "" {
		return false, cliprompt.ErrInteractiveRequired
	}

	keyboard, screen, err := terminal()
	if err != nil {
		return false, fmt.Errorf("%w: %w", cliprompt.ErrInteractiveRequired, err)
	}

	defer func() { _, _ = keyboard.Close(), screen.Close() }()

	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	// The terminal is as before again when this returns, so Ctrl+C interrupts.
	session := cliprompt.New(keyboard, screen, func() { cancel(new(cli.CancelError)) })
	defer session.Close()

	_, err = io.WriteString(screen, text)
	if err != nil {
		return false, fmt.Errorf("write to the terminal: %w", err)
	}

	yes, err := session.Agree(ctx, question)
	if errors.Is(err, cliprompt.ErrCanceled) {
		err = new(cli.CancelError)
	}

	return yes, errors.Join(err)
}
