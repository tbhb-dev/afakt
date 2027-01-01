// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package machineid

import (
	"fmt"
	"os/user"
)

func currentUser() (string, error) {
	account, err := user.Current()
	if err != nil {
		return "", fmt.Errorf("look up running user: %w", err)
	}

	if account.Username == "" {
		return "", fmt.Errorf("%w: running user has no name", ErrUnavailable)
	}

	return account.Username, nil
}
