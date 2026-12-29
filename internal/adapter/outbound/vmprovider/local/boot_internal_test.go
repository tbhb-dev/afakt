// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package local

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/folders"
	"go.tbhb.dev/afakt/internal/support/faults"
)

var errPull = errors.New("the test pulls no image")

// newBoot returns a boot whose folders are in folders of the test. The folder for the
// assets is open to others.
func newBoot(t *testing.T) *boot {
	t.Helper()

	err := Unavailable()
	if err != nil {
		t.Skip(err)
	}

	var made boot

	made.provider.Assets, made.provider.Cache = t.TempDir(), t.TempDir()
	made.provider.State = filepath.Join(made.provider.Assets, "local")
	made.provider.Sockets = "/" + strings.Repeat("a", 69) // The longest that fits.

	//nolint:gosec // The folders start open to others.
	err = errors.Join(os.Chmod(made.provider.Assets, 0o755), os.Chmod(made.provider.Cache, 0o755))
	if err != nil {
		t.Fatal(err)
	}

	return &made
}

// A folder for logs is only there if the operator has no assets folder of their own.
func TestStorage(t *testing.T) {
	t.Parallel()

	for _, logs := range []string{"", t.TempDir()} {
		made := newBoot(t)
		made.provider.Logs = logs

		disk, err := made.storage()
		if err != nil || disk.Folder != made.provider.State ||
			disk.Template != filepath.Join(made.provider.Assets, "workspace.ext4") {
			t.Fatal(disk, err)
		}

		_, err = os.Stat(disk.Template)
		if err != nil {
			t.Error(err)
		}

		for _, folder := range []string{
			made.provider.Assets, made.provider.State, made.provider.Cache, logs,
		} {
			info, err := os.Stat(folder)
			if folder != "" && (err != nil || info.Mode().Perm() != 0o700) {
				t.Errorf("%s: %v, %v", folder, info, err)
			}
		}
	}
}

// A socket folder that's too deep is refused before anything gets made.
func TestStorageRefuses(t *testing.T) {
	t.Parallel()

	deep := newBoot(t)
	deep.provider.Sockets += "a"

	_, err := deep.storage()
	_, made := os.Stat(deep.provider.State)

	if !errors.Is(err, os.ErrInvalid) || !errors.Is(made, os.ErrNotExist) {
		t.Errorf("a deep folder: %v, %v", err, made)
	}
}

// A folder that can't be closed to others, or a workspace disk that's damaged, stops
// the start. TestStorage is the same start without either.
func TestStorageFails(t *testing.T) {
	t.Parallel()

	open, damaged := newBoot(t), newBoot(t)
	open.provider.Cache = filepath.Join(open.provider.Cache, "file")
	disk := filepath.Join(damaged.provider.Assets, "workspace.ext4")

	err := errors.Join(
		os.WriteFile(open.provider.Cache, nil, 0o600),
		os.WriteFile(disk, []byte("data"), 0o600),
	)
	if err != nil {
		t.Fatal(err)
	}

	for want, made := range map[string]*boot{
		open.provider.Cache: open, disk + " is damaged": damaged,
	} {
		got, err := made.storage()
		if err == nil || !strings.Contains(err.Error(), want) || got.Folder != "" {
			t.Errorf("without %q: %+v, %v", want, got, err)
		}
	}

	// No disk is made in assets that stayed open.
	_, err = os.Stat(filepath.Join(open.provider.Assets, "workspace.ext4"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a disk beside an open folder: %v", err)
	}
}

func TestResolve(t *testing.T) {
	t.Parallel()

	const digest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

	made := newBoot(t)
	check := func(image, want string) {
		t.Helper()

		got, err := made.Resolve(t.Context(), image)
		if err != nil || got != want {
			t.Errorf("%q gives %q, want %q: %v", image, got, want, err)
		}
	}

	check("", "alpine")

	file := filepath.Join(made.provider.Assets, "digest")

	err := os.WriteFile(file, []byte(digest+"\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	check("", "alpine@"+digest)
	check(workload.PrivateImage+"@"+digest, workload.PrivateImage+"@"+digest)

	_, err = made.Resolve(t.Context(), "user:hunter2@example.invalid/repo:tag")
	if !errors.Is(err, os.ErrInvalid) || strings.Contains(err.Error(), "hunter2") {
		t.Errorf("a password in an image: %v", err)
	}

	err = errors.Join(os.Remove(file), os.Mkdir(file, 0o700))
	if err != nil {
		t.Fatal(err)
	}

	_, err = made.Resolve(t.Context(), "")
	if err == nil {
		t.Error("an unreadable digest counts as none")
	}
}

// Without a workload there's nothing to attend to, and not even a typed nil.
func TestNotStarted(t *testing.T) {
	t.Parallel()

	var start app.Start

	start.Spec.Egress = workload.EgressOpen // The provider refuses it at once.
	made := newBoot(t)

	guest, launched := made.Launch(t.Context(), start)
	attached, ran := made.Run(t.Context(), start)

	if !errors.Is(launched, workload.ErrUnsupported) || !errors.Is(ran, workload.ErrUnsupported) {
		t.Errorf("open egress: %v, %v", launched, ran)
	}

	if guest != nil || attached != nil {
		t.Errorf("got the guest %v and the process %v", guest, attached)
	}
}

// Each start reads the folders once, and gets all that the host has for it.
func TestOpen(t *testing.T) {
	t.Parallel()

	var (
		here  Host
		paths folders.Folders
		reads int
		want  vmprovider.Provider
	)

	paths.Assets, paths.State, paths.Logs = "/assets", "/state", "/logs"
	paths.Cache, paths.Runtime, paths.Link = "/cache", "/sockets", "/link.sock"
	here.Folders = func(context.Context) (folders.Folders, error) {
		reads++

		return paths, nil
	}
	here.Progress = func() io.Writer { return io.Discard }
	here.Telemetry = new(faults.Telemetry)
	here.PullImage = func(context.Context, string) (string, error) { return "", errPull }

	want.Assets, want.State, want.Logs = "/assets", "/state", "/logs"
	want.Cache, want.Sockets, want.Link = "/cache", "/sockets", "/link.sock"
	want.Progress, want.Telemetry = io.Discard, here.Telemetry

	opened, link, err := here.Open(t.Context())
	got, passed := opened.(*boot)

	if passed {
		_, pull := got.provider.PullImage(t.Context(), "latest")
		passed = errors.Is(pull, errPull)
		got.provider.PullImage = nil // DeepEqual never finds two functions equal.
	}

	if err != nil || !passed || link != paths.Link || reads != 1 ||
		!reflect.DeepEqual(got.provider, want) {
		t.Errorf("read %d times, and got %+v with %q, want %+v: %v", reads, opened, link, want, err)
	}

	here.Folders = func(context.Context) (folders.Folders, error) { return paths, os.ErrInvalid }

	opened, link, err = here.Open(t.Context())
	if opened != nil || link != "" || !errors.Is(err, os.ErrInvalid) {
		t.Errorf("without folders: %v, %q, %v", opened, link, err)
	}
}
