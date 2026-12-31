// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"testing/iotest"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

var _ error = (*exec.ExitError)(nil) // A linter wants to know that it's a pointer.

// runScript runs argv, a call of the shell, here with stdout, and returns its exit status.
func runScript(t *testing.T, argv []string, stdin io.Reader, stdout io.Writer) int {
	t.Helper()

	var stderr bytes.Buffer

	command := exec.CommandContext(t.Context(), shellPath)
	command.Args = argv
	command.Stdin, command.Stdout, command.Stderr = stdin, stdout, &stderr

	err := command.Run()
	if _, exited := errors.AsType[*exec.ExitError](err); err != nil && !exited {
		t.Fatal(err)
	}

	t.Log(strings.TrimSpace(stderr.String()))

	return command.ProcessState.ExitCode()
}

// needsExactHead skips a test where head takes more of a pipe than it gives out, as
// Apple's does. The image's head doesn't.
func needsExactHead(t *testing.T) {
	t.Helper()

	if runtime.GOOS == "windows" {
		t.Skip("the test runs /bin/sh, which Windows doesn't have")
	}

	var rest strings.Builder

	runScript(
		t,
		[]string{shellPath, "-c", "head -c 3 >/dev/null; cat"},
		strings.NewReader("abcdef"),
		&rest,
	)

	if rest.String() != "def" {
		t.Skipf("this computer's head left %q of the last 3 bytes", rest.String())
	}
}

// Safety: the command gets its input unchanged, and the copy exactly the bundle, whatever
// their sizes and however the reads cut them.
func TestRunInRepositoryInput(t *testing.T) {
	t.Parallel()
	needsExactHead(t)

	folder := t.TempDir()
	size := rapid.OneOf(
		rapid.IntRange(0, 9),
		rapid.IntRange(4090, 4100),
		rapid.IntRange(0, 200_000),
	)

	rapid.Check(t, func(check *rapid.T) {
		data := bytes.Repeat([]byte("b\x00\n"), size.Draw(check, "bundle"))
		prompt := strings.Repeat("p\n", size.Draw(check, "prompt"))
		cut := rapid.SampledFrom([]func(io.Reader) io.Reader{
			iotest.HalfReader, iotest.DataErrReader, func(all io.Reader) io.Reader { return all },
		}).Draw(check, "reads")

		var info workloads.BundleInfo

		info.Size = int64(len(data))

		var input io.Reader // Nil is an empty input.
		if prompt != "" {
			input = strings.NewReader(prompt)
		}

		argv, stdin, err := runInRepository(folder,
			info, bytes.NewReader(data), []string{"cat"}, input)
		if err != nil {
			check.Fatal(err)
		}

		argv[8] = `cat >"$1/bundle"` // In place of the script that needs a real bundle.

		var got bytes.Buffer

		output := &checkout{out: &got, done: false}
		code, err := output.result(runScript(t, argv, cut(stdin), output), nil)
		saved, failed := fs.ReadFile(os.DirFS(folder), "bundle")

		if code != 0 || err != nil || failed != nil || got.String() != prompt ||
			!bytes.Equal(saved, data) {
			check.Fatalf("status %d, %v, %v: %d of %d bytes in the bundle, %d of %d in the prompt",
				code, err, failed, len(saved), len(data), got.Len(), len(prompt))
		}
	})
}

// makeBundle returns a bundle with one file, and the ID of its commit.
func makeBundle(t *testing.T) ([]byte, string) {
	t.Helper()

	var commit strings.Builder

	source := t.TempDir()
	code := runScript(t, []string{shellPath, "-c", `cd "$1"
		export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
		git init -q --object-format=sha1 . && echo text >file && git add file
		git -c user.name=a -c user.email=a@b.c commit -qm a && git update-ref refs/heads/copy HEAD
		git bundle create -q bundle refs/heads/copy && printf %s "$(git rev-parse HEAD)"`, "sh", source},
		nil, &commit)

	data, err := fs.ReadFile(os.DirFS(source), "bundle")
	if code != 0 || err != nil || len(data) == 0 {
		panic(fmt.Sprint(code, err)) // nilaway doesn't see that t.Fatal ends the test
	}

	return data, commit.String()
}

// Safety: the command starts in a whole checkout or not at all, and after a checkout,
// every status is its own.
func TestRunInRepository(t *testing.T) {
	t.Parallel()
	needsExactHead(t)

	data, commit := makeBundle(t)
	damaged, last := bytes.Clone(data), len(data)-1
	damaged[last-30] ^= 1

	const start = "echo started"

	for name, test := range map[string]struct {
		folder  string
		data    []byte
		commit  string
		command string
		code    int
		stdout  string
	}{
		"whole":        {t.TempDir(), data, commit, "cat file -; git status --short", 0, "text\nprompt"},
		"own failure":  {t.TempDir(), data, commit, "exit 125", 125, ""},
		"damaged":      {t.TempDir(), damaged, commit, start, UnknownStatus, ""},
		"too short":    {t.TempDir(), data[:last], commit, start, UnknownStatus, ""},
		"wrong commit": {t.TempDir(), data, strings.Repeat("a", 40), start, UnknownStatus, ""},
		"no folder":    {os.DevNull, data, commit, start, UnknownStatus, ""},
		// It fails at once, with most of the bundle still to come.
		"no bundle": {t.TempDir(), make([]byte, 1<<20), commit, start, UnknownStatus, ""},
	} {
		var info workloads.BundleInfo

		info.Size, info.Commit, info.Format = int64(len(test.data)), test.commit, sha1Format
		prompt := "prompt"

		if name == "too short" {
			prompt = string(data[last:]) // The byte that would make the bundle whole.
		}

		argv, stdin, err := runInRepository(test.folder,
			info, bytes.NewReader(test.data),
			[]string{shellPath, "-c", test.command}, strings.NewReader(prompt))
		if err != nil {
			t.Fatal(err)
		}

		var got strings.Builder

		output := &checkout{out: &got, done: false}

		code, err := output.result(runScript(t, argv, stdin, output), nil)
		if code != test.code || got.String() != test.stdout ||
			errors.Is(err, workloads.ErrNotCheckedOut) != (code == UnknownStatus) {
			t.Errorf("%s: %d, %v, want %d, with %q", name, code, err, test.code, got.String())
		}
	}
}
