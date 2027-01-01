// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktrelease_test

import (
	"bytes"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/afaktrelease"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/adapters/releaselist"
	release "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

const (
	rootFlag     = "--root"
	dirFlag      = "--dir"
	listNoun     = "list"
	renewVerb    = "renew"
	platformFlag = "--platform"
	darwinARM64  = "darwin_arm64"
	linuxAMD64   = "linux_amd64"
	windowsAMD64 = "windows_amd64"
)

func runCommand(
	stdout io.Writer, keyName, keyValue string, args ...string,
) (int, string) {
	var stderr bytes.Buffer

	process := cli.Process{
		Args:   args,
		Stdin:  nil,
		Stdout: stdout,
		Stderr: &stderr,
		LookupEnv: func(name string) (string, bool) {
			if name == keyName {
				return keyValue, keyValue != ""
			}

			return "", false
		},
		Version: "",
	}

	mod, err := afaktrelease.New(afaktrelease.Deps{Process: process})
	if err != nil {
		return cli.Exit(err, &stderr, cli.OutputMode{Format: "", Agent: false}), stderr.String()
	}

	root := new(cobra.Command)
	root.Use = "afakt-release"
	root.SilenceErrors, root.SilenceUsage = true, true
	root.SetOut(stdout)
	root.SetErr(&stderr)
	root.SetFlagErrorFunc(cli.FlagErrorFunc)
	mod.RegisterCLI(root)
	root.SetArgs(args)

	var plain cli.OutputMode

	return cli.Exit(root.Execute(), &stderr, plain), stderr.String()
}

func TestRenewPassesThePreviousRootToTheList(t *testing.T) {
	t.Parallel()

	_, rootKey, rootErr := ed25519.GenerateKey(nil)
	_, key, keyErr := ed25519.GenerateKey(nil)
	der, derErr := x509.MarshalPKCS8PrivateKey(key)
	text := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Headers: nil, Bytes: der}))
	dir := t.TempDir()
	root, broken := dir+"/1.root.json", dir+"/broken.json"

	signer := releaselist.Signer{Now: time.Now}

	err := errors.Join(rootErr, keyErr, derErr, os.WriteFile(broken, []byte("{}"), 0o600),
		signer.CreateRoot(root, rootKey, key))
	if err != nil {
		t.Fatal(err)
	}

	var stdout bytes.Buffer

	status, stderr := runCommand(&stdout, "RELEASE_LIST_KEY", text,
		listNoun, renewVerb, dirFlag, dir, rootFlag, root, "--previous-root", broken)

	want := "renew: verify previous root: "
	if status != 1 || stdout.Len() != 0 || !strings.Contains(stderr, want) {
		t.Fatal(status, stderr)
	}
}

func writeProductRelease(t *testing.T, path string) {
	t.Helper()

	platform := release.Platform{
		Address: "ghcr.io/example/awerk@sha256:" + strings.Repeat("b", 64),
		Digest:  "sha256:" + strings.Repeat("a", 64),
		Size:    100,
	}

	data, err := json.Marshal(release.Release{
		Version: "v1.0.0", Commit: strings.Repeat("c", 40), Sequence: 1,
		Identity: "https://github.com/example/awerk/.github/workflows/release.yml@refs/heads/main",
		Platforms: map[string]release.Platform{
			darwinARM64: platform, linuxAMD64: platform, windowsAMD64: platform,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(path, data, 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

func TestPublishAndRenewProductList(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	root := filepath.Join(dir, "1.root.json")
	keys := piped(t, "", "root", "create", rootFlag, root)
	input := filepath.Join(dir, "release.json")
	writeProductRelease(t, input)

	platforms := []string{
		platformFlag, darwinARM64, platformFlag, linuxAMD64,
		platformFlag, windowsAMD64,
	}
	publish := []string{listNoun, "publish", dirFlag, dir, rootFlag, root, "--release", input}
	renew := []string{listNoun, renewVerb, dirFlag, dir, rootFlag, root}

	refuseProductPlatforms(t, keys["online"], publish)

	var stdout bytes.Buffer

	status, stderr := runCommand(&stdout, "RELEASE_LIST_KEY", keys["online"],
		append(publish, platforms...)...)
	if status != 0 || !strings.Contains(stdout.String(), `added "v1.0.0"`) {
		t.Fatal(status, stderr, stdout.String())
	}

	refuseProductPlatforms(t, keys["online"], renew)

	newKeys := piped(t, keys["root"], "root", renewVerb, "--replace-online-key", rootFlag, root)

	stdout.Reset()

	status, stderr = runCommand(&stdout, "RELEASE_LIST_KEY", newKeys["online"], append([]string{
		listNoun, renewVerb, dirFlag, dir, rootFlag, filepath.Join(dir, "2.root.json"),
		"--previous-root", root,
	}, platforms...)...)
	if status != 0 || stdout.String() != "signed dev, targets, snapshot and timestamp\n" {
		t.Fatal(status, stderr, stdout.String())
	}
}

func refuseProductPlatforms(t *testing.T, key string, commands ...[]string) {
	t.Helper()

	for _, command := range commands {
		for _, test := range []struct {
			flags []string
			want  string
		}{
			{nil, "release is invalid: platforms"},
			{[]string{"--platform="}, "platform name is empty"},
			{
				[]string{platformFlag, linuxAMD64, platformFlag, linuxAMD64},
				`platform "linux_amd64" was given more than once`,
			},
			{[]string{platformFlag, linuxAMD64}, "release is invalid: platforms"},
			{[]string{
				platformFlag, darwinARM64, platformFlag, linuxAMD64,
				platformFlag, "linux_arm64",
			}, "release is invalid: linux_arm64 digest"},
		} {
			var stdout bytes.Buffer

			status, stderr := runCommand(&stdout, "RELEASE_LIST_KEY", key,
				append(slices.Clone(command), test.flags...)...)
			if status != 1 || stdout.Len() != 0 || !strings.Contains(stderr, test.want) {
				t.Errorf("%s %s %v: got %d, %q, %q, want error containing %q",
					command[0], command[1], test.flags, status, stdout.String(), stderr, test.want)
			}
		}
	}
}
