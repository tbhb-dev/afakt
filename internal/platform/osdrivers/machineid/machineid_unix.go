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

	return account.Username, nil
}
