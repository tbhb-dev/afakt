// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// What a worker that has joined has stored. The names and the form must stay, or an
// update takes the worker's key from it.

package workerkey_test

import (
	"bytes"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workerkey"
)

const (
	// A key in PKCS #8 that a worker stored as an item, and its folder's record.
	storedItem = "" +
		"308187020100301306072a8648ce3d020106082a8648ce3d030107046d306b02010104208c4a08e91a4b645344a0a840" +
		"79e554dde3370015336ad65462c11098e80dc75da14403420004468b973ffffa90cf8caa3e982a4ed8fa1cd69a717a2d" +
		"dc034efa76704ded673ccd13da490269dea68d201f13ac7a9356ed9ca2dd9fe331fb645d0609b2cbfb44"
	storedItemRecord = `{"keyId":"2D6D275YL4U6C23O4QKNCWEH2Q",` + storedServer + `}`

	// The same for a worker that keeps its key in a file.
	storedFile = "" +
		"308187020100301306072a8648ce3d020106082a8648ce3d030107046d306b020101042036b32783bc7549f958540a3e" +
		"24c46ef71286b8c4d423a3a6ead3332975156be7a144034200042e5d1538eeb0e55c827a80b5f7d4ad6dd8e60e45fc7f" +
		"ae73355c7128877ada3b636c68d574059375f42a6c0781e55acf65bef0797848c1688a476ea509dedaf3"
	storedFileRecord = `{` + storedServer + `}`

	storedServer = `"server":{"address":"https://worker-api.example.com",` +
		`"trustDomain":"prod.example.com","trustBundle":{"keys":[]},"workerId":"made-up-worker"}`
)

// A worker that has joined finds the key that it stored before, and writes nothing.
func TestStoredKeyStays(t *testing.T) {
	t.Parallel()

	each(t, func(t *testing.T, inFile bool) {
		t.Helper()

		record, value := storedItemRecord, storedItem
		if inFile {
			record, value = storedFileRecord, storedFile
		}

		der, err := hex.DecodeString(value)
		if err != nil {
			t.Fatal(err)
		}

		home, kept := folder(t), newStore()

		recordErr := os.WriteFile(filepath.Join(home.Path, "server.json"), []byte(record), 0o600)

		if inFile {
			err = os.WriteFile(filepath.Join(home.Path, "lasting.key"), der, 0o600)
		} else {
			_, err = kept.fake.Put(t.Context(), "afakt-worker/2D6D275YL4U6C23O4QKNCWEH2Q", der)
		}

		err = errors.Join(recordErr, err)
		if err != nil {
			t.Fatal(err)
		}

		got, err := workerkey.New(home, kept).KeepInFile(inFile).Key(t.Context())
		if err != nil {
			t.Fatal(err)
		}

		found, err := x509.MarshalPKCS8PrivateKey(got.Reveal())
		if err != nil || !bytes.Equal(found, der) || len(kept.wrote) != 0 {
			t.Errorf("another key, or a write: %v", err)
		}
	})
}
