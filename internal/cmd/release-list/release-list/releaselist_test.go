// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package releaselist_test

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

	"go.tbhb.dev/afakt/internal/adapter/outbound/releaselist"
	command "go.tbhb.dev/afakt/internal/cmd/release-list/release-list"
)

const release = `{"version":"v1","commit":"a","sequence":1,"identity":"i","platforms":{` +
	`"linux_amd64":` + platform + `,"linux_arm64":` + platform +
	`,"darwin_arm64":` + platform + `,"windows_amd64":` + platform + `}}`

const platform = `{"address":"r.test/b@sha256:` +
	`ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff","digest":"sha256:` +
	`aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","size":1}`

// newKey returns a key, and its PEM block as the environment holds it.
func newKey(t *testing.T) (ed25519.PrivateKey, string) {
	t.Helper()

	_, key, keyErr := ed25519.GenerateKey(nil)
	der, derErr := x509.MarshalPKCS8PrivateKey(key)

	err := errors.Join(keyErr, derErr)
	if err != nil {
		t.Fatal(err)
	}

	block := &pem.Block{Type: "PRIVATE KEY", Headers: nil, Bytes: der}

	return key, string(pem.EncodeToMemory(block))
}

func TestCommandsSignWithAReplacedKeyAndSayWhatStopsThem(t *testing.T) {
	t.Parallel()

	rootKey, _ := newKey(t)
	online, onlineText := newKey(t)
	next, nextText := newKey(t)
	dir := t.TempDir()
	first, list, file := dir+"/1.root.json", dir+"/list", dir+"/release.json"
	err := errors.Join(releaselist.CreateRoot(first, rootKey, online, time.Now()),
		os.WriteFile(file, []byte(release), 0o600))
	second, renewErr := releaselist.RenewRoot(first, rootKey, next, time.Now())

	if err != nil || renewErr != nil {
		t.Fatal(err, renewErr)
	}

	_, gone := io.Pipe() // Its writes fail once it is closed.
	if gone.Close() != nil {
		t.Fatal("can't close")
	}

	publish := []string{"publish", "--dir", list, "--root", first, "--release", file}
	renew := []string{"renew", "--dir", list, "--root", first}
	replaced := []string{"renew", "--dir", list, "--root", second}
	with := func(args []string, more ...string) []string { return append(args[:len(args):len(args)], more...) }

	// The steps run in order on one list. Each want is all or part of one stream.
	for _, step := range []struct {
		key  string
		args []string
		out  io.Writer
		want string
	}{
		{onlineText, renew, nil, "renew: no list to renew"},
		{"no key", publish, nil, "RELEASE_LIST_KEY is not one"},
		{onlineText, with(publish, "--root", dir+"/none"), nil, "read root: "},
		{onlineText, with(publish, "--release", dir+"/none"), nil, "read release: "},
		{nextText, publish, nil, "publish: sign "},
		{onlineText, publish, nil, `added "v1" to the list`},
		{onlineText, publish, gone, "write result: "},
		{onlineText, renew, nil, "signed timestamp\n"},
		{nextText, with(replaced, "--previous-root", dir+"/none"), nil, "read previous root: "},
		{nextText, with(replaced, "--previous-root", first), nil, "signed dev, targets, snapshot and timestamp\n"},
		{nextText, replaced, nil, "signed timestamp\n"},
	} {
		var stdout, stderr bytes.Buffer

		out := step.out
		if out == nil {
			out = &stdout
		}

		status := command.Main(step.args, out, &stderr, func(string) string { return step.key })
		failed := !strings.HasPrefix(step.want, "signed") && !strings.HasPrefix(step.want, "added")

		if got := stdout.String() + stderr.String(); (status != 0) != failed || !strings.Contains(got, step.want) {
			t.Fatal(step.want, status, got)
		}
	}
}
