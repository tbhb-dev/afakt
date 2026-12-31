// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"context"
	"errors"
	"fmt"
	"io"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cliprompt"
)

// ask shows text at the person's terminal, and asks the question there. Standard input
// can have something else, such as the string of a join. Only y answers yes. Without a
// person who can answer, it fails with [cliprompt.ErrInteractiveRequired] and shows
// nothing.
func (o Options) ask(ctx context.Context, text, question string) (bool, error) {
	mode, err := o.Output.Mode(o.Process.Getenv, true)
	if err != nil {
		return false, errors.Join(err)
	}

	if mode.Agent || mode.Format != cli.ModeHuman || o.Process.Getenv("CI") != "" {
		return false, cliprompt.ErrInteractiveRequired
	}

	keyboard, screen, err := o.Terminal()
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
