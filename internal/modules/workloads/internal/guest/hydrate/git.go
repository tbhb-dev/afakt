// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package hydrate

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

const (
	// stderrKept is how much of the end of Git's error text stays.
	stderrKept = 4 << 10
	// killDelay is how long Git's output may stay open once Git has been killed.
	killDelay = 5 * time.Second
	// branches starts the refs of the repository's branches in a clone.
	branches = "refs/remotes/origin/"
)

// settings keep a clone from starting a program, asking a person, or using
// anything but HTTPS. They count for one command, and none is saved.
func settings() []string {
	return []string{
		"core.hooksPath=/dev/null",
		"core.fsmonitor=false",
		"core.askPass=",
		"credential.helper=",
		"protocol.allow=never",
		"protocol.https.allow=always",
		"gc.auto=0",
		"maintenance.auto=false",
	}
}

// repository is the clone in one workspace, which Git makes as its owner.
type repository struct {
	Config

	uid, gid uint32
}

// failed is a command of Git that didn't work.
type failed struct {
	command string
	stderr  string
	cause   error
}

func (f *failed) Error() string {
	text := strings.TrimSpace(f.stderr)

	return fmt.Sprintf("git %s: %v: %s", f.command, f.cause, text)
}

func (f *failed) Unwrap() error { return f.cause }

// tail keeps the end of what's written to it.
type tail struct{ kept []byte }

func (t *tail) Write(data []byte) (int, error) {
	t.kept = append(t.kept, data...)
	t.kept = t.kept[max(0, len(t.kept)-stderrKept):]

	return len(data), nil
}

// git runs one command in the workspace and returns what it printed, without the
// last newline. A program that the command starts ends with it.
func (r repository) git(ctx context.Context, name string, args ...string) (string, error) {
	var (
		stdout strings.Builder
		stderr tail
	)

	command, err := r.command(ctx, name, args)
	if err == nil {
		command.Stdout, command.Stderr = &stdout, &stderr
		err = command.Run()
	}

	if err != nil {
		return "", &failed{command: name, stderr: string(stderr.kept), cause: err}
	}

	return strings.TrimSuffix(stdout.String(), "\n"), nil
}

// command is one command of Git in the workspace, not yet started.
func (r repository) command(ctx context.Context, name string, args []string) (*exec.Cmd, error) {
	// Each argument goes to Git as it is, without a shell. The values of a
	// request come after "--" or "--end-of-options", or can't start with a hyphen.
	command := exec.CommandContext(ctx, "git")

	if r.Git != "" {
		program, err := exec.LookPath(r.Git)
		if err != nil {
			return nil, fmt.Errorf("find Git: %w", err)
		}

		command.Path, command.Err = program, nil
	}

	for _, setting := range settings() {
		command.Args = append(command.Args, "-c", setting)
	}

	command.Args = append(append(command.Args, name), args...)
	command.Dir = r.Workspace
	command.Env = append([]string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=/nonexistent", // No netrc, and no settings of a person.
		"LC_ALL=C",          // The text says when the disk is full.
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_TERMINAL_PROMPT=0",
		// For the reflog of a user that the guest has no name for.
		"GIT_COMMITTER_NAME=afakt",
		"GIT_COMMITTER_EMAIL=afakt@afakt.internal",
	}, r.Env...)

	command.SysProcAttr = r.process()
	command.Cancel = func() error { return syscall.Kill(-command.Process.Pid, syscall.SIGKILL) }
	command.WaitDelay = killDelay

	return command, nil
}

// process puts Git and what it starts in a group of their own, as the owner of
// the workspace.
func (r repository) process() *syscall.SysProcAttr {
	process := new(syscall.SysProcAttr)
	process.Setpgid = true

	// Only root can become another user. The guest's program is root.
	if os.Geteuid() == 0 {
		owner := new(syscall.Credential)
		owner.Uid, owner.Gid = r.uid, r.gid
		owner.Groups = []uint32{owner.Gid}
		process.Credential = owner
	}

	return process
}

// The reasons that a repository or its disk give for a failed hydration.
const (
	RepositoryRefused = "repository_refused"
	RefNotFound       = "ref_not_found"
	BranchNotFound    = "branch_not_found"
	CommitNotFound    = "commit_not_found"
	WorkspaceFull     = "workspace_full"
)

var (
	errNoRef    = errors.New("the repository has no branch, tag or commit of this name")
	errNoBranch = errors.New("the repository has no branch of this name")
	errNoCommit = errors.New("the repository has no commit of this ID")
)

func refuse(reason string, err error) error {
	kind := workloads.GuestFailedPrecondition
	if reason == WorkspaceFull {
		kind = workloads.GuestResourceExhausted
	}

	return &workloads.GuestError{Kind: kind, Reason: reason, Err: err}
}

// refused is why a command of Git that needs the repository failed. A call that
// has ended gives no reason about the repository.
func refused(ctx context.Context, reason string, err error) error {
	command, ran := errors.AsType[*failed](err)

	switch {
	case ctx.Err() != nil:
		return fmt.Errorf("%w: %w", ctx.Err(), err)
	case ran && strings.Contains(command.stderr, "No space left on device"):
		return refuse(WorkspaceFull, err)
	default:
		return refuse(reason, err)
	}
}

// commit returns the whole ID of the commit that rev names in the clone, or "".
func (r repository) commit(ctx context.Context, rev string) string {
	id, err := r.git(ctx, "rev-parse", "--verify", "--quiet", "--end-of-options", rev+"^{commit}")
	if err != nil {
		return ""
	}

	return id
}

// clone clones into the empty workspace and checks out what the request asks
// for. A branch that the repository has wins over ref.
func clone(
	ctx context.Context, target repository, wanted workloads.JobGit,
) (workloads.WorkspaceStatus, error) {
	var none workloads.WorkspaceStatus

	_, err := target.git(ctx, "clone", "--quiet", "--no-checkout", "--no-recurse-submodules",
		"--", wanted.Repository, ".")
	if err != nil {
		return none, refused(ctx, RepositoryRefused, err)
	}

	checkout, err := target.wanted(ctx, wanted)
	if err != nil {
		return none, err
	}

	_, err = target.git(ctx, "checkout", append([]string{"--quiet", "--force"}, checkout...)...)
	if err != nil {
		return none, refused(ctx, RepositoryRefused, err)
	}

	status := workloads.WorkspaceStatus{Commit: target.commit(ctx, "HEAD"), Branch: ""}
	if status.Commit == "" {
		return none, refused(ctx, RefNotFound, errNoRef)
	}

	// A detached HEAD has no branch, and Git says so by failing.
	head, err := target.git(ctx, "symbolic-ref", "--quiet", "HEAD")
	if err == nil {
		status.Branch = strings.TrimPrefix(head, "refs/heads/")
	}

	return status, nil
}

// wanted returns the arguments of the checkout for a request.
func (r repository) wanted(ctx context.Context, wanted workloads.JobGit) ([]string, error) {
	branch := wanted.Branch
	if branch == "" {
		return r.atRef(ctx, wanted.Ref)
	}

	if r.commit(ctx, branches+branch) != "" {
		return []string{"-B", branch, "--track", branches + branch}, nil
	}

	if !wanted.CreateBranch {
		return nil, refused(ctx, BranchNotFound, errNoBranch)
	}

	start, _, err := r.resolve(ctx, wanted.Ref)
	if err != nil {
		return nil, err
	}

	return []string{"--no-track", "-B", branch, start}, nil
}

// atRef returns the arguments that check ref itself out: a branch on itself, and
// a tag or a commit with a detached HEAD.
func (r repository) atRef(ctx context.Context, ref string) ([]string, error) {
	start, isBranch, err := r.resolve(ctx, ref)

	switch {
	case err != nil:
		return nil, err
	case ref == "":
		return nil, nil // The clone's HEAD is the default branch.
	case isBranch:
		return []string{"-B", ref, "--track", branches + ref}, nil
	default:
		return []string{"--detach", start}, nil
	}
}

// resolve returns the commit that ref names in the repository, and whether ref
// is a branch. An empty ref is the default branch.
func (r repository) resolve(ctx context.Context, ref string) (string, bool, error) {
	if ref == "" {
		head := r.commit(ctx, "HEAD")
		if head == "" {
			return "", false, refused(ctx, RefNotFound, errNoRef)
		}

		return head, false, nil
	}

	if start := r.commit(ctx, branches+ref); start != "" {
		return start, true, nil
	}

	if start := r.commit(ctx, "refs/tags/"+ref); start != "" {
		return start, false, nil
	}

	commitID := strings.ToLower(ref)
	if workloads.CommitFormat(commitID) == "" {
		return "", false, refused(ctx, RefNotFound, errNoRef)
	}

	return commitID, false, r.have(ctx, commitID)
}

// have makes sure that the clone has the commit with this whole ID.
func (r repository) have(ctx context.Context, commitID string) error {
	if r.commit(ctx, commitID) == commitID {
		return nil
	}

	// A commit on no branch or tag doesn't come with a clone.
	_, err := r.git(ctx, "fetch", "--quiet", "--no-tags", "--no-recurse-submodules",
		"origin", commitID)
	if err != nil {
		return refused(ctx, CommitNotFound, err)
	}

	if r.commit(ctx, commitID) != commitID {
		return refused(ctx, CommitNotFound, errNoCommit)
	}

	return nil
}
