// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afakt

import (
	"context"
	"errors"

	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/support/cliprompt"
)

// prompter is the commands' view of a session.
type prompter struct{ session *cliprompt.Session }

func (p prompter) Confirm(ctx context.Context, question string, defaultYes bool) (bool, error) {
	yes, err := p.session.Confirm(ctx, question, defaultYes)

	return yes, promptError(err)
}

func (p prompter) Secret(ctx context.Context, prompt string) ([]byte, error) {
	value, err := p.session.Secret(ctx, prompt)

	return value, promptError(err)
}

func promptError(err error) error {
	switch {
	case errors.Is(err, cliprompt.ErrCanceled):
		return new(cmdutil.CancelError)
	case errors.Is(err, cliprompt.ErrTooLong):
		return errors.Join(cmdutil.NewCodeError("secret-too-large", "The input is over 32 KiB."))
	default:
		return err
	}
}
