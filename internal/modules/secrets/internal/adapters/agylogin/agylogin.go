// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package agylogin saves agy's sign-in, which is its file antigravity-oauth-token-unified,
// and has agy renew it.
package agylogin

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"
	"unicode/utf8"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/vendortool"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/app"
)

const (
	// signInDir is where agy keeps its sign-in files below HOME, if it's told to use files.
	// agy 1.6.4 still reads signInFile, without the suffix, so Refresh puts its input there.
	// agy writes a renewed sign-in to unifiedSignInFile.
	signInDir             = ".gemini/antigravity-cli"
	signInFile            = signInDir + "/antigravity-oauth-token"
	unifiedSignInFile     = signInDir + "/antigravity-oauth-token-unified"
	signInLimit           = 32 << 10
	folderPerm, tokenPerm = 0o700, 0o600
	// readTime is what's left of the call's time when agy has to end. A new sign-in that agy
	// wrote before it hung is then still read.
	readTime = 2 * time.Second
)

var versionRe = regexp.MustCompile(`^([0-9]+\.[0-9]+\.[0-9]+)$`)

// Agy returns the vendortool specification for the agy CLI.
func Agy(personHome string) vendortool.Vendor {
	return vendortool.Vendor{
		Name: "agy", Folders: vendortool.InstallFolders(personHome), Answer: versionRe,
		Oldest: "v1.6.4", Before: "v2.0.0",
	}
}

// Provider creates and renews agy-login secrets. It can't check them yet.
type Provider struct{ agy vendortool.Vendor }

var (
	_ app.Preparer  = (*Provider)(nil)
	_ app.Refresher = (*Provider)(nil)
)

// New returns a provider for agy-login secrets.
func New(agy vendortool.Vendor) *Provider { return &Provider{agy: agy} }

// Refresh has agy replace a sign-in that's about to end. It runs `agy usage --json`, which
// renews and saves without a model request. Never use `agy login --status` for this: it
// renews without saving, and Google may accept a refresh token only once. Only the file says
// what happened, so a new sign-in isn't lost if agy then fails or hangs.
func (p *Provider) Refresh(
	ctx context.Context, home string, data secrets.Data,
) (secrets.Result, error) {
	var none secrets.Result

	raw := []byte(data.Text(secrets.AgyLogin.Field()))

	old, err := secrets.ParseAgySignIn(raw)
	if err != nil {
		return none, failure(secrets.ValueInvalid, "the saved agy sign-in can't be read")
	}

	// Before the file exists, so that the run for the version has no sign-in.
	tool, err := p.agy.Find(ctx, home)
	if err != nil {
		return none, err
	}

	err = writeSignIn(filepath.Join(home, signInFile), raw)
	if err != nil {
		return none, failure(secrets.ToolFailed, "could not write agy's sign-in")
	}

	run := ctx

	if end, limited := ctx.Deadline(); limited {
		var stop context.CancelFunc

		run, stop = context.WithDeadline(ctx, end.Add(-readTime))
		defer stop()
	}

	// The first variable keeps agy off the person's own sign-in in the system's keyring, on
	// Windows in Credential Manager. The second keeps the run from replacing their program.
	_, _, _ = tool.Output(run, home, []string{ //nolint:dogsled // Only the file says what happened.
		"AGY_CLI_FORCE_FILE_TOKEN_STORAGE=true", "AGY_CLI_DISABLE_AUTO_UPDATE=true",
	}, "usage", "--json")

	return renewed(old, filepath.Join(home, unifiedSignInFile))
}

// writeSignIn refuses a file that already exists.
func writeSignIn(path string, value []byte) error {
	err := os.MkdirAll(filepath.Dir(path), folderPerm)
	if err != nil {
		return err
	}

	//nolint:gosec // The path is inside the private folder of this call.
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, tokenPerm)
	if err != nil {
		return err
	}

	_, err = file.Write(value)

	return errors.Join(err, file.Close())
}

// renewed returns the sign-in in path, if it replaces old.
func renewed(old secrets.AgySignIn, path string) (secrets.Result, error) {
	data, expiry, ok := readRenewed(path, old)
	if !ok {
		return secrets.Result{}, failure(secrets.ToolFailed, "agy didn't renew the sign-in")
	}

	return secrets.Result{
		Data:          secrets.TextData(secrets.AgyLogin.Field(), string(data)),
		Account:       secrets.Account{Name: "", Expires: time.Time{}},
		Expires:       time.Time{},
		AccessExpires: expiry,
	}, nil
}

// readRenewed returns path's bytes and expiry if it holds a sign-in that replaces old.
func readRenewed(path string, old secrets.AgySignIn) ([]byte, time.Time, bool) {
	//nolint:gosec // The path is inside the private folder of this call.
	file, err := os.Open(path)
	if err != nil {
		return nil, time.Time{}, false
	}

	defer func() { _ = file.Close() }()

	data, err := io.ReadAll(io.LimitReader(file, signInLimit+1))
	// A file that isn't UTF-8 can't be a field of data, and nothing repairs it.
	if err != nil || len(data) > signInLimit || !utf8.Valid(data) {
		return nil, time.Time{}, false
	}

	next, err := secrets.ParseAgySignIn(data)
	if err != nil || next.AccessToken == old.AccessToken || !next.Expiry.After(old.Expiry) {
		return nil, time.Time{}, false
	}

	return data, next.Expiry, true
}

func failure(code secrets.Code, detail string) error {
	return &secrets.Error{Code: code, Detail: detail}
}

// Complete keeps the bytes of the whole file, without space at either end.
func (*Provider) Complete(data secrets.Data) (secrets.Result, error) {
	var result secrets.Result

	raw := []byte(data.Text(secrets.AgyLogin.Field()))

	trimmed := bytes.TrimSpace(raw)

	_, err := secrets.ParseAgySignIn(trimmed)
	if err != nil {
		return result, failure(secrets.ValueInvalid, "afakt can't use this agy sign-in: "+
			"sign in again with the command in afakt-llm-profile-create(1), and give all of "+
			"the file antigravity-oauth-token-unified, unchanged")
	}

	result.Data = secrets.TextData(secrets.AgyLogin.Field(), string(trimmed))

	return result, nil
}

// Prepare always fails as Check does, so that nobody signs in for nothing.
func (*Provider) Prepare(context.Context, string) (string, error) {
	return "", uncheckable()
}

// Check always fails, so only a request that skips the check can save a sign-in.
func (*Provider) Check(
	context.Context, string, secrets.Data,
) (secrets.Account, error) {
	return secrets.Account{Name: "", Expires: time.Time{}}, uncheckable()
}

func uncheckable() error {
	return &secrets.Error{Code: secrets.CheckFailed, Detail: "afakt can't check an agy sign-in yet"}
}
