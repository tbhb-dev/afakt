// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package releaselist_test

import (
	"bytes"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/releaselist"
	command "go.tbhb.dev/afakt/internal/cmd/release-list/release-list"
)

func TestRenewPassesThePreviousRootToTheList(t *testing.T) {
	t.Parallel()

	_, rootKey, rootErr := ed25519.GenerateKey(nil)
	_, key, keyErr := ed25519.GenerateKey(nil)
	der, derErr := x509.MarshalPKCS8PrivateKey(key)
	text := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Headers: nil, Bytes: der}))
	dir := t.TempDir()
	root, broken := dir+"/1.root.json", dir+"/broken.json"

	err := errors.Join(rootErr, keyErr, derErr, os.WriteFile(broken, []byte("{}"), 0o600),
		releaselist.CreateRoot(root, rootKey, key, time.Now()))
	if err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer

	args := []string{"renew", "--dir", dir, "--root", root, "--previous-root", broken}
	status := command.Main(args, &stdout, &stderr, func(string) string { return text })

	// Only the list reads what is in the file.
	want := "renew: verify previous root: "
	if status != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), want) {
		t.Fatal(status, stderr.String())
	}
}
