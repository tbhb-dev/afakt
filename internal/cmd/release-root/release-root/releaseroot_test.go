// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package releaseroot_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/theupdateframework/go-tuf/v2/metadata"

	"go.tbhb.dev/afakt/internal/adapter/outbound/releaselist"
	releaseroot "go.tbhb.dev/afakt/internal/cmd/release-root/release-root"
)

// run calls the command with RELEASE_ROOT_KEY set to key.
func run(stdout *os.File, key string, args ...string) (int, string) {
	var stderr bytes.Buffer

	status := releaseroot.Main(args, stdout, &stderr, func(string) string { return key })

	return status, stderr.String()
}

// piped returns the keys that a command, which has to succeed, writes to a pipe.
func piped(t *testing.T, key string, args ...string) map[string]string {
	t.Helper()

	reader, writer, pipeErr := os.Pipe()
	status, stderr := run(writer, key, args...)

	var keys map[string]string

	err := errors.Join(pipeErr, writer.Close(), json.NewDecoder(reader).Decode(&keys))
	if status != 0 || err != nil {
		t.Fatal(status, stderr, err)
	}

	return keys
}

func TestRenewReplacesTheOnlineKey(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	keys := piped(t, "", "create", "--root", dir+"/1.root.json")
	got := piped(t, keys["root"], "renew", "--replace-online-key", "--root", dir+"/1.root.json")

	key, ok := releaselist.ParseKey(got["online"])
	if !ok || len(got) != 1 {
		t.Fatal("want one new online key:", len(got))
	}

	public, publicErr := metadata.KeyFromPublicKey(key.Public())
	root, rootErr := metadata.Root().FromFile(dir + "/2.root.json")

	if publicErr != nil || public == nil || rootErr != nil || root == nil || root.Signed.Version != 2 {
		t.Fatal("unexpected root:", publicErr, rootErr)

		return
	}

	id, err := public.ID()
	for _, name := range []string{metadata.TARGETS, metadata.SNAPSHOT, metadata.TIMESTAMP} {
		if role := root.Signed.Roles[name]; err != nil || role == nil || !slices.Equal(role.KeyIDs, []string{id}) {
			t.Fatal("the new key isn't the one key of", name, err)
		}
	}
}

func TestNoRootIsLeftWithoutItsKeys(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	keys := piped(t, "", "create", "--root", dir+"/1.root.json")
	file, fileErr := os.CreateTemp(t.TempDir(), "")
	reader, gone, pipeErr := os.Pipe()

	if fileErr != nil || pipeErr != nil || reader.Close() != nil {
		t.Fatal(fileErr, pipeErr)
	}

	for stdout, want := range map[*os.File]string{file: "is not a pipe", gone: "write keys: "} {
		for path, args := range map[string][]string{
			dir + "/new.json":    {"create", "--root", dir + "/new.json"},
			dir + "/2.root.json": {"renew", "--replace-online-key", "--root", dir + "/1.root.json"},
		} {
			status, stderr := run(stdout, keys["root"], args...)
			_, err := os.Stat(path)

			if status != 1 || !strings.Contains(stderr, want) || err == nil {
				t.Fatal(args, status, stderr, err)
			}
		}
	}

	if info, err := file.Stat(); err != nil || info.Size() != 0 {
		t.Fatal("wrote to a file:", err)
	}

	for want, refused := range map[string]struct{ key, command, root string }{
		"RELEASE_ROOT_KEY is not one":   {"no key", "renew", "1.root.json"},
		"did not sign the current root": {keys["online"], "renew", "1.root.json"},
		"renew: verify current root: ":  {keys["root"], "renew", "none.json"},
		"create: create: ":              {keys["root"], "create", "1.root.json"},
	} {
		status, stderr := run(gone, refused.key, refused.command, "--root", dir+"/"+refused.root)
		if status != 1 || !strings.Contains(stderr, want) {
			t.Fatal(want, status, stderr)
		}
	}
}
