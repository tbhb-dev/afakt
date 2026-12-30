// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package webhook

import (
	"bytes"
	"fmt"
	"os"
	"slices"
)

// ReadSecret reads the key that signs GitHub's webhooks from path, without the one line
// break that ends the file. Without a path, there's no key, and the handler refuses
// every request. Errors name the variable, never the contents.
//
// The result gives the key. It's a function, so that fmt of a struct that holds it can't
// print the key.
func ReadSecret(path string) (func() []byte, error) {
	if path == "" {
		return func() []byte { return nil }, nil
	}

	// #nosec G304 -- Operator-provided secret path.
	contents, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("AFAKT_WEBHOOKS_GITHUB_SECRET_FILE: %w", err)
	}

	key, ok := bytes.CutSuffix(contents, []byte("\r\n"))
	if !ok {
		key = bytes.TrimSuffix(contents, []byte("\n"))
	}

	return func() []byte { return slices.Clone(key) }, nil
}
