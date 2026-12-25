// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package claudecode_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/claudecode"
	"go.tbhb.dev/afakt/internal/domain/port"
)

const (
	oauthStart = testPrefix + "oat"
	apiStart   = testPrefix + "api"
	digits     = "0123456789"
	tokenChars = digits + "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz_-"
)

// What a person reads after a wrong paste.
const (
	damaged = "This Claude Code token looks incomplete or mixed with other text, so copy the " +
		"whole token without spaces, line breaks, or anything else."
	isAPIKey = "This looks like an Anthropic API key, but afakt needs the Claude Code token " +
		"you get by running claude setup-token"
	notToken = "This isn't a whole Claude Code token, so copy the token starting with " +
		oauthStart + " from claude setup-token without spaces or line breaks."
	refusedAdvice = "Claude refused this token, so check that you copied all of it and nothing " +
		"else and, if you did, run claude setup-token to make a new one."
)

func oauthToken(length int) string { return oauthStart + "01-" + strings.Repeat("a", length) }

// checkPaste compares what Create does with a paste: it keeps the paste without the spaces
// around it, or refuses it with this detail.
func checkPaste(ctx context.Context, paste, detail string) error {
	var person fakePerson

	person.answer = port.NewSecretValue([]byte(paste))

	var opts port.SecretOptions

	result, err := claudecode.New(claudecode.Claude("")).Create(ctx, "", &person, opts)
	if detail != "" {
		return checkDetail(err, port.SecretValueInvalid, detail)
	}

	if kept := string(result.Value.Reveal()); err != nil || kept != strings.TrimSpace(paste) {
		return fmt.Errorf("kept %q of %q: %w", kept, paste, err)
	}

	return nil
}

func checkDetail(err error, code port.SecretCode, detail string) error {
	got, ok := errors.AsType[*port.SecretError](err)
	if !ok || got.Code != code || got.Detail != detail {
		return fmt.Errorf("want %s: %s\ngot %w", code, detail, err)
	}

	return nil
}

func TestPaste(t *testing.T) {
	t.Parallel()

	token, key := oauthToken(95), apiStart+"03-"+strings.Repeat("b", 95)

	for _, test := range []struct{ name, paste, detail string }{
		{"two spaces inside", token[:60] + "  " + token[60:], damaged},
		{"line break inside", token[:80] + "\n" + token[80:], damaged},
		{"no-break space inside", token[:60] + " " + token[60:], damaged},
		{"first 30 characters", token[:30], damaged},
		{"word on the next line", token + "\nStore", damaged},
		{"variable", "export CLAUDE_CODE_OAUTH_TOKEN=" + token, damaged},
		{"key, then token", key + "\n" + token, damaged},
		{"token, then key", token + "\n" + key, damaged},

		{"key", key, isAPIKey},
		{"key with a line break", key[:80] + "\n" + key[80:], isAPIKey},
		{"other variable", "ANTHROPIC_API_KEY=" + key, isAPIKey},

		{"no first character", token[1:], notToken},
		{"end", token[80:], notToken},
		{"command", "claude setup-token", notToken},
		{"two spaces in the prefix", token[:3] + "  " + token[3:], notToken},
		{"no-break space in the prefix", token[:3] + " " + token[3:], notToken},

		{"no body", oauthToken(0), damaged},
		{"39 characters", oauthToken(39), damaged},
		{"40 characters", oauthToken(40), ""},
		{"240 characters", oauthToken(240), ""},
		{"241 characters", oauthToken(241), damaged},
		{"300 characters", oauthToken(300), damaged},

		// These look like whole tokens, so only Claude can refuse them.
		{"first line", token[:80], ""},
		{"token twice", token + token, ""},
		{"another version", strings.Replace(token, "01-", "27-", 1), ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			err := checkPaste(t.Context(), test.paste, test.detail)
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

// Run a failed case again with the seed from its output:
//
//	bazelisk test //internal/adapter/outbound/secretprovider/claudecode:claudecode_test \
//	  --test_arg=-rapid.seed=SEED
func TestAnyPaste(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		paste := drawPaste(run)

		err := checkPaste(t.Context(), paste, wantDetail(strings.TrimSpace(paste)))
		if err != nil {
			run.Fatal(err)
		}
	})
}

func drawPaste(run *rapid.T) string {
	if rapid.SampledFrom([]bool{false, false, false, true}).Draw(run, "any bytes") {
		return string(rapid.SliceOf(rapid.Byte()).Draw(run, "bytes"))
	}

	version := fmt.Sprintf("%02d-", rapid.IntRange(0, 99).Draw(run, "version"))
	starts := []string{oauthStart + version, apiStart + version, ""}
	length := rapid.IntRange(0, 300).Draw(run, "length")
	body := rapid.StringOfN(rapid.RuneFrom([]rune(tokenChars)), length, length, -1)
	core := rapid.SampledFrom(starts).Draw(run, "start") + body.Draw(run, "body")

	// Mostly nothing, so that whole tokens stay frequent.
	around := rapid.SampledFrom([]string{
		"", "", "", "", " ", "\r\n", " ", "Store", "_-9", "=\"", ".", oauthStart, apiStart,
	})
	cut := rapid.IntRange(0, len(core)).Draw(run, "cut")

	return around.Draw(run, "before") + core[:cut] + around.Draw(run, "inside") + core[cut:] +
		around.Draw(run, "after")
}

// wantDetail reads the format without the provider's pattern. It returns nothing for a value
// that Create has to keep.
func wantDetail(text string) string {
	rest, isOAuth := strings.CutPrefix(text, oauthStart)
	version, body, _ := strings.Cut(rest, "-")

	switch {
	case isOAuth && len(version) == 2 && strings.Trim(version, digits) == "" &&
		len(body) >= 40 && len(body) <= 240 && strings.Trim(body, tokenChars) == "":
		return ""
	case strings.Contains(text, oauthStart):
		return damaged
	case strings.Contains(text, apiStart):
		return isAPIKey
	}

	return notToken
}

func TestRefusalAdvice(t *testing.T) {
	t.Parallel()

	provider, firstLine := fakeProvider(t), oauthToken(95)[:80]

	for category, advice := range map[string]string{
		"authentication_failed": refusedAdvice,
		"oauth_org_not_allowed": "Claude refused the token",
		"account_on_hold":       "Claude refused the token",
	} {
		for status, want := range map[string]port.SecretError{
			"401": {Code: port.SecretValueRefused, Detail: advice, Granted: false},
			"403": {Code: port.SecretValueRefused, Detail: advice, Granted: false},
			"500": {
				Code: port.SecretCheckFailed, Detail: "Claude could not check the token",
				Granted: false,
			},
		} {
			home := t.TempDir()
			write(t, home, "out", failed(category, apiCode+status))
			write(t, home, "status", "1")

			got := check(t.Context(), provider, home, firstLine)

			err := checkDetail(got, want.Code, want.Detail)
			if err != nil {
				t.Errorf("%s, %s: %v", category, status, err)
			}
		}
	}
}
