// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package releaselist_test exercises the linked release-list binary.
package releaselist_test

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"embed"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/rogpeppe/go-internal/testscript"
	"github.com/sigstore/sigstore/pkg/signature"
	"github.com/theupdateframework/go-tuf/v2/metadata"
	"github.com/theupdateframework/go-tuf/v2/metadata/config"
	"github.com/theupdateframework/go-tuf/v2/metadata/updater"

	"go.tbhb.dev/afakt/internal/support/testkit"
)

//go:embed testdata/*.txt
var scripts embed.FS

func TestPublish(t *testing.T) {
	t.Parallel()

	binary := os.Getenv("RELEASE_LIST_TEST_BINARY")
	params, _ := testkit.CommandScripts(t, "release-list", binary, scripts)
	other := os.Getenv("RELEASE_ROOT_TEST_BINARY")
	rootParams, rootBinary := testkit.CommandScripts(t, "release-root", other, scripts)
	params.Setup = func(env *testscript.Env) error {
		env.Setenv("ROOT_BINARY", rootBinary)

		return setup(env)
	}
	params.Cmds["release-root"] = rootParams.Cmds["release-root"]
	params.Cmds["keys"], params.Cmds["create-into"] = keys, createInto(rootBinary)
	params.Cmds["edit"], params.Cmds["tree"], params.Cmds["client"] = edit, tree, client
	testscript.Run(t, params)
}

// setup makes the keys and the root of one list, and keys that must be refused.
func setup(env *testscript.Env) error {
	public, online, onlineErr := ed25519.GenerateKey(nil)
	_, other, otherErr := ed25519.GenerateKey(nil)
	curve, curveErr := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	root := metadata.Root(time.Now().Add(24 * time.Hour))
	failed := errors.Join(onlineErr, otherErr, curveErr)

	for _, role := range []string{"root", "targets", "snapshot", "timestamp"} {
		added, err := metadata.KeyFromPublicKey(public)
		failed = errors.Join(failed, err, root.Signed.AddKey(added, role))
	}

	signer, signerErr := signature.LoadSigner(online, crypto.Hash(0))
	_, signErr := root.Sign(signer)
	data, dataErr := root.ToBytes(false)

	for name, key := range map[string]any{"KEY": online, "OTHER_KEY": other, "CURVE_KEY": curve} {
		der, err := x509.MarshalPKCS8PrivateKey(key)
		block := &pem.Block{Type: "PRIVATE KEY", Headers: nil, Bytes: der}
		failed = errors.Join(failed, err)

		env.Setenv(name, string(pem.EncodeToMemory(block)))
	}

	text := env.Getenv("KEY")
	env.Setenv("BARE_KEY", strings.Split(text, "\n")[1])
	env.Setenv("CUT_KEY", strings.Replace(text, "MC4C", "MC4", 1))

	return errors.Join(failed, signerErr, signErr, dataErr,
		os.WriteFile(env.WorkDir+"/root.json", data, 0o600))
}

// keys sets ROOT_KEY and ONLINE_KEY from the output of release-root: keys FILE.
func keys(script *testscript.TestScript, _ bool, args []string) {
	var found map[string]string
	script.Check(json.Unmarshal([]byte(script.ReadFile(args[0])), &found))

	for name, key := range found {
		script.Setenv(strings.ToUpper(name)+"_KEY", key)
	}
}

type exitError interface {
	error
	ExitCode() int
}

// createInto runs create, which has to fail, with a standard output that can't
// hand on the keys: create-into null|file|gone.
func createInto(binary string) func(*testscript.TestScript, bool, []string) {
	return func(script *testscript.TestScript, _ bool, args []string) {
		var (
			out *os.File
			err error
		)

		switch args[0] {
		case "null":
			out, err = os.OpenFile(os.DevNull, os.O_WRONLY, 0)
		case "file":
			out, err = os.Create(script.MkAbs("file.txt"))
		case "gone":
			var reader *os.File

			reader, out, err = os.Pipe()
			script.Check(err)
			err = reader.Close()
		}

		script.Check(err)

		// #nosec G204 G702 -- The test runs the program that Bazel built.
		cmd := exec.CommandContext(context.Background(), binary,
			"create", "--root", script.MkAbs("list/metadata/1.root.json"))
		cmd.Stdout, cmd.Stderr = out, script.Stderr()
		err = cmd.Run()

		script.Check(out.Close())

		// A process that a signal ends has no exit status.
		exit, ok := errors.AsType[exitError](err)
		if !ok || exit.ExitCode() != 1 {
			script.Fatalf("want exit 1, got %v", err)
		}
	}
}

// edit copies a file with every old text replaced: edit FROM TO OLD NEW.
func edit(script *testscript.TestScript, _ bool, args []string) {
	text := strings.ReplaceAll(script.ReadFile(args[0]), args[2], args[3])
	script.Check(os.WriteFile(script.MkAbs(args[1]), []byte(text), 0o600))
}

// tree writes the names and contents of every file of the list: tree TO.
func tree(script *testscript.TestScript, _ bool, args []string) {
	var all strings.Builder

	dir := os.DirFS(script.MkAbs("list"))
	script.Check(fs.WalkDir(dir, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}

		data, err := fs.ReadFile(dir, path)
		all.WriteString(path + "\n" + string(data) + "\n")

		return err //nolint:wrapcheck // The walk reports it as it is.
	}))
	script.Check(os.WriteFile(script.MkAbs(args[0]), []byte(all.String()), 0o600))
}

// client writes the newest release as a go-tuf client finds it: client TO.
func client(script *testscript.TestScript, _ bool, args []string) {
	server := httptest.NewServer(http.FileServer(http.Dir(script.MkAbs("list"))))
	defer server.Close()

	cfg, err := config.New(server.URL+"/metadata", []byte(script.ReadFile("root.json")))
	if err != nil || cfg == nil {
		script.Fatalf("no client configuration: %v", err)

		return
	}

	cfg.LocalMetadataDir, cfg.LocalTargetsDir = script.MkAbs("seen"), script.MkAbs(".")
	cfg.RemoteTargetsURL = server.URL + "/targets"
	found, err := updater.New(cfg)
	script.Check(err)
	script.Check(found.Refresh())
	info, err := found.GetTargetInfo("dev/latest.json")
	script.Check(err)
	_, data, err := found.DownloadTarget(info, "", "")
	script.Check(err)
	script.Check(os.WriteFile(script.MkAbs(args[0]), data, 0o600))
}
