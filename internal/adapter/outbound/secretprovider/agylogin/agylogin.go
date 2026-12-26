// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package agylogin saves agy's sign-in, which is its file antigravity-oauth-token, and has
// agy renew it.
package agylogin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vendortool"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const (
	// signInDir is where agy keeps its sign-in files below HOME, if it's told to use files.
	// On Linux, agy 1.6.4 reads signInFile and writes a renewed sign-in to unifiedSignInFile.
	signInDir             = ".gemini/antigravity-cli"
	signInFile            = signInDir + "/antigravity-oauth-token"
	unifiedSignInFile     = signInDir + "/antigravity-oauth-token-unified"
	signInLimit           = 32 << 10
	folderPerm, tokenPerm = 0o700, 0o600
	// readTime is what's left of the call's time when agy has to end. A new sign-in that agy
	// wrote before it hung is then still read.
	readTime    = 2 * time.Second
	requirement = `anchor apple generic and certificate leaf[subject.OU] = "EQHXZ8M8AV" ` +
		`and identifier "cli"`
)

var versionRe = regexp.MustCompile(`^([0-9]+\.[0-9]+\.[0-9]+)$`)

// Agy returns the vendortool specification for the agy CLI.
func Agy(personHome string) vendortool.Vendor {
	return vendortool.Vendor{
		Name: "agy", Folders: vendortool.InstallFolders(personHome), Answer: versionRe,
		Oldest: "v1.6.4", Before: "v2.0.0", Requirement: requirement,
	}
}

// Provider creates and renews agy-login secrets. It can't check them yet.
type Provider struct{ agy vendortool.Vendor }

var (
	_ port.SecretProvider  = (*Provider)(nil)
	_ port.SecretRefresher = (*Provider)(nil)
)

// New returns a provider for agy-login secrets.
func New(agy vendortool.Vendor) *Provider { return &Provider{agy: agy} }

// Refresh has agy replace a sign-in that's about to end. It runs `agy models`, which renews
// and saves without a model request. Never use `agy login --status` for this: it renews
// without saving, and Google may accept a refresh token only once. Only the file says what
// happened, so a new sign-in isn't lost if agy then fails or hangs.
func (p *Provider) Refresh(
	ctx context.Context, home string, value port.SecretValue,
) (port.SecretResult, error) {
	var none port.SecretResult

	raw := value.Reveal()
	defer clear(raw)

	old, err := secret.ParseAgySignIn(raw)
	if err != nil {
		return none, failure(port.SecretValueInvalid, "the saved agy sign-in can't be read")
	}

	// Before the file exists, so that the run for the version has no sign-in.
	tool, err := p.agy.Find(ctx, home)
	if err != nil {
		return none, err //nolint:wrapcheck // Already a port.SecretError with its final code.
	}

	oldPath := filepath.Join(home, signInFile)
	unifiedPath := filepath.Join(home, unifiedSignInFile)

	err = writeSignIn(oldPath, raw)
	if err != nil {
		return none, failure(port.SecretToolFailed, "could not write agy's sign-in")
	}

	err = writeSignIn(unifiedPath, raw)
	if err != nil {
		_ = os.Remove(oldPath)

		return none, failure(port.SecretToolFailed, "could not write agy's sign-in")
	}

	run := ctx

	if end, limited := ctx.Deadline(); limited {
		var stop context.CancelFunc

		run, stop = context.WithDeadline(ctx, end.Add(-readTime))
		defer stop()
	}

	// The second variable keeps the run from replacing the person's program, and the third
	// asks agy for the older sign-in that works in a workload.
	_, _, _ = tool.Output(run, home, []string{ //nolint:dogsled // Only the file says what happened.
		"AGY_CLI_FORCE_FILE_TOKEN_STORAGE=true", "AGY_CLI_DISABLE_AUTO_UPDATE=true",
		"AGY_UNIFIED_LOGIN=0",
	}, "models")

	return renewed(old, unifiedPath, oldPath)
}

// writeSignIn refuses a file that already exists.
func writeSignIn(path string, value []byte) error {
	err := os.MkdirAll(filepath.Dir(path), folderPerm)
	if err != nil {
		return err //nolint:wrapcheck // The caller drops the text.
	}

	//nolint:gosec // The path is inside the private folder of this call.
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, tokenPerm)
	if err != nil {
		return err //nolint:wrapcheck // As above.
	}

	_, err = file.Write(value)

	return errors.Join(err, file.Close())
}

// renewed returns the newer file whose sign-in replaces old, preferring the first path on a tie.
func renewed(old secret.AgySignIn, paths ...string) (port.SecretResult, error) {
	var best []byte

	var expiry time.Time

	defer func() { clear(best) }()

	for _, path := range paths {
		data, next, ok := readRenewed(path, old)
		if !ok {
			continue
		}

		if expiry.IsZero() || next.After(expiry) {
			clear(best)
			best, expiry = data, next

			continue
		}

		clear(data)
	}

	if expiry.IsZero() {
		return port.SecretResult{}, failure(port.SecretToolFailed, "agy didn't renew the sign-in")
	}

	return port.SecretResult{
		Value:         port.NewSecretValue(best),
		Account:       port.SecretAccount{Name: "", Expires: time.Time{}},
		Expires:       time.Time{},
		AccessExpires: expiry,
	}, nil
}

// readRenewed returns path's bytes and expiry if it holds a sign-in that replaces old.
func readRenewed(path string, old secret.AgySignIn) ([]byte, time.Time, bool) {
	//nolint:gosec // The path is inside the private folder of this call.
	file, err := os.Open(path)
	if err != nil {
		return nil, time.Time{}, false
	}

	defer func() { _ = file.Close() }()

	data, err := io.ReadAll(io.LimitReader(file, signInLimit+1))
	if err != nil || len(data) > signInLimit {
		clear(data)

		return nil, time.Time{}, false
	}

	next, err := secret.ParseAgySignIn(data)
	if err != nil || next.AccessToken == old.AccessToken || !next.Expiry.After(old.Expiry) {
		clear(data)

		return nil, time.Time{}, false
	}

	return data, next.Expiry, true
}

func failure(code port.SecretCode, detail string) error {
	return &port.SecretError{Code: code, Detail: detail, Granted: false}
}

// Create asks for the whole file and keeps its bytes, without space at either end.
func (*Provider) Create(
	ctx context.Context, _ string, person port.SecretPerson, _ port.SecretOptions,
) (port.SecretResult, error) {
	var result port.SecretResult

	typed, err := person.Ask(ctx, port.SecretQuestion{
		Prompt: "Supply the contents of agy's file antigravity-oauth-token, " +
			"from a sign-in with AGY_UNIFIED_LOGIN=0.",
		Hidden: true, File: true, Choices: nil,
	})
	if err != nil {
		return result, &port.SecretError{Code: port.SecretInternal, Detail: "", Granted: false}
	}

	raw := typed.Reveal()
	defer clear(raw)

	value := bytes.TrimSpace(raw)

	_, err = secret.ParseAgySignIn(value)
	if err != nil {
		return result, failure(port.SecretValueInvalid, "this isn't a whole agy sign-in: "+
			"sign in with AGY_UNIFIED_LOGIN=0, and give all of the file "+
			"antigravity-oauth-token, unchanged")
	}

	// With the newer kind, agy fetches another token from Google before each answer, and a
	// workload only has a placeholder for that.
	var kind struct {
		Unified bool `json:"unified"`
	}

	if json.Unmarshal(value, &kind) == nil && kind.Unified {
		return result, failure(port.SecretValueInvalid, "this newer kind of agy sign-in "+
			"doesn't work in a workload: sign in again with AGY_UNIFIED_LOGIN=0, and give the "+
			"file antigravity-oauth-token")
	}

	result.Value = port.NewSecretValue(value)

	return result, nil
}

// Check always fails, so only a request that skips the check can save a sign-in.
func (*Provider) Check(
	context.Context, string, port.SecretValue,
) (port.SecretAccount, error) {
	return port.SecretAccount{Name: "", Expires: time.Time{}}, &port.SecretError{
		Code:    port.SecretCheckFailed,
		Detail:  "afakt can't check an agy sign-in yet",
		Granted: false,
	}
}
