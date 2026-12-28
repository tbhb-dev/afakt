// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package claudecode

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const configPerm, settingsPerm = 0o700, 0o600

// The types of the lines that a check reads.
const typeAssistant, typeResult = "assistant", "result"

// The first line of a token on two lines can pass validateToken, so only Claude notices that
// the rest is missing. A new token doesn't help if Claude refuses the organization or account.
const (
	refusedToken = "Claude refused this token, so check that you copied all of it and nothing " +
		"else and, if you did, run claude setup-token to make a new one."
	refusedAccount = "Claude refused the token"
)

// checkLine is what a check reads from one line of Claude's stream-json output.
//
//nolint:tagliatelle // Claude's own names.
type checkLine struct {
	Type           string `json:"type"`
	Error          string `json:"error"`
	IsError        *bool  `json:"is_error"`
	NumTurns       int    `json:"num_turns"`
	APIErrorStatus *int   `json:"api_error_status"`
}

// Check asks Claude to accept the token with one very small request. The token
// is only in a private settings file, which is gone when Check returns. Claude has
// its own time limits and retries, so ctx has to end, which stops the process.
func (p *Provider) Check(
	ctx context.Context, home string, value port.SecretValue,
) (port.SecretAccount, error) {
	var none port.SecretAccount

	raw := value.Reveal()
	defer clear(raw)

	err := validateToken(raw)
	if err != nil {
		return none, err
	}

	tool, err := p.claude.Find(ctx, home)
	if err != nil {
		return none, err //nolint:wrapcheck // The search for claude returns a finished secret.Error.
	}

	config := filepath.Join(home, "config")
	settings := filepath.Join(config, "settings.json")

	err = os.Mkdir(config, configPerm)
	if err != nil {
		return none, undecided("could not create a new folder for Claude's settings")
	}

	// The folder is new, so whatever is in it came from this check.
	defer func() { _ = os.Remove(settings) }()

	err = writeSettings(settings, raw)
	if err != nil {
		return none, undecided("could not write Claude's settings")
	}

	out, status, err := tool.Output(ctx, home, []string{
		"CLAUDE_CONFIG_DIR=" + config, "CLAUDE_CODE_TMPDIR=" + filepath.Join(home, "tmp"),
		"DISABLE_UPDATES=1",
	}, "-p", "Say OK.", "--model", "haiku", "--tools", "", "--strict-mcp-config",
		"--setting-sources", "user", "--no-session-persistence",
		"--system-prompt", "Answer with OK.", "--output-format", "stream-json", "--verbose")
	if err != nil {
		return none, callFailure(ctx, secret.CheckFailed)
	}

	return none, parseCheck(out, status)
}

// writeSettings refuses a file that already exists.
func writeSettings(path string, token []byte) error {
	data, err := json.Marshal(map[string]map[string]string{
		"env": {"CLAUDE_CODE_OAUTH_TOKEN": string(token)},
	})
	defer clear(data)

	if err != nil {
		return fmt.Errorf("encode settings: %w", err)
	}

	//nolint:gosec // The path is inside the private folder that Check created.
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, settingsPerm)
	if err != nil {
		return fmt.Errorf("create settings: %w", err)
	}

	_, err = file.Write(data)

	return errors.Join(err, file.Close())
}

// parseCheck decides from the whole output. Only a complete answer that fits
// together says anything about the token.
func parseCheck(out []byte, status int) error {
	var categories []string

	var results []checkLine

	for raw := range bytes.Lines(out) {
		line, err := decodeCheckLine(raw)
		if err != nil {
			return err
		}

		switch {
		case line.Type == typeResult:
			results = append(results, line)
		case line.Error != "":
			categories = append(categories, line.Error)
		}
	}

	categories = slices.Compact(categories)
	if len(results) != 1 || results[0].IsError == nil || len(categories) > 1 {
		return undecided("incomplete or contradictory answer from Claude")
	}

	return evalResult(results[0], strings.Join(categories, ""), status)
}

// decodeCheckLine reads the fields only of the messages that a check uses,
// because others can have fields with the same names and other types.
func decodeCheckLine(raw []byte) (checkLine, error) {
	var line checkLine

	var kind struct {
		Type string `json:"type"`
	}

	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return line, nil
	}

	err := json.Unmarshal(raw, &kind)
	if err == nil && (kind.Type == typeAssistant || kind.Type == typeResult) {
		err = json.Unmarshal(raw, &line)
	}

	if err != nil || raw[0] != '{' {
		return line, undecided("unreadable answer from Claude")
	}

	return line, nil
}

// evalResult applies the table of answers in the architecture page on providers.
func evalResult(result checkLine, category string, status int) error {
	if *result.IsError {
		return evalError(category, result.APIErrorStatus)
	}

	if status != 0 || result.NumTurns <= 0 || result.APIErrorStatus != nil || category != "" {
		return undecided("unexpected answer from Claude")
	}

	return nil
}

func evalError(category string, status *int) error {
	refusals := map[string]string{
		"authentication_failed": refusedToken,
		"oauth_org_not_allowed": refusedAccount,
		"account_on_hold":       refusedAccount,
	}
	advice, refused := refusals[category]

	switch {
	case status == nil:
		return undecided("Claude reported no status")
	case category == "rate_limit" && *status == http.StatusTooManyRequests:
		return nil
	case refused && (*status == http.StatusUnauthorized || *status == http.StatusForbidden):
		return errCode(secret.ValueRefused, advice)
	}

	return undecided("Claude could not check the token")
}

func undecided(detail string) error { return errCode(secret.CheckFailed, detail) }
