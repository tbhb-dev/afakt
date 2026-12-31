// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package hydrate_test

import (
	"bufio"
	"bytes"
	"encoding/pem"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/hydrate"
)

const (
	// fullDisk makes this test binary stand in for a Git whose disk is full.
	fullDisk = "HYDRATE_TEST_FULL_DISK"
	// hook is the name under which this test binary stands in for a program that
	// Git starts, and then writes the file ran in its folder.
	hook = "post-checkout"
	ran  = "ran"

	mainBranch  = "main"
	otherBranch = "feature/login"
	newBranch   = "agent/fix"
	tag         = "v1"
	file        = "file.txt"
	// The contents of the file in the repository's commits, and in a changed
	// workspace.
	atTag, onOther, onMain, onNone = "one", "login", "two", "loose"
	changed                        = "changed"
)

func TestMain(m *testing.M) {
	switch {
	case os.Getenv(fullDisk) != "":
		_, _ = fmt.Fprintln(os.Stderr, "fatal: write error: No space left on device")

		os.Exit(128)
	case filepath.Base(os.Args[0]) == hook:
		if os.WriteFile(ran, nil, 0o600) != nil {
			os.Exit(1)
		}

		os.Exit(0)
	}

	os.Exit(m.Run())
}

// server is a repository that the test serves itself, on loopback with TLS.
type server struct {
	*httptest.Server

	bare string
	ca   string // The server's certificate, in PEM.
	// The commits of the repository: the one of the tag v1, the newest of main,
	// that of the other branch, and one that no branch or tag has.
	tagged, newest, other, loose string
}

func (s *server) url(name string) string { return s.URL + "/" + name }

func (s *server) repository() string { return s.url("widgets.git") }

// run runs Git in dir, away from the settings of this computer.
func run(t *testing.T, dir string, args ...string) string {
	t.Helper()

	command := exec.CommandContext(t.Context(), "git")
	command.Args = append(command.Args, args...)
	command.Dir = dir
	command.Env = []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(),
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@example.test",
		"GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@example.test",
	}

	out, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
	}

	return strings.TrimSpace(string(out))
}

func commit(t *testing.T, work, content string) string {
	t.Helper()

	err := os.WriteFile(filepath.Join(work, file), []byte(content), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	run(t, work, "add", "--all")
	run(t, work, "commit", "--quiet", "--message="+content)

	return run(t, work, "rev-parse", "HEAD")
}

// seed makes the bare repository that the server serves.
func seed(t *testing.T, root string, made *server) {
	t.Helper()

	work := t.TempDir()
	made.bare = filepath.Join(root, "widgets.git")

	run(t, root, "init", "--quiet", "--bare", "--initial-branch="+mainBranch, made.bare)
	run(t, work, "init", "--quiet", "--initial-branch="+mainBranch)

	made.tagged = commit(t, work, atTag)
	run(t, work, "tag", "--annotate", "--message=first", tag)
	run(t, work, "checkout", "--quiet", "-b", otherBranch)
	made.other = commit(t, work, onOther)
	run(t, work, "checkout", "--quiet", mainBranch)
	made.newest = commit(t, work, onMain)
	run(t, work, "checkout", "--quiet", "--detach")
	made.loose = commit(t, work, onNone)

	run(t, work, "push", "--quiet", made.bare, mainBranch, otherBranch, tag, "HEAD:refs/heads/gone")
	run(t, made.bare, "update-ref", "-d", "refs/heads/gone")
}

// backend answers one request with Git's own HTTP backend, which is a CGI
// program.
func backend(root string, writer http.ResponseWriter, request *http.Request) error {
	command := exec.CommandContext(request.Context(), "git")
	command.Args = append(command.Args, "http-backend")
	command.Stdin = request.Body
	command.Env = []string{
		"PATH=" + os.Getenv("PATH"), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_PROJECT_ROOT=" + root, "GIT_HTTP_EXPORT_ALL=1",
		"REQUEST_METHOD=" + request.Method, "PATH_INFO=" + request.URL.Path,
		"QUERY_STRING=" + request.URL.RawQuery,
		"CONTENT_TYPE=" + request.Header.Get("Content-Type"),
		"HTTP_CONTENT_ENCODING=" + request.Header.Get("Content-Encoding"),
		"GIT_PROTOCOL=" + request.Header.Get("Git-Protocol"),
	}

	out, err := command.Output()
	if err != nil {
		return fmt.Errorf("run the backend: %w", err)
	}

	err = relay(writer, out)
	if err != nil {
		return fmt.Errorf("pass on the backend's answer: %w", err)
	}

	return nil
}

// relay sends the answer of a CGI program.
func relay(writer http.ResponseWriter, out []byte) error {
	answer := bufio.NewReader(bytes.NewReader(out))

	header, err := textproto.NewReader(answer).ReadMIMEHeader()
	if err != nil {
		return fmt.Errorf("read its headers: %w", err)
	}

	status := http.StatusOK
	if given, _, _ := strings.Cut(header.Get("Status"), " "); given != "" {
		status, err = strconv.Atoi(given)
		if err != nil {
			return fmt.Errorf("read its status: %w", err)
		}
	}

	maps.Copy(writer.Header(), http.Header(header))
	writer.Header().Del("Status")
	writer.WriteHeader(status)

	_, err = answer.WriteTo(writer)
	if err != nil {
		return fmt.Errorf("send its body: %w", err)
	}

	return nil
}

// serve serves the repositories of a folder over Git's smart HTTP. Under
// /private/, it asks for a password.
func serve(t *testing.T) *server {
	t.Helper()

	root := t.TempDir()
	made := new(server)

	seed(t, root, made)

	made.Server = httptest.NewTLSServer(http.HandlerFunc(
		func(writer http.ResponseWriter, request *http.Request) {
			if strings.HasPrefix(request.URL.Path, "/private/") {
				writer.Header().Set("WWW-Authenticate", `Basic realm="private"`)
				writer.WriteHeader(http.StatusUnauthorized)

				return
			}

			// A client that hangs up isn't a failure of the test.
			_ = backend(root, writer, request)
		},
	))
	t.Cleanup(made.Close)

	made.ca = filepath.Join(t.TempDir(), "ca.pem")

	certificate := pem.EncodeToMemory(&pem.Block{
		Type: "CERTIFICATE", Headers: nil, Bytes: made.Certificate().Raw,
	})

	err := os.WriteFile(made.ca, certificate, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	return made
}

// disk is the workspace of one workload, with the place of its mark.
func disk(t *testing.T, env ...string) hydrate.Config {
	t.Helper()

	folder := t.TempDir()
	workspace := filepath.Join(folder, "workspace")

	err := os.Mkdir(workspace, 0o700)
	if err != nil {
		t.Fatal(err)
	}

	return hydrate.Config{
		Workspace: workspace, Mark: filepath.Join(folder, "hydrated.json"), Git: "",
		Env: env, Flush: nil,
	}
}

func request(git *workloads.JobGit) hydrate.Request {
	return hydrate.Request{UID: os.Getuid(), GID: os.Getgid(), Git: git}
}

func read(t *testing.T, config hydrate.Config, name string) string {
	t.Helper()

	data, err := os.ReadFile(filepath.Clean(filepath.Join(config.Workspace, name)))
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}

func write(t *testing.T, config hydrate.Config, name, content string) {
	t.Helper()

	err := os.WriteFile(filepath.Join(config.Workspace, name), []byte(content), 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

// started is a request with a ref and a branch, and what the workspace then
// has: its commit, its branch and its file.
type started struct {
	ref, branch string
	create      bool

	commit, on, content string
}

func starts(t *testing.T, served *server, rows map[string]started) {
	t.Helper()

	for name, row := range rows {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			config := disk(t, "GIT_SSL_CAINFO="+served.ca)

			status, err := hydrate.Run(t.Context(), config, request(&workloads.JobGit{
				Repository: served.repository(), Ref: row.ref, Branch: row.branch,
				CreateBranch: row.create,
			}))
			if err != nil {
				t.Fatal(err)
			}

			has(t, config, status, row)
		})
	}
}

// has checks what a hydrated workspace has.
func has(t *testing.T, config hydrate.Config, status workloads.WorkspaceStatus, row started) {
	t.Helper()

	want := workloads.WorkspaceStatus{Commit: row.commit, Branch: row.on}
	if status != want {
		t.Errorf("status = %+v, want %+v", status, want)
	}

	if got := read(t, config, file); got != row.content {
		t.Errorf("file = %q, want %q", got, row.content)
	}

	if head := run(t, config.Workspace, "rev-parse", "HEAD"); head != row.commit {
		t.Errorf("HEAD = %s, want %s", head, row.commit)
	}

	if left := run(t, config.Workspace, "status", "--porcelain"); left != "" {
		t.Errorf("the files aren't those of the commit: %s", left)
	}
}

// Without a branch, the workspace has ref itself.
func TestRef(t *testing.T) {
	t.Parallel()

	served := serve(t)

	starts(t, served, map[string]started{
		"the default branch": {"", "", false, served.newest, mainBranch, onMain},
		"ref is a branch":    {otherBranch, "", false, served.other, otherBranch, onOther},
		"ref is a tag":       {tag, "", false, served.tagged, "", atTag},
		"ref is a commit":    {served.tagged, "", false, served.tagged, "", atTag},
		"ref is a commit in capitals": {
			strings.ToUpper(served.tagged), "", false, served.tagged, "", atTag,
		},
		"ref is a commit on no branch": {served.loose, "", false, served.loose, "", onNone},
	})
}

// A branch that the repository has wins, and a new one starts at ref.
func TestBranch(t *testing.T) {
	t.Parallel()

	served := serve(t)

	starts(t, served, map[string]started{
		"a branch that's there, whatever ref says": {
			"no-such-ref", otherBranch, false, served.other, otherBranch, onOther,
		},
		"a branch that's there, with createBranch": {
			tag, otherBranch, true, served.other, otherBranch, onOther,
		},
		"the default branch by name": {tag, mainBranch, false, served.newest, mainBranch, onMain},
		"a new branch at ref":        {tag, newBranch, true, served.tagged, newBranch, atTag},
		"a new branch at a branch": {
			otherBranch, newBranch, true, served.other, newBranch, onOther,
		},
		"a new branch at a commit": {
			served.tagged, newBranch, true, served.tagged, newBranch, atTag,
		},
		"a new branch at the default branch": {
			"", newBranch, true, served.newest, newBranch, onMain,
		},
	})
}

// refusal checks that a hydration failed with a reason, and left no mark.
func refusal(t *testing.T, config hydrate.Config, git workloads.JobGit, want string) {
	t.Helper()

	_, err := hydrate.Run(t.Context(), config, request(&git))

	refused, found := errors.AsType[*workloads.GuestError](err)
	if !found || refused.Reason != want {
		t.Fatalf("Run = %v, want the reason %s", err, want)
	}

	_, err = os.Stat(config.Mark)
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a failed hydration marked the workspace: %v", err)
	}
}

// refusedRow is a request that fails, and the reason.
type refusedRow struct {
	repository, ref, branch string
	create                  bool
	want                    string
}

func refusals(t *testing.T, rows map[string]refusedRow, env ...string) {
	t.Helper()

	for name, row := range rows {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			refusal(t, disk(t, env...), workloads.JobGit{
				Repository: row.repository, Ref: row.ref, Branch: row.branch,
				CreateBranch: row.create,
			}, row.want)
		})
	}
}

// Each error of the repository, with its reason.
func TestRefusals(t *testing.T) {
	t.Parallel()

	served := serve(t)
	closed := httptest.NewTLSServer(http.NotFoundHandler())
	closed.Close()

	noCommit := strings.Repeat("0123456789", 4)

	refusals(t, map[string]refusedRow{
		"no such repository": {
			served.url("gadgets.git"), "", "", false, hydrate.RepositoryRefused,
		},
		"a repository that asks for a password": {
			served.url("private/widgets.git"), "", "", false, hydrate.RepositoryRefused,
		},
		"nothing that listens": {
			closed.URL + "/widgets.git", "", "", false, hydrate.RepositoryRefused,
		},
		"no such ref": {served.repository(), "v2", "", false, hydrate.RefNotFound},
		"no such ref for a new branch": {
			served.repository(), "v2", newBranch, true, hydrate.RefNotFound,
		},
		"no such branch": {served.repository(), tag, newBranch, false, hydrate.BranchNotFound},
		"no such commit": {served.repository(), noCommit, "", false, hydrate.CommitNotFound},
	}, "GIT_SSL_CAINFO="+served.ca)
}

// Git takes only HTTPS, and only a certificate that it trusts.
func TestRefusesConnections(t *testing.T) {
	t.Parallel()

	served := serve(t)

	refusals(t, map[string]refusedRow{
		"a certificate that nobody trusts": {
			served.repository(), "", "", false, hydrate.RepositoryRefused,
		},
		"a protocol other than HTTPS": {
			"file://" + served.bare, "", "", false, hydrate.RepositoryRefused,
		},
	})
}

// A stand-in for Git says that the disk is full.
func TestFullDisk(t *testing.T) {
	t.Parallel()

	config := disk(t, fullDisk+"=1")
	config.Git = os.Args[0]

	refusal(t, config, workloads.JobGit{
		Repository: "https://example.test/widgets.git", Ref: "", Branch: "", CreateBranch: false,
	}, hydrate.WorkspaceFull)
}

func TestEmptyRepository(t *testing.T) {
	t.Parallel()

	served := serve(t)
	run(t, filepath.Dir(served.bare), "init", "--quiet", "--bare", "empty.git")

	refusal(t, disk(t, "GIT_SSL_CAINFO="+served.ca),
		workloads.JobGit{
			Repository: served.url("empty.git"), Ref: "", Branch: "", CreateBranch: false,
		},
		hydrate.RefNotFound)
}

// Safety: a later instance keeps what an earlier one left, and asks the repository
// for nothing.
func TestSecondInstanceKeepsFiles(t *testing.T) {
	t.Parallel()

	served := serve(t)
	config := disk(t, "GIT_SSL_CAINFO="+served.ca)
	git := &workloads.JobGit{
		Repository: served.repository(), Ref: "", Branch: "", CreateBranch: false,
	}

	first, err := hydrate.Run(t.Context(), config, request(git))
	if err != nil {
		t.Fatal(err)
	}

	write(t, config, file, changed)
	write(t, config, "new.txt", "new")
	served.Close()

	second, err := hydrate.Run(t.Context(), config, request(git))
	if err != nil || second != first {
		t.Fatalf("second = %+v, %v, want %+v", second, err, first)
	}

	if read(t, config, file) != changed || read(t, config, "new.txt") != "new" {
		t.Error("the second instance didn't keep the files")
	}
}

// A try that stopped in the middle left files and no mark, and the next one
// starts over.
func TestStartsOverWithoutMark(t *testing.T) {
	t.Parallel()

	served := serve(t)
	config := disk(t, "GIT_SSL_CAINFO="+served.ca)
	git := workloads.JobGit{
		Repository: served.repository(), Ref: "v2", Branch: "", CreateBranch: false,
	}

	refusal(t, config, git, hydrate.RefNotFound) // It leaves a whole clone.
	write(t, config, "left.txt", "left")

	outside := filepath.Join(t.TempDir(), "kept.txt")

	err := errors.Join(
		os.WriteFile(outside, []byte("kept"), 0o600),
		os.Symlink(filepath.Dir(outside), filepath.Join(config.Workspace, "link")),
	)
	if err != nil {
		t.Fatal(err)
	}

	git.Ref = tag

	status, err := hydrate.Run(t.Context(), config, request(&git))
	if err != nil || status.Commit != served.tagged {
		t.Fatalf("Run = %+v, %v", status, err)
	}

	_, err = os.Stat(filepath.Join(config.Workspace, "left.txt"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a file of the earlier try is still there: %v", err)
	}

	_, err = os.Stat(outside)
	if err != nil {
		t.Errorf("emptying followed a link out of the workspace: %v", err)
	}
}

func TestEmptyStart(t *testing.T) {
	t.Parallel()

	config := disk(t)
	write(t, config, "left.txt", "left")

	status, err := hydrate.Run(t.Context(), config, request(nil))

	var none workloads.WorkspaceStatus
	if err != nil || status != none {
		t.Fatalf("Run = %+v, %v", status, err)
	}

	entries, err := os.ReadDir(config.Workspace)
	if err != nil || len(entries) != 0 {
		t.Fatalf("the workspace has %v, %v", entries, err)
	}

	write(t, config, "work.txt", "work")

	_, err = hydrate.Run(t.Context(), config, request(nil))
	if err != nil || read(t, config, "work.txt") != "work" {
		t.Errorf("a later instance didn't keep the file: %v", err)
	}
}

// Safety: a mark that can't be read never empties a workspace.
func TestDamagedMarkKeepsFiles(t *testing.T) {
	t.Parallel()

	config := disk(t)
	write(t, config, "work.txt", "work")

	err := os.WriteFile(config.Mark, []byte("{"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	_, err = hydrate.Run(t.Context(), config, request(nil))
	if err == nil || read(t, config, "work.txt") != "work" {
		t.Errorf("Run = %v", err)
	}
}

// Safety: a clone and its checkout start no hook, and no program that a setting
// names as the file system's monitor. The template gives the clone a hook, as
// somebody's settings or an image could.
func TestNoHooksOrMonitor(t *testing.T) {
	t.Parallel()

	served := serve(t)
	folder := t.TempDir()
	hooks := filepath.Join(folder, "template", "hooks")
	program := filepath.Join(hooks, hook)

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	err = errors.Join(os.MkdirAll(hooks, 0o700), os.Symlink(self, program))
	if err != nil {
		t.Fatal(err)
	}

	config := disk(t,
		"GIT_SSL_CAINFO="+served.ca,
		"GIT_TEMPLATE_DIR="+filepath.Join(folder, "template"),
		"GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_KEY_0=core.fsmonitor", "GIT_CONFIG_VALUE_0="+program,
	)

	_, err = hydrate.Run(t.Context(), config, request(&workloads.JobGit{
		Repository: served.repository(), Ref: "", Branch: newBranch, CreateBranch: true,
	}))
	if err != nil {
		t.Fatal(err)
	}

	// Without this, a clone that took no hook would pass for one that ran none.
	_, err = os.Lstat(filepath.Join(config.Workspace, ".git", "hooks", hook))
	if err != nil {
		t.Fatalf("the clone has no hook: %v", err)
	}

	// A hook and the monitor start in the workspace.
	_, err = os.Stat(filepath.Join(config.Workspace, ran))
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a program ran during the clone: %v", err)
	}

	if origin := run(
		t,
		config.Workspace,
		"config",
		"remote.origin.url",
	); origin != served.repository() {
		t.Errorf("origin = %s", origin)
	}
}
