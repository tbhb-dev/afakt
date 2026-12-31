// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package spiffe

import (
	"encoding/base64"
	"encoding/json"
	"strings"
)

const (
	bearer     = "Bearer "
	proofRunes = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_."
)

// bearerProof returns what follows Bearer in an Authorization header.
func bearerProof(authorization Secret) (string, error) {
	proof, ok := strings.CutPrefix(authorization.Reveal(), bearer)
	if !ok {
		return "", refuse(CheckForm)
	}

	return proof, nil
}

// header checks the size and the shape of a token or a statement, the cheap checks
// that come first, and returns the fields of its header. The libraries parse the
// proof itself. They're more lenient, so this comes before them.
func header(proof string) (map[string]any, error) {
	outside := func(r rune) bool { return !strings.ContainsRune(proofRunes, r) }
	if len(proof) > MaxProofBytes || strings.Count(proof, ".") != 2 ||
		strings.ContainsFunc(proof, outside) {
		return nil, refuse(CheckForm)
	}

	encoded, _, _ := strings.Cut(proof, ".")

	decoded, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return nil, refuse(CheckForm)
	}

	var fields map[string]any

	err = json.Unmarshal(decoded, &fields)
	if err != nil {
		return nil, refuse(CheckForm)
	}

	return fields, nil
}
