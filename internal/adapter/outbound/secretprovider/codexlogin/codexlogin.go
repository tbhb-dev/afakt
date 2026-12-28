// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package codexlogin imports a Codex sign-in from an auth.json file and has Codex renew it.
package codexlogin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vendortool"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const (
	folderPerm, filePerm   = 0o700, 0o600
	signInLimit, readTime  = 32 << 10, 2 * time.Second
	configDir, errNotRenew = ".codex", "Codex didn't renew the sign-in"
	requirement            = `anchor apple generic and certificate ` +
		`leaf[subject.OU] = "2DC432GLL2" and identifier "codex"`
	codexConfig = "cli_auth_credentials_store = \"file\"\ncheck_for_update_on_startup = false\n"
)

var versionRe = regexp.MustCompile(`^codex-cli ([0-9]+\.[0-9]+\.[0-9]+)$`)

// Codex returns the vendortool specification for the codex CLI.
func Codex(personHome string) vendortool.Vendor {
	return vendortool.Vendor{
		Name: "codex", Folders: vendortool.InstallFolders(personHome), Answer: versionRe,
		Oldest: "v0.171.0", Before: "v1.0.0", Requirement: requirement,
	}
}

// Provider creates, checks, and renews codex-login secrets.
type Provider struct{ codex vendortool.Vendor }

type signIn struct {
	account, refresh string
	expiry           time.Time
}

// New returns a provider for codex-login secrets.
func New(codex vendortool.Vendor) *Provider { return &Provider{codex: codex} }

// Refresh has Codex replace a sign-in that's about to end by running `codex mcp list --json`.
// Only the files under .codex say what happened, so a new sign-in isn't lost if Codex then
// fails or hangs, or stops between writing .auth-* and renaming it to auth.json.
func (p *Provider) Refresh(
	ctx context.Context, home string, value port.SecretValue,
) (port.SecretResult, error) {
	raw := value.Reveal()
	defer clear(raw)

	old, err := readSignIn(raw)
	if err != nil {
		return port.SecretResult{}, fail(secret.ValueInvalid, "saved Codex sign-in unreadable")
	}

	tool, err := p.codex.Find(ctx, home)
	if err != nil {
		return port.SecretResult{}, fmt.Errorf("find codex: %w", err)
	}

	if !writePrivate(filepath.Join(home, configDir), "auth.json", raw) ||
		!writePrivate(filepath.Join(home, configDir), "config.toml", []byte(codexConfig)) {
		return port.SecretResult{}, fail(secret.ToolFailed, "could not write Codex's sign-in")
	}

	run := ctx
	if end, limited := ctx.Deadline(); limited {
		var stop context.CancelFunc

		run, stop = context.WithDeadline(ctx, end.Add(-readTime))
		defer stop()
	}

	out, _, runErr := tool.Output(run, home, []string{"RUST_LOG=off"}, "mcp", "list", "--json")
	clear(out)

	_ = runErr

	return renewed(home, old)
}

func writePrivate(dir, name string, value []byte) bool {
	if os.MkdirAll(dir, folderPerm) != nil {
		return false
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		return false
	}
	defer func() { _ = root.Close() }()

	file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, filePerm)
	if err != nil {
		return false
	}

	_, err = file.Write(value)

	return errors.Join(err, file.Close()) == nil
}

func renewed(home string, old signIn) (port.SecretResult, error) {
	root, err := os.OpenRoot(home)
	if err != nil {
		return port.SecretResult{}, fail(secret.ToolFailed, errNotRenew)
	}
	defer func() { _ = root.Close() }()

	dir, err := root.OpenRoot(configDir)
	if err != nil {
		return port.SecretResult{}, fail(secret.ToolFailed, errNotRenew)
	}
	defer func() { _ = dir.Close() }()

	handle, err := dir.Open(".")
	if err != nil {
		return port.SecretResult{}, fail(secret.ToolFailed, errNotRenew)
	}

	entries, err := handle.ReadDir(-1)
	if errors.Join(err, handle.Close()) != nil {
		return port.SecretResult{}, fail(secret.ToolFailed, errNotRenew)
	}

	best, bestExp, unusable := newest(dir, entries, old)
	defer clear(best)

	switch {
	case best != nil:
	case unusable:
		return port.SecretResult{}, fail(secret.SignInUnusable,
			"Codex saved a new sign-in that afakt can't use")
	default:
		return port.SecretResult{}, fail(secret.ToolFailed, errNotRenew)
	}

	var res port.SecretResult

	res.Value, res.AccessExpires = port.NewSecretValue(best), bestExp

	return res, nil
}

// newest returns the sign-in in entries that replaces old and ends last, if there is one.
// unusable says that Codex wrote a new sign-in that can't replace old.
func newest(dir *os.Root, entries []os.DirEntry, old signIn) ([]byte, time.Time, bool) {
	best, bestExp, unusable := []byte(nil), time.Time{}, false

	for _, entry := range entries {
		data, exp := readRenewed(dir, entry.Name(), old)
		if exp.After(bestExp) {
			clear(best)
			best, bestExp = data, exp

			continue
		}

		// Codex has spent the saved refresh token if it wrote another one.
		fresh := refreshToken(data)
		unusable = unusable || len(data) > signInLimit || fresh != "" && fresh != old.refresh
		clear(data)
	}

	return best, bestExp, unusable
}

func readRenewed(dir *os.Root, name string, old signIn) ([]byte, time.Time) {
	if name != "auth.json" && !strings.HasPrefix(name, ".auth-") {
		return nil, time.Time{}
	}

	info, err := dir.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return nil, time.Time{}
	}

	file, err := dir.Open(name)
	if err != nil {
		return nil, time.Time{}
	}
	defer func() { _ = file.Close() }()

	return parseRenewed(file, old)
}

// readSignIn returns what tells a sign-in from the one that replaces it.
func readSignIn(raw []byte) (signIn, error) {
	_, account, expiry, err := secret.ParseCodexLogin(raw)

	return signIn{account, refreshToken(raw), expiry}, err //nolint:wrapcheck // Names a field.
}

// refreshToken returns the refresh token in an auth.json, or "" if there's none to read.
func refreshToken(data []byte) string {
	var file struct {
		Tokens struct {
			RefreshToken string `json:"refresh_token"` //nolint:tagliatelle // Codex's name.
		} `json:"tokens"`
	}

	if json.Unmarshal(data, &file) != nil {
		return ""
	}

	return file.Tokens.RefreshToken
}

// parseRenewed returns what the file has. A time comes only with a sign-in that can
// replace the old one.
func parseRenewed(file *os.File, old signIn) ([]byte, time.Time) {
	stat, err := file.Stat()
	if err != nil || !stat.Mode().IsRegular() {
		return nil, time.Time{}
	}

	data, err := io.ReadAll(io.LimitReader(file, signInLimit+1))
	if err == nil && len(data) <= signInLimit {
		_, acct, exp, parseErr := secret.ParseCodexLogin(data)
		if parseErr == nil && acct == old.account && exp.After(old.expiry) {
			return data, exp
		}
	}

	return data, time.Time{}
}

func fail(code secret.Code, detail string) error {
	return &secret.Error{Code: code, Detail: detail}
}

// Clean keeps every byte of the file. Check says whether afakt can use it.
func (*Provider) Clean(value port.SecretValue) (port.SecretResult, error) {
	var result port.SecretResult

	result.Value = value

	return result, nil
}

// Check reads the file locally and sends nothing to ChatGPT. It reports no end, because
// the server renews the access token, whose end isn't the sign-in's.
func (*Provider) Check(
	_ context.Context, _ string, value port.SecretValue,
) (port.SecretAccount, error) {
	var account port.SecretAccount

	raw := value.Reveal()
	defer clear(raw)

	_, err := readSignIn(raw)
	if err != nil {
		return account, fail(secret.ValueInvalid, err.Error())
	}

	return account, nil
}
