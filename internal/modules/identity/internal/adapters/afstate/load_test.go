// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afstate_test

import (
	"bytes"
	"crypto/x509"
	"errors"
	"io/fs"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/secretstore/secret"
)

// loads checks that the computer has this sign-in, with this key.
func loads(t *testing.T, desk computer, want identity.LocalSignIn, der []byte) {
	t.Helper()

	got, key, err := desk.state.Load(t.Context())
	must(t, err)

	read, err := x509.MarshalPKCS8PrivateKey(key.Reveal())
	must(t, err)

	if !reflect.DeepEqual(got, want) || !bytes.Equal(read, der) {
		t.Errorf("loaded %+v, and the key is the saved one: %t", got, bytes.Equal(read, der))
	}
}

// A load finds the key where the sign-in says, writes nothing, and turns the
// windows of the system's store off before it opens the store.
func TestLoad(t *testing.T) {
	t.Parallel()

	for name, inFile := range map[string]bool{"in a file": true, "in the store": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			desk := newComputer(t)
			want, der := desk.save(t, inFile)
			before, err := os.ReadDir(desk.folder)
			must(t, err)

			loads(t, desk, want, der)

			after, err := os.ReadDir(desk.folder)
			must(t, err)

			calls := []string{"forbid", "get"}
			if inFile {
				calls = nil
			}

			if len(after) != len(before) || !slices.Equal(desk.store.called(), calls) {
				files := len(after) - len(before)
				t.Errorf("%d new files; calls %v", files, desk.store.called())
			}
		})
	}
}

// Only a missing file or key is not-signed-in, and neither makes a key.
func TestLoadSignedOut(t *testing.T) {
	t.Parallel()

	none := newComputer(t)
	gone := newComputer(t)
	gone.save(t, false)
	delete(gone.store.items, item)

	removed := newComputer(t)
	removed.save(t, true)
	must(t, os.Remove(removed.path("af.key")))

	for _, desk := range []computer{none, gone, removed} {
		_, _, err := desk.state.Load(t.Context())
		_, made := os.Stat(desk.path("af.key"))

		if !errors.Is(err, identity.ErrNotSignedIn) || len(desk.store.items) != 0 ||
			!errors.Is(made, fs.ErrNotExist) {
			t.Errorf("%v, items %d, key file %v", err, len(desk.store.items), made)
		}
	}
}

// A broken or unknown form names the file, and never counts as signed out.
func TestLoadBroken(t *testing.T) {
	t.Parallel()

	for name, spoil := range map[string][2]string{
		"empty":                {"", ""},
		"cut off":              {"}", ""},
		"an unknown part":      {`{"address"`, `{"more":1,"address"`},
		"a missing part":       {`,"keyInFile":true`, ""},
		"a part twice":         {`{"address"`, `{"keyInFile":true,"address"`},
		"another address":      {"https://", "http://"},
		"another trust domain": {`"` + domain + `"`, `"Not A Name"`},
		"no bundle":            {`"spiffe_sequence"`, `"sequence"`},
		"no client":            {client, "a/b"},
		"another client":       {client, "somebody-else"},
		"no certificate":       {"BEGIN CERTIFICATE", "BEGIN NOTHING"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			desk := newComputer(t)
			desk.save(t, true)

			data, err := os.ReadFile(desk.path("signin.json"))
			must(t, err)

			if name == "empty" {
				data = nil
			} else if !strings.Contains(string(data), spoil[0]) {
				t.Fatalf("nothing to spoil in %s", data)
			}

			spoiled := strings.Replace(string(data), spoil[0], spoil[1], 1)
			desk.write(t, "signin.json", []byte(spoiled))

			_, key, err := desk.state.Load(t.Context())
			if key.Reveal() != nil || !errors.Is(err, identity.ErrBrokenSignIn) ||
				errors.Is(err, identity.ErrNotSignedIn) ||
				!strings.Contains(err.Error(), desk.path("signin.json")) ||
				!strings.Contains(err.Error(), "sign in again") {
				t.Error(err)
			}
		})
	}
}

// A sign-in that can't be read isn't a missing one.
func TestLoadUnreadableFile(t *testing.T) {
	t.Parallel()

	desk := newComputer(t)
	must(t, os.MkdirAll(desk.path("signin.json"), 0o700))

	_, _, err := desk.state.Load(t.Context())
	if err == nil || errors.Is(err, identity.ErrNotSignedIn) {
		t.Error(err)
	}
}

// Each failure of the store has its code, and no other place or key takes over.
func TestLoadStoreFails(t *testing.T) {
	t.Parallel()

	codes := []error{
		identity.ErrKeychainLocked, identity.ErrKeychainDenied, identity.ErrNoLocalKeyStore,
		identity.ErrKeyUnreadable,
	}

	for _, failure := range []struct{ call, want, cause error }{
		{call: nil, want: identity.ErrKeychainLocked, cause: secret.ErrLocked},
		{call: nil, want: identity.ErrKeychainDenied, cause: secret.ErrDenied},
		{call: nil, want: identity.ErrNoLocalKeyStore, cause: secret.ErrNoStore},
		{call: nil, want: nil, cause: secret.ErrUnavailable},
	} {
		desk := newComputer(t)
		desk.save(t, false)
		desk.store.fails["get"] = failure.cause

		_, _, err := desk.state.Load(t.Context())
		if !errors.Is(err, failure.cause) || !strings.Contains(err.Error(), item) {
			t.Fatal(err)
		}

		for _, code := range codes {
			if errors.Is(err, code) != errors.Is(failure.want, code) {
				t.Errorf("%v: the wrong code: %v", failure.cause, err)
			}
		}
	}
}

// Nothing opens a store whose windows stay on.
func TestLoadWindowsStayOn(t *testing.T) {
	t.Parallel()

	desk := newComputer(t)
	desk.save(t, false)
	desk.store.fails["forbid"] = secret.ErrUnavailable

	_, _, err := desk.state.Load(t.Context())
	if !errors.Is(err, secret.ErrUnavailable) ||
		!slices.Equal(desk.store.called(), []string{"forbid"}) {
		t.Errorf("%v, calls %v", err, desk.store.called())
	}
}

// mode returns the mode of a file.
func mode(t *testing.T, path string) os.FileMode {
	t.Helper()

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)

		return 0 // For the nil analyzer.
	}

	return info.Mode()
}

// A key file that doesn't parse, or that others can read, is key-unreadable and stays.
func TestLoadKeyUnreadable(t *testing.T) {
	t.Parallel()

	broken := newComputer(t)
	broken.save(t, true)
	broken.write(t, "af.key", []byte("made-up broken key"))

	open := newComputer(t)
	open.save(t, true)

	must(t, os.Chmod(open.path("af.key"), mode(t, open.path("af.key"))|0o044))

	computers := []computer{broken}
	// Windows has no such mode: there, the access list says who can read the file.
	if mode(t, open.path("af.key"))&0o044 != 0 {
		computers = append(computers, open)
	}

	for _, desk := range computers {
		_, _, err := desk.state.Load(t.Context())
		if !errors.Is(err, identity.ErrKeyUnreadable) ||
			!strings.Contains(err.Error(), desk.path("af.key")) {
			t.Error(err)
		}
	}
}

// Inside a workload, nothing looks at the folder or the store.
func TestLoadInWorkload(t *testing.T) {
	t.Parallel()

	desk := newComputer(t)
	desk.save(t, false)
	desk.state.Inside(t.TempDir())

	_, _, err := desk.state.Load(t.Context())
	if !errors.Is(err, identity.ErrInWorkload) || len(desk.store.called()) != 0 {
		t.Errorf("%v, calls %v", err, desk.store.called())
	}
}

func TestInspectWithoutReadingKey(t *testing.T) {
	t.Parallel()

	for name, inFile := range map[string]bool{"file": true, "store": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			desk := newComputer(t)
			want, _ := desk.save(t, inFile)
			desk.store.fails["get"] = secret.ErrLocked
			location := "system store item " + item

			if inFile {
				location = desk.path("af.key")
				must(t, os.Remove(location))
			}

			got, place, err := desk.state.Inspect()
			must(t, err)

			if !reflect.DeepEqual(got, want) || place != location || len(desk.store.called()) != 0 {
				t.Errorf("inspect returned %s and called the store %v", place, desk.store.called())
			}

			desk.state.Inside(t.TempDir())

			_, _, err = desk.state.Inspect()
			if !errors.Is(err, identity.ErrInWorkload) {
				t.Errorf("inspect inside a workload: %v", err)
			}
		})
	}
}
