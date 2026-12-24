// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package releaselist_test exercises the linked release-list binary.
package releaselist_test

import (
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
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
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
	params.Cmds["keys"] = keys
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

// client writes the newest release as a go-tuf client finds it in list, or in
// DIR. It knows the first root, and keeps what it saw: client TO [DIR].
func client(script *testscript.TestScript, neg bool, args []string) {
	dir := "list"
	if len(args) > 1 {
		dir = args[1]
	}

	files := http.FileServer(http.Dir(script.MkAbs(dir)))
	// Bazel's sandbox on a Mac refuses sendfile, which net/http uses for a file
	// unless something hides the ReadFrom of its writer.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		files.ServeHTTP(struct{ http.ResponseWriter }{w}, req)
	}))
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
	err = found.Refresh()

	if neg {
		if err == nil {
			script.Fatalf("the client accepted the list")
		}

		script.Logf("refused: %v", err)
		_, err = io.WriteString(script.Stderr(), err.Error())
		script.Check(err)

		return
	}

	script.Check(err)
	info, err := found.GetTargetInfo("dev/latest.json")
	script.Check(err)
	_, data, err := found.DownloadTarget(info, "", "")
	script.Check(err)
	script.Check(os.WriteFile(script.MkAbs(args[0]), data, 0o600))
}
