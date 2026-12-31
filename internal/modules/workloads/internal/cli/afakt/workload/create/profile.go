// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package create

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverfailure"
	"go.tbhb.dev/afakt/sdk/go/models"
)

// profileLimit is what the models API asks a client to give a profile read,
// which can wait for the profile's secret.
const profileLimit = 45 * time.Second

// Profiles is what the command asks about an LLM profile. The client of the API
// group models has it.
type Profiles interface {
	GetLLMProfileWithResponse(
		ctx context.Context, ref models.LLMProfileRef, editors ...models.RequestEditorFn,
	) (*models.GetLLMProfileResponse, error)
}

// readyProfile fails unless the server has the profile ref, and can use it.
func readyProfile(ctx context.Context, server Profiles, ref string) error {
	ctx, cancel := context.WithTimeout(ctx, profileLimit)
	defer cancel()

	response, err := server.GetLLMProfileWithResponse(ctx, ref)
	if err != nil {
		failure := serverfailure.ServerError(err)

		if code, _ := cli.ErrorCode(failure); code == "profile-not-found" {
			return cli.NewCodeError(code, fmt.Sprintf(
				"The afakt server has no LLM profile %s. Sign in and create it: %s",
				ref, signIn(ref, ""),
			))
		}

		return failure
	}

	profile := response.JSON200
	if profile == nil {
		return serverfailure.AnswerError()
	}

	if profile.State == models.LLMProfileStateReady {
		return nil
	}

	return cli.NewCodeError("profile-not-ready", notReady(ref, *profile))
}

// notReady says why a profile isn't ready, and what to do about it.
func notReady(ref string, profile models.LLMProfile) string {
	why := string(profile.State)
	if profile.StateReason != nil {
		why += ", " + string(*profile.StateReason)
	}

	advice := "The server's log can say why."

	switch {
	case profile.State == models.LLMProfileStateNeedsRotation,
		profile.State == models.LLMProfileStateSecretDeleted:
		advice = "Its secret no longer works. Sign in again under another name: " +
			signIn(ref, "-2")
	case profile.StateReason != nil &&
		*profile.StateReason == models.LLMProfileStateReasonSecretStoreLocked:
		advice = "The keychain of the server is locked. Unlock it, and run this command again."
	}

	return fmt.Sprintf("The LLM profile %s isn't ready: %s. %s", ref, cli.Escape(why), advice)
}

// signIn is the two commands that save a secret of the provider of ref and make
// a profile of it, under the name of ref with suffix.
func signIn(ref, suffix string) string {
	provider, name, _ := strings.Cut(ref, ":")
	name += suffix

	secret := map[string]string{
		"agy":           "agy-login",
		"anthropic-api": "anthropic-api-key",
		"claude-code":   "claude-code-oauth-token",
		"codex":         "codex-login",
		"gemini-api":    "gemini-api-key",
		"openai-api":    "openai-api-key",
	}[provider]

	return fmt.Sprintf("afakt-next secret create %s %s, then "+
		"afakt-next llm profile create %s %s --secret %s", secret, name, provider, name, name)
}
