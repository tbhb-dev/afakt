// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config_test

import (
	"errors"
	"os"
	"strings"
	"syscall"
	"testing"
)

var _ error = syscall.Errno(0) // The errortype analyzer needs it.

// Safety: a regular file named .afakt never passes for a repository without a config.
func TestRepositoryFileForFolder(t *testing.T) {
	t.Chdir(t.TempDir())

	err := errors.Join(os.Mkdir(".git", 0o700), os.WriteFile(".afakt", nil, 0o600))
	if err != nil {
		t.Fatal(err)
	}

	noEnv := func(string) (string, bool) { return "", false }
	_, err = loader(nil, nil, false).LoadFlags(nil, noEnv, 8080)

	// The message names the folder, not the file that would be below it.
	want := ".afakt: " + syscall.ENOTDIR.Error()
	if !errors.Is(err, syscall.ENOTDIR) || !strings.HasSuffix(err.Error(), want) {
		t.Errorf("got %v, want %q", err, want)
	}
}
