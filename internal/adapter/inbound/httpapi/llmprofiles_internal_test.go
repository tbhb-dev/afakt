// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"encoding/json/jsontext"
	"strings"
	"testing"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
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

func FuzzLaunchRequest(f *testing.F) {
	checker, err := wirecheck.New(serverv1.Schemas)
	if err != nil {
		f.Fatal(err)
	}

	f.Fuzz(func(t *testing.T, raw []byte) {
		got, err := decodeLaunch(checker, raw)
		if err == nil && (got.Validate() != nil || !jsontext.Value(raw).IsValid()) {
			t.Fatal("accepted an invalid launch")
		}
	})
}
