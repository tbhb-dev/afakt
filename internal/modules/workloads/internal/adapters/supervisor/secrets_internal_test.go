// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"bytes"
	"encoding/base64"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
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

// hasKey says whether data has the host's private key, as bytes, as text, or in PEM.
func (fixture *world) hasKey(data []byte) bool {
	key := fixture.host.Key.Reveal()

	return bytes.Contains(data, key) || bytes.Contains(data, []byte("PRIVATE KEY")) ||
		bytes.Contains(data, []byte(base64.StdEncoding.EncodeToString(key)[:64]))
}

func leaks(data []byte) bool {
	return bytes.Contains(data, []byte(testToken)) ||
		bytes.Contains(data, []byte(base64.StdEncoding.EncodeToString([]byte(testToken))))
}
