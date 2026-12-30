// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"bytes"
	"encoding/pem"
	"strings"
)

// PEMBlock returns the block of a key, if text is one PEM block with nothing before it, and
// nothing but line breaks after it. [pem.Decode] alone skips what comes before a block, also
// a broken one, and takes spaces after its last line.
func PEMBlock(text string) (*pem.Block, bool) {
	trimmed := strings.TrimRight(text, "\r\n")
	if !strings.HasPrefix(trimmed, "-----BEGIN ") || !strings.HasSuffix(trimmed, "-----") ||
		strings.Count(trimmed, "-----BEGIN") != 1 {
		return nil, false
	}

	block, rest := pem.Decode([]byte(text))
	if block == nil || len(bytes.Trim(rest, "\r\n")) != 0 {
		return nil, false
	}

	return block, true
}
