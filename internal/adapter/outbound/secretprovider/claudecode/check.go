// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package claudecode

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/domain/port"
)

type checkLine struct {
	Type, Error    string
	IsError        *bool `json:"is_error"`
	NumTurns       int   `json:"num_turns"`
	APIErrorStatus *int  `json:"api_error_status"`
}

// Check verifies a Claude Code OAuth token by running one minimal haiku request
// with the token placed only in a private temporary settings.json file.
func (p *Provider) Check(
	ctx context.Context, home string, value port.SecretValue,
) (port.SecretAccount, error) {
	var none port.SecretAccount

	raw := value.Reveal()
	defer clear(raw)
	if err := validateToken(raw); err != nil {
		return none, err
	}

	tool, err := p.claude.Find(ctx, home)
	if err != nil {
		return none, toolFailure(ctx, err, port.SecretToolMissing, port.SecretToolUntested)
	}

	cfg := filepath.Join(home, "config")
	path := filepath.Join(cfg, "settings.json")
	if err := writeSettings(cfg, path, raw); err != nil {
		return none, errCode(port.SecretCheckFailed, "could not prepare Claude settings")
	}
	defer func() { _ = os.Remove(path) }()

	out, status, err := tool.Output(ctx, home, []string{
		"CLAUDE_CONFIG_DIR=" + cfg, "CLAUDE_CODE_TMPDIR=" + filepath.Join(home, "tmp"),
		"DISABLE_UPDATES=1", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1",
		"CLAUDE_CODE_MAX_RETRIES=2", "API_TIMEOUT_MS=30000",
	}, "-p", "Say OK.", "--model", "haiku", "--tools", "", "--strict-mcp-config",
		"--setting-sources", "user", "--no-session-persistence",
		"--system-prompt", "Answer with OK.", "--output-format", "stream-json", "--verbose")
	if err != nil {
		return none, toolFailure(ctx, err)
	}

	return none, parseCheck(out, status)
}

func writeSettings(dir, path string, token []byte) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	//nolint:gosec // Managed temporary config directory created above.
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	data, err := json.Marshal(struct {
		Env map[string]string `json:"env"`
	}{Env: map[string]string{"CLAUDE_CODE_OAUTH_TOKEN": string(token)}})
	defer clear(data)
	if err == nil {
		_, err = file.Write(data)
	}
	if err = errors.Join(err, file.Close()); err != nil {
		_ = os.Remove(path)

		return err
	}

	return nil
}

func parseCheck(out []byte, status int) error {
	var (
		category string
		result   *checkLine
		results  int
	)
	for raw := range bytes.SplitSeq(out, []byte("\n")) {
		msg, ok := decodeCheckLine(raw)
		if !ok {
			return errCode(port.SecretCheckFailed, "unreadable Claude check output")
		}
		if msg == nil {
			continue
		}
		if msg.Type == "assistant" && msg.Error != "" {
			if category != "" && category != msg.Error {
				return errCode(port.SecretCheckFailed, "contradictory Claude check output")
			}
			category = msg.Error
		}
		if msg.Type == "result" {
			results, result = results+1, msg
		}
	}
	if result == nil || results != 1 || result.IsError == nil {
		return errCode(port.SecretCheckFailed, "incomplete Claude check output")
	}

	return evalResult(result, category, status)
}

func decodeCheckLine(raw []byte) (*checkLine, bool) {
	line := bytes.TrimSpace(raw)
	if len(line) == 0 {
		return nil, true
	}
	var msg checkLine
	if line[0] != '{' || json.Unmarshal(line, &msg) != nil {
		return nil, false
	}

	return &msg, true
}

func evalResult(result *checkLine, category string, status int) error {
	if !*result.IsError {
		if status == 0 && result.NumTurns > 0 && result.APIErrorStatus == nil && category == "" {
			return nil
		}

		return errCode(port.SecretCheckFailed, "unexpected Claude check result")
	}
	if result.APIErrorStatus == nil {
		return errCode(port.SecretCheckFailed, "missing API error status")
	}
	code := *result.APIErrorStatus
	switch category {
	case "rate_limit":
		if code == http.StatusTooManyRequests {
			return nil
		}
	case "authentication_failed", "oauth_org_not_allowed", "account_on_hold":
		if code == http.StatusUnauthorized || code == http.StatusForbidden {
			return errCode(port.SecretValueRefused, "Claude refused the token")
		}
	}

	return errCode(port.SecretCheckFailed, "Claude check could not verify the token")
}

func toolFailure(ctx context.Context, err error, pass ...port.SecretCode) error {
	if known, ok := errors.AsType[*port.SecretError](err); ok {
		if known.Code == port.SecretCancelled || known.Code == port.SecretTimeout {
			return known
		}
		for _, code := range pass {
			if known.Code == code {
				return known
			}
		}
	}

	return callFailure(ctx, port.SecretCheckFailed)
}
