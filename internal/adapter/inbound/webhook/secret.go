// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package webhook

import (
	"bytes"
	"fmt"
	"os"
)

// ReadSecret reads the key that signs GitHub's webhooks from path, without the one line
// break that ends the file. Without a path, there's no key, and the handler refuses
// every request. Errors name the path, never the contents.
func ReadSecret(path string) ([]byte, error) {
	if path == "" {
		return nil, nil
	}

	// #nosec G304 -- Operator-provided secret path.
	secret, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("AFAKT_WEBHOOKS_GITHUB_SECRET_FILE: %w", err)
	}

	if trimmed, ok := bytes.CutSuffix(secret, []byte("\r\n")); ok {
		return trimmed, nil
	}

	return bytes.TrimSuffix(secret, []byte("\n")), nil
}
