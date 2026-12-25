// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload //nolint:testpackage // The check is private to the launch.

import (
	"errors"
	"os"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/config"
)

func TestModelSocket(t *testing.T) {
	t.Parallel()

	for link, want := range map[string]error{
		"/run/link.sock":               nil,
		"":                             os.ErrInvalid,
		"/" + strings.Repeat("a", 200): os.ErrInvalid,
	} {
		var folders config.Folders

		folders.Link = link

		got, err := modelSocket(folders)
		if !errors.Is(err, want) || (err == nil && got != link) {
			t.Errorf("%q: got %q, %v, want %v", link, got, err, want)
		}
	}
}
