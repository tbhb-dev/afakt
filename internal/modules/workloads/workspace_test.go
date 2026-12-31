// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads_test

import (
	"errors"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

const repositoryAddress = "https://github.com/acme/widgets.git"

func TestCheckWorkspaceTakes(t *testing.T) {
	t.Parallel()

	for name, git := range map[string]workloads.JobGit{
		"a repository": {Repository: repositoryAddress, Ref: "", Branch: "", CreateBranch: false},
		"a port": {
			Repository: "https://git.example.test:8443/widgets", Ref: "v1.2.3", Branch: "",
			CreateBranch: false,
		},
		"a branch with a slash": {
			Repository: repositoryAddress, Ref: "main", Branch: "agent/fix-login",
			CreateBranch: true,
		},
		"a commit": {
			Repository: repositoryAddress, Ref: strings.Repeat("0a", 20), Branch: "",
			CreateBranch: false,
		},
		"an at sign in the path": {
			Repository: "https://example.test/scope@1/widgets", Ref: "", Branch: "a@b",
			CreateBranch: false,
		},
	} {
		err := workloads.CheckWorkspace(&workloads.JobWorkspace{Git: &git})
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}

	err := workloads.CheckWorkspace(nil)
	if err != nil {
		t.Errorf("an empty workspace: %v", err)
	}
}

const (
	atRepository = "workspace.git.repository"
	atRef        = "workspace.git.ref"
	atBranch     = "workspace.git.branch"
	secret       = "hunter2"
)

// refusedGit is a workspace that the server refuses, and the field that it names.
type refusedGit struct {
	git   workloads.JobGit
	field string
}

func repositoryAt(address string) workloads.JobGit {
	return workloads.JobGit{Repository: address, Ref: "", Branch: "", CreateBranch: false}
}

// Safety: each value that the server refuses names its field, and no answer
// repeats the value, which can hold a password.
func checkRefused(t *testing.T, rows map[string]refusedGit) {
	t.Helper()

	for name, row := range rows {
		err := workloads.CheckWorkspace(&workloads.JobWorkspace{Git: &row.git})

		refused, found := errors.AsType[*workloads.FieldError](err)
		if !found || refused == nil || refused.Field != row.field ||
			!errors.Is(err, workloads.ErrInvalidWorkload) {
			t.Errorf("%s: %v, want the field %s", name, err, row.field)

			continue
		}

		if strings.Contains(refused.Error(), secret) {
			t.Errorf("%s: the answer repeats the value: %v", name, err)
		}
	}
}

func TestCheckWorkspaceRefusesAddresses(t *testing.T) {
	t.Parallel()

	rows := map[string]refusedGit{}
	for name, address := range map[string]string{
		"no repository": "",
		"http":          "http://example.test/a",
		"ssh":           "ssh://git@example.test/a",
		"scp form":      "git@example.test:a/b.git",
		"a path":        "/home/me/widgets",
		"a helper":      "ext::sh -c id",
		"an option":     "--upload-pack=id",
		"a user":        "https://" + secret + "@example.test/a",
		"a password":    "https://me:" + secret + "@example.test/a",
		"no host":       "https:///a",
		"only a port":   "https://:443/a",
		"a query":       "https://example.test/a?token=" + secret,
		"a fragment":    "https://example.test/a#main",
		"a space":       "https://example.test/a b",
		"a newline":     "https://example.test/a\nb",
		"a backslash":   `https://example.test\a`,
		"unprintable":   "https://example.test/a\u200b",
		"a bad escape":  "https://example.test/%zz" + secret,
		"too long":      "https://example.test/" + strings.Repeat("a", 2048),
	} {
		rows[name] = refusedGit{repositoryAt(address), atRepository}
	}

	checkRefused(t, rows)
}

func TestCheckWorkspaceRefusesNames(t *testing.T) {
	t.Parallel()

	rows := map[string]refusedGit{}

	for _, name := range []string{
		"--help", "HEAD", "@", "refs/heads/main", "a..b", "main~1", "main@{1}", "a b", "a\x01b",
		strings.Repeat("a", 256),
	} {
		git := repositoryAt(repositoryAddress)
		git.Ref = name
		rows["ref "+name] = refusedGit{git, atRef}
	}

	for _, name := range []string{"-b", "a//b", "/a", "a/.b", "a.lock", "a.", "a*"} {
		git := repositoryAt(repositoryAddress)
		git.Branch = name
		rows["branch "+name] = refusedGit{git, atBranch}
	}

	create := repositoryAt(repositoryAddress)
	create.CreateBranch = true
	rows["createBranch"] = refusedGit{create, "workspace.git.createBranch"}

	checkRefused(t, rows)
}

func TestCheckWorkspaceNeedsSource(t *testing.T) {
	t.Parallel()

	err := workloads.CheckWorkspace(&workloads.JobWorkspace{Git: nil})

	refused, found := errors.AsType[*workloads.FieldError](err)
	if !found || refused == nil || refused.Field != "workspace.git" {
		t.Errorf("a workspace without a source: %v", err)
	}
}
