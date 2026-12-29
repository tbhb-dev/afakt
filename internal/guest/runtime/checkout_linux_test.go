// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime //nolint:testpackage // Uses the made-up containerd's types.

import (
	"bytes"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/containerd/containerd/v2/pkg/oci"
	"github.com/opencontainers/runtime-spec/specs-go"
)

func TestCheckout(t *testing.T) {
	t.Parallel()

	for _, format := range []string{"sha1", "sha256"} {
		t.Run(format, func(t *testing.T) {
			t.Parallel()

			repo, got := source(t, format), make(chan taken, 1)
			subject, daemon := fresh(t, command)
			subject.Serve = feeds(repo.bundle, sentEnd, got)

			result, reason, text := checked(t, subject, repo.params())
			task := <-got

			if reason != "" || result.Commit != repo.commit || value(task.code) != 0 ||
				task.code == nil || task.output != "" {
				t.Fatal(reason, text, result, task)
			}

			sameFiles(t, subject.Workspace, repo.commit)

			if left := leftovers(t, subject, daemon); left != "" {
				t.Error(left)
			}

			_, started := call(t, subject.ContainerStart, `{"name":"main"}`)
			if started != worked {
				t.Error("start:", started)
			}

			_, made := daemon.containers()
			if !slices.Equal(made, []string{copyContainer, verifyContainer}) {
				t.Error(made)
			}

			sameRules(t, daemon)
		})
	}
}

// sameFiles looks at the workspace of a checkout of source.
func sameFiles(t *testing.T, workspace, commit string) {
	t.Helper()

	file, err := os.ReadFile(workspace + "/file")           //nolint:gosec // The test's folder.
	inner, more := os.ReadFile(workspace + "/folder/inner") //nolint:gosec // The test's folder.
	link, other := os.Readlink(workspace + "/link")
	run, last := os.Stat(workspace + "/run")

	err = errors.Join(err, more, other, last)
	if err != nil || run == nil || string(file) != "text\n" || string(inner) != "inner\n" ||
		link != "file" || run.Mode()&0o100 == 0 {
		t.Fatal(err, string(file), string(inner), link)
	}

	if head := git(t, workspace, "rev-parse", "HEAD"); head != commit {
		t.Error("HEAD is", head)
	}

	if status := git(t, workspace, "status", "--porcelain"); status != "" {
		t.Error("status:", status)
	}
}

// sameRules checks that each script of the checkout runs as a command of exec
// does: the run user, without capabilities, with the container's Landlock rules
// for commands and the memory limit, and with process IDs of its own.
func sameRules(t *testing.T, daemon *stepper) {
	t.Helper()

	daemon.mu.Lock()
	defer daemon.mu.Unlock()

	for name, spec := range daemon.specs {
		process := spec.Process
		env := process.Env
		home := slices.Contains(env, "HOME=/image") || slices.Contains(env, "HOME=/home/run")

		if !unprivileged(spec) || !slices.Contains(env, "A=spec") || !home ||
			strings.Contains(process.Args[1], `"landlock"`) { // command has "none" for exec
			t.Error(name, process.User, process.Capabilities, process.Args, env)
		}
	}
}

// unprivileged reports whether process 1 of spec is the run user's, without
// capabilities, with the memory limit and process IDs of its own.
func unprivileged(spec *oci.Spec) bool {
	process := spec.Process
	own := func(n specs.LinuxNamespace) bool { return n.Type == specs.PIDNamespace }

	return process.User.UID == 1000 && process.User.GID == 1000 && process.NoNewPrivileges &&
		len(process.Capabilities.Bounding)+len(process.Capabilities.Effective) == 0 &&
		slices.ContainsFunc(spec.Linux.Namespaces, own) && spec.Linux.Resources.Memory != nil
}

func TestCheckoutRulesOfExec(t *testing.T) {
	t.Parallel()

	repo := source(t, "sha1")
	create := strings.Replace(
		command,
		`"exec":{"landlock":"none"}`,
		`"exec":{"landlock":"wide"}`,
		1,
	)
	subject, daemon := fresh(t, create)
	subject.Serve = feeds(repo.bundle, sentEnd, nil)

	_, reason, text := checked(t, subject, repo.params())

	daemon.mu.Lock()
	defer daemon.mu.Unlock()

	for name, spec := range daemon.specs {
		if !strings.Contains(spec.Process.Args[1], `"rules":"wide"`) {
			t.Error(name, spec.Process.Args)
		}
	}

	if reason != "" || len(daemon.specs) != 2 {
		t.Error(reason, text)
	}
}

// A commit can have line ends that its attributes would change.
func TestCheckoutLineEnds(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	git(t, folder, "init", "-q", "--template=", ".")

	err := errors.Join(
		os.WriteFile(folder+"/crlf.txt", []byte("a\r\nb\r\n"), 0o600),
		os.WriteFile(folder+"/dos.bat", []byte("a\n"), 0o600),
	)
	if err != nil {
		t.Fatal(err)
	}

	git(t, folder, "add", "-A")
	// The attributes come after the files, so that the commit keeps their bytes.
	err = os.WriteFile(folder+"/.gitattributes", []byte("*.txt text eol=lf\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	git(t, folder, "add", ".gitattributes")
	git(t, folder, "commit", "-qm", "a")
	git(t, folder, "update-ref", "refs/heads/copy", "HEAD")

	out := filepath.Join(t.TempDir(), "bundle")
	git(t, folder, "bundle", "create", "-q", out, "refs/heads/copy")
	data, err := os.ReadFile(out) //nolint:gosec // Made just now.
	repo := repository{"sha1", git(t, folder, "rev-parse", "HEAD"), data}

	subject, _ := fresh(t, command)
	subject.Serve = feeds(repo.bundle, sentEnd, nil)
	_, reason, text := checked(t, subject, repo.params())
	got, read := os.ReadFile(subject.Workspace + "/crlf.txt")

	if errors.Join(err, read) != nil || reason != "" || string(got) != "a\r\nb\r\n" {
		t.Error(reason, text, string(got), err, read)
	}
}

// failingCheckout is a checkout that fails, and why.
type failingCheckout struct {
	reason string
	// change makes the checkout fail.
	change change
}

// change is what a case does to make its checkout fail.
type change = func(*testing.T, *repository, *stepper) ([]byte, ending)

// badInput changes the bytes of the bundle.
func badInput(edit func([]byte) []byte) change {
	return func(_ *testing.T, repo *repository, _ *stepper) ([]byte, ending) {
		return edit(slices.Clone(repo.bundle)), sentEnd
	}
}

// inFront runs script in front of a container's own.
func inFront(container, script string) change {
	return func(_ *testing.T, repo *repository, daemon *stepper) ([]byte, ending) {
		daemon.before[container] = script

		return repo.bundle, sentEnd
	}
}

// afterCopy runs script once the checkout has worked, before it's verified.
func afterCopy(script string) change {
	return inFront(verifyContainer, `(cd "$1" && `+script+`) || exit 1;`)
}

// cutAfter sends the first bytes of the bundle, and loses the stream.
func cutAfter(part func([]byte) []byte) change {
	return func(_ *testing.T, repo *repository, _ *stepper) ([]byte, ending) {
		return part(repo.bundle), streamLost
	}
}

// badInputs are the checkouts that fail before the result is verified.
func badInputs() map[string]failingCheckout {
	return map[string]failingCheckout{
		"damaged": {"bundle_unusable", badInput(func(data []byte) []byte {
			copy(data[len(data)-60:], bytes.Repeat([]byte{0xff}, 40))

			return data
		})},
		"not a bundle": {"bundle_unusable", badInput(func(data []byte) []byte {
			return bytes.Repeat([]byte{'x'}, len(data))
		})},
		"another commit": {
			"wrong_commit",
			func(_ *testing.T, repo *repository, _ *stepper) ([]byte, ending) {
				repo.commit = strings.Repeat("1", 40)

				return repo.bundle, sentEnd
			},
		},
		"one byte short": {
			tooShort,
			badInput(func(data []byte) []byte { return data[:len(data)-1] }),
		},
		"one byte more": {
			"bundle_too_long",
			badInput(func(data []byte) []byte { return append(data, 0) }),
		},
		"stream ends": {
			tooShort,
			cutAfter(func(data []byte) []byte { return data[:10] }),
		},
		"whole, without an end": {tooShort, cutAfter(func(data []byte) []byte { return data })},
		"no git":                {"no_git", inFront(copyContainer, "PATH=/nowhere;")},
		"no shell":              {"no_shell", inFront(copyContainer, "exit 127;")},
		"other status":          {failedReason, inFront(copyContainer, "exit 5;")},
	}
}

// badResults are the checkouts whose result doesn't match the commit.
func badResults() map[string]failingCheckout {
	return map[string]failingCheckout{
		"other head": {"wrong_commit", afterCopy(
			"git -c user.name=a -c user.email=b@c commit -q --allow-empty -m b",
		)},
		"changed file":  {failedReason, afterCopy("echo more >>file")},
		"missing file":  {failedReason, afterCopy("rm folder/inner")},
		"changed mode":  {failedReason, afterCopy("chmod -x run")},
		"changed link":  {failedReason, afterCopy("ln -sfn folder link")},
		"same size":     {failedReason, afterCopy("printf 'TEXT\\n' >file")},
		"one more file": {failedReason, afterCopy("echo >more")},
		"bundle left":   {failedReason, afterCopy(": >.git/copy.bundle")},
		"ignored file": {
			failedReason,
			afterCopy("mkdir -p .git/info && echo '*' >.git/info/exclude && echo >more"),
		},
		"verify fails": {failedReason, inFront(verifyContainer, "exit 5;")},
	}
}

func TestCheckoutFails(t *testing.T) {
	t.Parallel()

	failures := badInputs()
	maps.Copy(failures, badResults())

	for name, test := range failures {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			repo := source(t, "sha1")
			subject, daemon := fresh(t, command)
			size := len(repo.bundle)
			data, how := test.change(t, &repo, daemon)
			params := repo.params()
			params.Size = size
			subject.Serve = feeds(data, how, nil)

			_, reason, text := checked(t, subject, params)
			_, started := call(t, subject.ContainerStart, `{"name":"main"}`)

			if reason != test.reason || started != startBlocked || text == "" {
				t.Error(reason, text, "start:", started)
			}

			if left := leftovers(t, subject, daemon); left != "" {
				t.Error(left)
			}

			// There's no second try.
			params.Size = size + 1
			if _, again, _ := checked(t, subject, params); again != exists {
				t.Error("again:", again)
			}
		})
	}
}

// A workspace that has a file already is left as it is.
func TestCheckoutNeedsEmptyWorkspace(t *testing.T) {
	t.Parallel()

	repo := source(t, "sha1")
	subject, daemon := fresh(t, command)
	subject.Serve = feeds(repo.bundle, sentEnd, nil) // for a checkout that runs after all
	mine := filepath.Join(subject.Workspace, bundleFile)

	err := errors.Join(
		os.MkdirAll(filepath.Dir(mine), 0o700), os.WriteFile(mine, []byte("mine"), 0o600),
	)
	_, reason, _ := checked(t, subject, repo.params())
	_, started := call(t, subject.ContainerStart, `{"name":"main"}`)
	_, made := daemon.containers()
	left, read := os.ReadFile(mine) //nolint:gosec // The test's folder.

	if errors.Join(err, read) != nil || reason != "workspace_not_empty" ||
		started != startBlocked || string(left) != "mine" || len(made) != 0 {
		t.Error(err, read, reason, started, string(left), made)
	}
}

// The error has the end of what the scripts printed, with its control characters
// escaped, in at most 2 KiB.
func TestCheckoutDiagnostics(t *testing.T) {
	t.Parallel()

	repo := source(t, "sha1")
	subject, daemon := fresh(t, command)
	daemon.before[copyContainer] = `i=0; while [ $i -lt 2000 ]; do echo "line $i" >&2; i=$((i+1)); done;
		printf '\033[31m\001\377the end\n\n' >&2; exit 5;`
	got := make(chan taken, 1)
	subject.Serve = feeds(repo.bundle, sentEnd, got)

	_, reason, text := checked(t, subject, repo.params())
	task := <-got

	if reason != failedReason || len(text) > 2048 || len(text) < 2000 ||
		!strings.HasSuffix(text, `line 1999\n\x1b[31m\x01\xffthe end`) ||
		strings.ContainsAny(text, "\n\x1b\x01") || value(task.code) != 5 ||
		!strings.HasPrefix(task.output, "line 0\n") {
		t.Errorf("%s: %d bytes %q, code %v", reason, len(text), text, task.code)
	}

	if escaped(bytes.Repeat([]byte{0}, 4096)) != strings.Repeat(`\x00`, 512) {
		t.Error("the end of text that only grows")
	}
}

// The guest's copy of the host's script is the host's script.
func TestRepositoryScript(t *testing.T) {
	t.Parallel()

	host, err := os.ReadFile("../../app/workload/repository.sh")
	if err != nil {
		t.Fatal(err)
	}

	if string(host) != repositoryScript {
		t.Error("internal/guest/runtime/repository.sh differs from internal/app/workload's")
	}

	_, err = exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
}
