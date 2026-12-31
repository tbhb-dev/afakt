// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"
)

// HydrateLimit is the longest that the guest may take to put the files into a
// workspace.
const HydrateLimit = 10 * time.Minute

// JobWorkspace says where the files of the workspace at /workspace come from.
// A job without one starts with an empty workspace.
type JobWorkspace struct {
	Git *JobGit `json:"git,omitempty"`
}

// JobGit is a repository that the guest clones into the empty workspace.
type JobGit struct {
	Repository string `json:"repository"` // With https, and without a user name or password.
	// Ref is a branch, a tag or a whole commit ID. Empty is the default branch.
	Ref string `json:"ref,omitempty"`
	// Branch is the branch to work on. If the repository has it, Ref doesn't count.
	Branch string `json:"branch,omitempty"`
	// CreateBranch creates Branch at Ref if the repository doesn't have it.
	CreateBranch bool `json:"createBranch,omitempty"`
}

// WorkspaceStatus is what a workspace from a repository started with. It's empty
// until a supervisor has said it, and for an empty workspace.
type WorkspaceStatus struct {
	Commit string
	Branch string // Empty with a detached HEAD.
}

// The reasons of an instance that failed because its workspace couldn't get its
// files. No container of such an instance has started.
const (
	RepositoryRefusedReason = "repository-refused"
	RefNotFoundReason       = "ref-not-found"
	BranchNotFoundReason    = "branch-not-found"
	CommitNotFoundReason    = "commit-not-found"
	WorkspaceFullReason     = "workspace-full"
)

// WorkspaceError is why a workspace didn't get its files. Reason is one of the
// reasons above, and becomes the reason of the instance.
type WorkspaceError struct {
	Reason string
	Err    error
}

func (e *WorkspaceError) Error() string { return e.Reason + ": " + e.Err.Error() }

// Unwrap returns the cause.
func (e *WorkspaceError) Unwrap() error { return e.Err }

// FieldError is a value of a new workload that the server refuses. Its texts
// never repeat the value, which can hold a password.
type FieldError struct {
	Field  string // As the API names it, such as workspace.git.repository.
	Detail string
}

func (e *FieldError) Error() string { return e.Field + " " + e.Detail }

// Unwrap says that the workload with this value is invalid.
func (*FieldError) Unwrap() error { return ErrInvalidWorkload }

const (
	maxRepository = 2048
	maxRefName    = 255
)

// CheckWorkspace returns the first value of a new workload's workspace that can't
// work, as a [FieldError], or nil. A nil workspace is an empty one.
func CheckWorkspace(workspace *JobWorkspace) error {
	if workspace == nil {
		return nil
	}

	git := workspace.Git
	if git == nil {
		return &FieldError{Field: "workspace.git", Detail: "is required"}
	}

	for _, field := range []struct{ name, detail string }{
		{"repository", repositoryFault(git.Repository)},
		{"ref", optionalRefFault(git.Ref)},
		{"branch", optionalRefFault(git.Branch)},
		{"createBranch", createBranchFault(git)},
	} {
		if field.detail != "" {
			return &FieldError{Field: "workspace.git." + field.name, Detail: field.detail}
		}
	}

	return nil
}

func createBranchFault(git *JobGit) string {
	if git.CreateBranch && git.Branch == "" {
		return "needs a branch"
	}

	return ""
}

// repositoryFault says what's wrong with the address of a repository, or "".
func repositoryFault(address string) string {
	unprintable := func(r rune) bool { return unicode.IsSpace(r) || !unicode.IsPrint(r) }

	switch {
	case address == "":
		return "is required"
	case len(address) > maxRepository:
		return "is too long"
	case strings.ContainsFunc(address, unprintable) || strings.Contains(address, `\`):
		return "has a space or another character that no address has"
	case !strings.HasPrefix(address, "https://"):
		return "has to start with https://"
	default:
		return partsFault(address)
	}
}

// partsFault says which part of an https address can't be there or is missing.
func partsFault(address string) string {
	parsed, err := url.Parse(address)

	switch {
	case err != nil:
		return "isn't an address" // The parser's error repeats the address.
	case parsed.User != nil:
		return "has a user name or a password, which the address can't have"
	case parsed.Hostname() == "":
		return "has no host"
	case strings.ContainsAny(address, "?#"):
		return "has a query or a fragment, which the address can't have"
	default:
		return ""
	}
}

// optionalRefFault says what's wrong with the name of a branch or a tag, or "".
// An empty name is a missing one. It follows the rules of git check-ref-format,
// and also refuses names that Git would take for an option or for HEAD.
func optionalRefFault(name string) string {
	switch {
	case name == "":
		return ""
	case len(name) > maxRefName:
		return "is too long"
	case strings.HasPrefix(name, "-"):
		return "can't start with a hyphen"
	case name == "HEAD" || name == "@":
		return "has to name a branch, a tag or a commit"
	case strings.HasPrefix(name, "refs/"):
		return "has to be the name without refs/"
	case hasForbidden(name):
		return "has characters that no name in Git has"
	case hasBadPart(name):
		return "has a part that no name in Git has"
	default:
		return ""
	}
}

// hasForbidden says whether name has characters that no ref has.
func hasForbidden(name string) bool {
	forbidden := func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || strings.ContainsRune(`~^:?*[\`, r)
	}

	return strings.ContainsFunc(name, forbidden) || strings.Contains(name, "..") ||
		strings.Contains(name, "@{") || strings.HasSuffix(name, ".")
}

// hasBadPart says whether a part of name, between its slashes, is one that no
// ref has.
func hasBadPart(name string) bool {
	bad := func(part string) bool {
		return part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock")
	}

	return slices.ContainsFunc(strings.Split(name, "/"), bad)
}
