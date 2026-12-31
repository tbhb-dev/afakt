// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workerrecord_test

import (
	"encoding/json/jsontext"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workerrecord"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
)

func joined() workerrecord.Server {
	return workerrecord.Server{
		Address: "https://worker-api.example.com:8443", TrustDomain: "prod.example.com",
		TrustBundle: jsontext.Value(`{"spiffe_sequence":1,"keys":["made-up"]}`),
		WorkerID:    "made-up-worker",
	}
}

func TestFolder(t *testing.T) {
	t.Parallel()

	folder := workerrecord.Folder{Path: t.TempDir(), Writer: atomicfile.Writer{Fail: nil}}

	_, empty := folder.Read()
	early := folder.SetTrustBundle(jsontext.Value(`{"keys":[]}`))
	id, idErr := folder.KeyID()

	if !errors.Is(empty, workerrecord.ErrNoServer) ||
		!errors.Is(early, workerrecord.ErrNoServer) || idErr != nil || len(id) < 26 {
		t.Fatalf("a new folder: %v, %v, key %q %v", empty, early, id, idErr)
	}

	other, err := workerrecord.Folder{Path: t.TempDir(), Writer: folder.Writer}.KeyID()
	if err != nil || other == id {
		t.Fatalf("two folders share a key's name: %q, %v", other, err)
	}

	server := joined()
	err = folder.Write(server)
	read, readErr := folder.Read()

	if errors.Join(err, readErr) != nil || !reflect.DeepEqual(read, server) {
		t.Fatalf("read %+v after write: %v", read, errors.Join(err, readErr))
	}

	server.TrustBundle = jsontext.Value(`{"spiffe_sequence":2,"keys":[]}`)
	err = folder.SetTrustBundle(server.TrustBundle)
	read, readErr = folder.Read()

	if errors.Join(err, readErr) != nil || !reflect.DeepEqual(read, server) {
		t.Fatalf("read %+v after a new bundle: %v", read, errors.Join(err, readErr))
	}

	err = folder.Remove()
	_, gone := folder.Read()
	kept, idErr := folder.KeyID()

	if errors.Join(err, idErr) != nil || !errors.Is(gone, workerrecord.ErrNoServer) || kept != id {
		t.Fatalf("after remove: %v, %v, key %q, %q before", err, gone, kept, id)
	}
}

// A worker that hasn't joined has no ID of its own yet.
func TestRefusesPartOfAServer(t *testing.T) {
	t.Parallel()

	folder := workerrecord.Folder{Path: t.TempDir(), Writer: atomicfile.Writer{Fail: nil}}
	server := joined()
	server.WorkerID = ""

	err := folder.Write(server)
	if err != nil {
		t.Fatal(err)
	}

	for name, spoil := range map[string]func(*workerrecord.Server){
		"address":       func(s *workerrecord.Server) { s.Address = "" },
		"trust domain":  func(s *workerrecord.Server) { s.TrustDomain = "" },
		"bundle":        func(s *workerrecord.Server) { s.TrustBundle = nil },
		"bundle's type": func(s *workerrecord.Server) { s.TrustBundle = jsontext.Value(`null`) },
	} {
		part := joined()
		spoil(&part)

		if folder.Write(part) == nil {
			t.Errorf("kept a server without its %s", name)
		}
	}

	if folder.SetTrustBundle(nil) == nil {
		t.Error("kept no trust bundle")
	}

	read, err := folder.Read()
	if err != nil || !reflect.DeepEqual(read, server) {
		t.Errorf("a refused write changed the server: %+v, %v", read, err)
	}
}

// Nothing takes a broken file for an empty one, so no call makes a new key's name.
func TestBrokenFile(t *testing.T) {
	t.Parallel()

	for name, content := range map[string]string{
		"empty": "", "cut off": `{"keyId":"a`, "part of a server": `{"server":{"address":"a"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			path := filepath.Join(dir, "server.json")
			folder := workerrecord.Folder{Path: dir, Writer: atomicfile.Writer{Fail: nil}}

			err := os.WriteFile(path, []byte(content), 0o600)
			if err != nil {
				t.Fatal(err)
			}

			_, read := folder.Read()
			id, idErr := folder.KeyID()

			for _, failed := range []error{
				read, idErr, folder.Write(joined()), folder.Remove(),
				folder.SetTrustBundle(joined().TrustBundle),
			} {
				if failed == nil || errors.Is(failed, workerrecord.ErrNoServer) ||
					!strings.Contains(failed.Error(), path) {
					t.Errorf("a broken file: %v", failed)
				}
			}

			left, err := os.ReadFile(filepath.Clean(path))
			if id != "" || err != nil || string(left) != content {
				t.Errorf("a broken file changed: %q, %q, %v", id, left, err)
			}
		})
	}
}

// The program can stop at each step of each write. The next start then reads what
// was there before, or what was written.
func TestStopAtEachStep(t *testing.T) {
	t.Parallel()

	changed := joined()
	changed.TrustBundle = jsontext.Value(`{"spiffe_sequence":2,"keys":[]}`)

	for name, write := range map[string]func(workerrecord.Folder) error{
		"Write": func(f workerrecord.Folder) error { return f.Write(changed) },
		"SetTrustBundle": func(f workerrecord.Folder) error {
			return f.SetTrustBundle(changed.TrustBundle)
		},
		"Remove": workerrecord.Folder.Remove,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checkStops(t, write)
		})
	}
}

func checkStops(t *testing.T, write func(workerrecord.Folder) error) {
	t.Helper()

	dir := t.TempDir()
	folder := workerrecord.Folder{Path: dir, Writer: atomicfile.Writer{Fail: nil}}

	err := folder.Write(joined())
	if err != nil {
		t.Fatal(err)
	}

	before := contents(t, dir)

	var stops []string // The folders as a stop would leave them.

	folder.Writer.Fail = func(step atomicfile.Step, _ string) error {
		stops = append(stops, copyFolder(t, dir, false))
		// A stop in the middle of a write leaves half of the new file.
		if step == atomicfile.Sync {
			stops = append(stops, copyFolder(t, dir, true))
		}

		return nil
	}

	err = write(folder)
	if err != nil {
		t.Fatal(err)
	}

	after := contents(t, dir)

	// Four steps, and a half-written file: a write that doesn't go through them
	// can leave half a file.
	if len(stops) != 5 {
		t.Fatalf("%d places to stop at, want 5", len(stops))
	}

	for i, stopped := range stops {
		got := contents(t, stopped)
		_, err = workerrecord.Folder{Path: stopped, Writer: atomicfile.Writer{Fail: nil}}.Read()

		if got != before && got != after || err != nil && !errors.Is(err, workerrecord.ErrNoServer) {
			t.Errorf("stop %d left %q, %v", i, got, err)
		}
	}
}

func contents(t *testing.T, dir string) string {
	t.Helper()

	data, err := atomicfile.Read(filepath.Join(dir, "server.json"))
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}

// copyFolder copies dir. With half, each temporary file loses its second half.
func copyFolder(t *testing.T, dir string, half bool) string {
	t.Helper()

	to := t.TempDir()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	for _, entry := range entries {
		data, err := atomicfile.Read(filepath.Join(dir, entry.Name()))
		if half && data != nil && strings.HasPrefix(entry.Name(), ".new-") {
			data = data[:len(data)/2]
		}

		err = errors.Join(err, os.WriteFile(filepath.Join(to, entry.Name()), data, 0o600))
		if err != nil {
			t.Fatal(err)
		}
	}

	return to
}

// A step that fails leaves the old file, or the new one after the rename.
func TestFailedStep(t *testing.T) {
	t.Parallel()

	full := errors.New("the disk is full")

	for _, step := range []atomicfile.Step{
		atomicfile.Write, atomicfile.Sync, atomicfile.Rename, atomicfile.SyncFolder,
	} {
		t.Run(string(step), func(t *testing.T) {
			t.Parallel()

			folder := workerrecord.Folder{Path: t.TempDir(), Writer: atomicfile.Writer{Fail: nil}}
			folder.Writer.Fail = func(at atomicfile.Step, _ string) error {
				if at == step {
					return full
				}

				return nil
			}

			id, idErr := folder.KeyID()
			err := folder.Write(joined())

			if id != "" || !errors.Is(idErr, full) || !errors.Is(err, full) {
				t.Errorf("key %q %v, write %v", id, idErr, err)
			}
		})
	}
}
