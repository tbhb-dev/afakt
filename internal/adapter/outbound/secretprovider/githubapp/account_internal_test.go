// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package githubapp

import (
	"strings"
	"testing"
)

func FuzzReadAccount(f *testing.F) {
	f.Fuzz(func(t *testing.T, body string) {
		account, err := readAccount(t.Context(), strings.NewReader(body), "test")
		if err == nil && (account.ClientID != "test" || strings.TrimSpace(account.Name) == "") {
			t.Fatal("accepted an invalid account")
		}
	})
}
