// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package releaseroot_test

import (
	"bytes"
	"encoding/json"
	"io"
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

// piped runs a command that has to succeed, and returns what it wrote to a pipe.
func piped(t *testing.T, key string, args ...string) map[string]string {
	t.Helper()

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	status, stderr := run(writer, key, args...)
	closed := writer.Close()
	data, err := io.ReadAll(reader)

	var keys map[string]string
	if len(data) > 0 {
		err = json.Unmarshal(data, &keys)
	}

	if status != 0 || closed != nil || err != nil {
		t.Fatal(status, stderr, closed, err)
	}

	return keys
}

// ids are the identifiers of the keys of each role in a root file.
func ids(t *testing.T, path string, version int64) map[string][]string {
	t.Helper()

	root, err := metadata.Root().FromFile(path)
	if err != nil || root == nil || root.Signed.Version != version {
		t.Fatal("unexpected root:", path, err)

		return nil
	}

	found := map[string][]string{}
	for name, role := range root.Signed.Roles {
		found[name] = role.KeyIDs
	}

	return found
}

func TestRenewReplacesTheOnlineKey(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	first, second := dir+"/1.root.json", dir+"/2.root.json"
	keys := piped(t, "", "create", "--root", first)

	// Without the option there is no key to keep, so any output will do.
	file, err := os.CreateTemp(t.TempDir(), "")
	if status, stderr := run(file, keys["root"], "renew", "--root", first); err != nil || status != 0 {
		t.Fatal(status, stderr, err)
	}

	got := piped(t, keys["root"], "renew", "--replace-online-key", "--root", second)

	key, ok := releaselist.ParseKey(got["online"])
	if !ok || len(got) != 1 {
		t.Fatal("want one new online key:", len(got))
	}

	public, err := metadata.KeyFromPublicKey(key.Public())
	id, idErr := public.ID()
	if err != nil || idErr != nil {
		t.Fatal(err, idErr)
	}

	before, after := ids(t, second, 2), ids(t, dir+"/3.root.json", 3)
	for _, name := range []string{metadata.TARGETS, metadata.SNAPSHOT, metadata.TIMESTAMP} {
		if !slices.Equal(after[name], []string{id}) {
			t.Fatal("the new key isn't the one key of", name)
		}
	}

	if !slices.Equal(before[metadata.ROOT], after[metadata.ROOT]) {
		t.Fatal("the root key changed")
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

			if status != 1 || !strings.Contains(stderr, want) || err == nil ||
				strings.Contains(stderr, "PRIVATE KEY-") {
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
		_, unread, err := os.Pipe()
		status, stderr := run(unread, refused.key, refused.command, "--root", dir+"/"+refused.root)

		if err != nil || status != 1 || !strings.Contains(stderr, want) {
			t.Fatal(want, status, stderr, err)
		}
	}
}
