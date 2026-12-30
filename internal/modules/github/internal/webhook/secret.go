// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package webhook

import (
	"bytes"
	"fmt"
	"os"

	"go.tbhb.dev/afakt/internal/domain/secret"
)

// ReadSecret reads the key that signs GitHub's webhooks from path, without the one line
// break that ends the file. Without a path, there's no key, and the handler refuses
// every request. Errors name the path, never the contents.
func ReadSecret(path string) (secret.Bytes, error) {
	if path == "" {
		return secret.Bytes{}, nil
	}

	// #nosec G304 -- Operator-provided secret path.
	contents, err := os.ReadFile(path)
	if err != nil {
		return secret.Bytes{}, fmt.Errorf("AFAKT_WEBHOOKS_GITHUB_SECRET_FILE: %w", err)
	}

	if trimmed, ok := bytes.CutSuffix(contents, []byte("\r\n")); ok {
		return secret.NewBytes(trimmed), nil
	}

	return secret.NewBytes(bytes.TrimSuffix(contents, []byte("\n"))), nil
}
