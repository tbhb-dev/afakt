// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktrelease_test

import (
	"bytes"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/afaktrelease"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/adapters/releaselist"
	"go.tbhb.dev/afakt/internal/platform/cli"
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
		"list", "renew", "--dir", dir, "--root", root, "--previous-root", broken)

	want := "renew: verify previous root: "
	if status != 1 || stdout.Len() != 0 || !strings.Contains(stderr, want) {
		t.Fatal(status, stderr)
	}
}
