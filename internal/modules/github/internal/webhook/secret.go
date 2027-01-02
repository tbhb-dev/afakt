// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package webhook loads GitHub's webhook secret and checks request signatures.
package webhook

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"slices"
)

// minSecret is the fewest bytes of a secret. A shorter one can be guessed from one signed
// webhook.
const minSecret = 32

// secretSetting is the variable that afakt-server-next takes the path from.
const secretSetting = "AFAKT_NEXT_WEBHOOKS_GITHUB_" + "SECRET_FILE"

var errShortSecret = errors.New("the secret has fewer than 32 bytes")

// ReadSecret reads the key that signs GitHub's webhooks from path, without the one line
// break that ends the file, and refuses a short one. Without a path, there's no key, and
// the handler refuses every request. Errors name the variable, never the contents.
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
		return nil, fmt.Errorf("%s: %w", secretSetting, err)
	}

	key, ok := bytes.CutSuffix(contents, []byte("\r\n"))
	if !ok {
		key = bytes.TrimSuffix(contents, []byte("\n"))
	}

	if len(key) < minSecret {
		return nil, fmt.Errorf("%s: %w", secretSetting, errShortSecret)
	}

	return func() []byte { return slices.Clone(key) }, nil
}
