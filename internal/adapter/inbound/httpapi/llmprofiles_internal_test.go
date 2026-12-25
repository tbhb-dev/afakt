// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"strings"
	"testing"
)

// The parsers of a change take only what profileTag writes, and only a secret's ID.
func FuzzParseChange(f *testing.F) {
	f.Fuzz(func(t *testing.T, tag, patch string) {
		seen, err := parseTag(tag)
		if err == nil && (profileTag(seen) != tag || seen.Revision-1 >= 1<<63-1) {
			t.Errorf("the tag %q became %+v", tag, seen)
		}

		secretID, err := parsePatch([]byte(patch))
		if err == nil && !strings.HasPrefix(secretID, "secret_") {
			t.Errorf("the patch %q became %q", patch, secretID)
		}
	})
}
