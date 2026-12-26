// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package codexlogin imports a Codex sign-in from an auth.json file and has Codex renew it.
package codexlogin

import (
	"context"
	"errors"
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
	codexConfig = "cli_auth_credentials_store = \"file\"\ncheck_for_update_on_startup = false\n" +
		"chatgpt_base_url = \"https://chatgpt.invalid/backend-api\"\n" +
		"openai_base_url = \"https://chatgpt.invalid/v1\"\n\n[analytics]\nenabled = false\n\n" +
		"[features]\napps = false\nplugins = false\nhooks = false\n" +
		"daemon_updates = false\nstatsig_gates = false\n"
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
	access, account string
	expiry          time.Time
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

	access, account, expiry, err := secret.ParseCodexLogin(raw)
	if err != nil {
		return port.SecretResult{}, fail(port.SecretValueInvalid, "saved Codex sign-in unreadable")
	}

	tool, err := p.codex.Find(ctx, home)
	if err != nil {
		return port.SecretResult{}, err //nolint:wrapcheck // Already a final port.SecretError.
	}

	if writePrivate(filepath.Join(home, configDir), "auth.json", raw) != nil ||
		writePrivate(filepath.Join(home, configDir), "config.toml", []byte(codexConfig)) != nil {
		return port.SecretResult{}, fail(port.SecretToolFailed, "could not write Codex's sign-in")
	}

	run := ctx
	if end, limited := ctx.Deadline(); limited {
		var stop context.CancelFunc

		run, stop = context.WithDeadline(ctx, end.Add(-readTime))
		defer stop()
	}

	//nolint:dogsled // Only the files say what happened.
	_, _, _ = tool.Output(run, home, []string{"RUST_LOG=off"}, "mcp", "list", "--json")

	return renewed(home, signIn{access, account, expiry})
}

func writePrivate(dir, name string, value []byte) error {
	err := os.MkdirAll(dir, folderPerm)
	if err != nil {
		return err //nolint:wrapcheck // Caller drops text.
	}

	//nolint:gosec // Path is inside this call's private home folder.
	file, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, filePerm)
	if err != nil {
		return err //nolint:wrapcheck // Caller drops text.
	}

	_, err = file.Write(value)

	return errors.Join(err, file.Close())
}

func renewed(home string, old signIn) (port.SecretResult, error) {
	root, err := os.OpenRoot(home)
	if err != nil {
		return port.SecretResult{}, fail(port.SecretToolFailed, errNotRenew)
	}
	defer func() { _ = root.Close() }()

	dir, err := root.OpenRoot(configDir)
	if err != nil {
		return port.SecretResult{}, fail(port.SecretToolFailed, errNotRenew)
	}
	defer func() { _ = dir.Close() }()

	handle, err := dir.Open(".")
	if err != nil {
		return port.SecretResult{}, fail(port.SecretToolFailed, errNotRenew)
	}

	entries, err := handle.ReadDir(-1)
	if errors.Join(err, handle.Close()) != nil {
		return port.SecretResult{}, fail(port.SecretToolFailed, errNotRenew)
	}

	best, bestExp := []byte(nil), time.Time{}

	for _, entry := range entries {
		if data, exp := readRenewed(dir, entry.Name(), old); exp.After(bestExp) {
			clear(best)
			best, bestExp = data, exp
		} else {
			clear(data)
		}
	}

	if best == nil {
		return port.SecretResult{}, fail(port.SecretToolFailed, errNotRenew)
	}
	defer clear(best)

	var res port.SecretResult

	res.Value, res.AccessExpires = port.NewSecretValue(best), bestExp

	return res, nil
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

func parseRenewed(file *os.File, old signIn) ([]byte, time.Time) {
	stat, err := file.Stat()
	if err != nil || !stat.Mode().IsRegular() {
		return nil, time.Time{}
	}

	data, err := io.ReadAll(io.LimitReader(file, signInLimit+1))
	if err == nil && len(data) <= signInLimit {
		access, acct, exp, parseErr := secret.ParseCodexLogin(data)
		if parseErr == nil && access != old.access && acct == old.account && exp.After(old.expiry) {
			return data, exp
		}
	}

	clear(data)

	return nil, time.Time{}
}

func fail(code port.SecretCode, detail string) error {
	return &port.SecretError{Code: code, Detail: detail, Granted: false}
}

// Create asks for the whole file and preserves its bytes.
func (*Provider) Create(
	ctx context.Context, _ string, person port.SecretPerson, _ port.SecretOptions,
) (port.SecretResult, error) {
	var result port.SecretResult

	value, err := person.Ask(ctx, port.SecretQuestion{
		Prompt: "Supply the contents of Codex's auth.json.",
		Hidden: true, File: true, Choices: nil,
	})
	if err != nil {
		return result, &port.SecretError{Code: port.SecretInternal, Detail: "", Granted: false}
	}

	result.Value = value

	return result, nil
}

// Check reads the access token's expiry locally. It sends nothing to ChatGPT.
func (*Provider) Check(
	_ context.Context, _ string, value port.SecretValue,
) (port.SecretAccount, error) {
	var (
		account port.SecretAccount
		detail  string
	)

	raw := value.Reveal()
	defer clear(raw)

	_, _, expiry, err := secret.ParseCodexLogin(raw)
	switch {
	case err != nil:
		detail = err.Error()
	case !time.Now().Before(expiry):
		detail = "tokens.access_token.exp has passed. Sign in to Codex again."
	default:
		account.Expires = expiry

		return account, nil
	}

	return account, &port.SecretError{Code: port.SecretValueInvalid, Detail: detail, Granted: false}
}
