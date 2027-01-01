// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"bytes"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workloadapi/workloadapitest"
)

// The checks that no program and no file of a workload has the token or the host's key.

func (fixture *world) noSecretInProcess(pid int) {
	fixture.t.Helper()

	processes, err := os.OpenRoot("/proc")
	if errors.Is(err, fs.ErrNotExist) {
		return // This system does not expose process arguments through procfs.
	}

	if err != nil {
		fixture.t.Fatal(err)
	}

	defer func() { _ = processes.Close() }()

	for _, process := range []int{pid, os.Getpid()} {
		for _, name := range []string{"cmdline", "environ"} {
			data, err := processes.ReadFile(filepath.Join(strconv.Itoa(process), name))
			if err != nil || leaks(data) || fixture.hasKey(data) {
				fixture.t.Fatalf(
					"could not verify the secrets' absence from %s of a running process",
					name,
				)
			}
		}
	}
}

func (fixture *world) noSecretInFiles() {
	fixture.t.Helper()

	files, err := os.OpenRoot(fixture.dir)
	if err != nil {
		fixture.t.Fatal(err)
	}

	defer func() { _ = files.Close() }()

	err = fs.WalkDir(files.FS(), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
		}

		data, err := files.ReadFile(path)
		if leaks(data) || fixture.hasKey(data) {
			return errFixtureSecret
		}

		return err
	})
	if err != nil {
		fixture.t.Fatal(err)
	}
}

// noSecretForTheProxyOrTheGuest looks at what the proxy gets as its document, and at
// what the guest gets for its container.
func (fixture *world) noSecretForTheProxyOrTheGuest(
	instance vmprovider.Boot, create workloads.GuestContainer,
) {
	fixture.t.Helper()

	document, err := describe(instance)
	if err != nil {
		fixture.t.Fatal(err)
	}

	var sent bytes.Buffer

	err = document.Encode(&sent)
	if err != nil {
		fixture.t.Fatal(err)
	}

	asked, err := json.Marshal(create)
	if err != nil || leaks(sent.Bytes()) || leaks(asked) {
		fixture.t.Fatalf("the proxy's document or the container has a token: %v", err)
	}
}

// hasKey says whether data has the host's private key, as bytes, as text, or in PEM.
func (fixture *world) hasKey(data []byte) bool {
	key := fixture.host.Key.Reveal()

	return bytes.Contains(data, key) || bytes.Contains(data, []byte("PRIVATE KEY")) ||
		bytes.Contains(data, []byte(base64.StdEncoding.EncodeToString(key)[:64]))
}

func leaks(data []byte) bool {
	return bytes.Contains(data, []byte(workloadapitest.Token)) ||
		bytes.Contains(data, []byte(testToken)) ||
		bytes.Contains(data, []byte(base64.StdEncoding.EncodeToString([]byte(testToken))))
}
