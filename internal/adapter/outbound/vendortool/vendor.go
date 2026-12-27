// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vendortool

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/mod/semver"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/driver/process/host"
)

// Vendor describes a program and the versions that afakt accepts.
type Vendor struct {
	Name        string
	Folders     []string
	Answer      *regexp.Regexp
	Oldest      string
	Before      string
	Requirement string
}

// InstallFolders are where a person's computer has a vendor's program, in the order of the
// search. Without an absolute personHome, they're only the system's folders.
func InstallFolders(personHome string) []string {
	folders := []string{"/opt/homebrew/bin", "/usr/local/bin", "/usr/bin"}
	if filepath.IsAbs(personHome) {
		folders = append([]string{filepath.Join(personHome, ".local", "bin")}, folders...)
	}

	return folders
}

// Find locates the first installed program and checks it before use.
func (v Vendor) Find(ctx context.Context, home string) (Tool, error) {
	untested := fmt.Sprintf("%s requires >= %s and < %s", v.Name, v.Oldest, v.Before)
	if !host.Groups() || filepath.Base(v.Name) != v.Name {
		return Tool{path: ""}, failure(ctx, port.SecretToolUntested, untested)
	}

	for _, folder := range v.Folders {
		if !filepath.IsAbs(folder) {
			return Tool{path: ""}, failure(ctx, port.SecretToolUntested, untested)
		}

		path := filepath.Join(folder, v.Name)
		_, err := os.Lstat(path)

		switch {
		case errors.Is(err, os.ErrNotExist):
			continue
		case err == nil:
			tool, ok := v.check(ctx, home, path)
			if ok && ctx.Err() == nil {
				return tool, nil
			}
		}

		return Tool{path: ""}, failure(ctx, port.SecretToolUntested, untested)
	}

	detail := fmt.Sprintf("%s not found in %s", v.Name, strings.Join(v.Folders, ", "))

	return Tool{path: ""}, failure(ctx, port.SecretToolMissing, detail)
}

func (v Vendor) check(ctx context.Context, home, path string) (Tool, bool) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return Tool{path: ""}, false
	}

	info, err := os.Stat(resolved)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o022 != 0 ||
		!signed(ctx, resolved, v.Requirement) {
		return Tool{path: ""}, false
	}

	tool := Tool{path: resolved}
	out, status, err := tool.Output(ctx, home, nil, "--version")

	return tool, err == nil && status == 0 && v.accepts(strings.TrimSpace(string(out)))
}

// signed reports whether afakt may run the file at path. Linux checks no signature, so
// there the other checks have to do. Any other failure refuses the file.
func signed(ctx context.Context, path, requirement string) bool {
	ok, err := host.Signed(ctx, path, requirement)

	return ok || host.Groups() && errors.Is(err, errors.ErrUnsupported)
}

func (v Vendor) accepts(answer string) bool {
	if v.Answer == nil || !semver.IsValid(v.Oldest) || !semver.IsValid(v.Before) {
		return false
	}

	match := v.Answer.FindStringSubmatch(answer)
	if len(match) < 2 || match[0] != answer {
		return false
	}

	version := "v" + strings.TrimPrefix(match[1], "v")

	return semver.IsValid(version) && semver.Compare(version, v.Oldest) >= 0 &&
		semver.Compare(version, v.Before) < 0
}
