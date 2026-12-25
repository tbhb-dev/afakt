// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload

import (
	"errors"
	"fmt"
	"os"

	"go.tbhb.dev/afakt/internal/config"
)

// modelSocket returns the path of the socket on which the server takes the model
// requests of workloads with an LLM profile.
func modelSocket(folders config.Folders) (string, error) {
	if folders.Link == "" {
		return "", fmt.Errorf("no folder for the server's link.sock: %w", os.ErrInvalid)
	}

	return folders.Link, errors.Join(config.CheckSocket(folders.Link))
}
