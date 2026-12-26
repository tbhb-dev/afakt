// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package factory

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

var errLLMProfile = errors.New("--llm-profile needs a Claude Code profile name such as " +
	"primary, codex:NAME, or agy:NAME, with only lowercase letters, digits, and hyphens " +
	"in the name")

// parseLLMProfile accepts a plain NAME for Claude Code, codex:NAME for Codex or
// agy:NAME for agy.
func parseLLMProfile(value string) (llmprofile.Ref, error) {
	if strings.Contains(value, ":") {
		ref, err := llmprofile.ParseRef(value)
		if err != nil || ref.Provider != llmprofile.Codex && ref.Provider != llmprofile.Agy {
			return llmprofile.Ref{}, errLLMProfile
		}

		return ref, nil
	}

	if llmprofile.CheckName(value) != nil {
		return llmprofile.Ref{}, errLLMProfile
	}

	return llmprofile.Ref{Provider: llmprofile.ClaudeCode, Name: value}, nil
}

// AddAllowPrivate registers --allow-private for repeatable private IPv4 targets.
func AddAllowPrivate(cmd *cobra.Command, targets *[]netip.AddrPort) {
	cmd.Flags().Func("allow-private",
		"Allow TCP connections to a private IPv4 `ADDRESS:PORT` (repeatable)",
		func(value string) error {
			target, err := workload.ParsePrivateTarget(value)
			if err != nil {
				return errors.Join(err)
			}

			*targets = append(*targets, target)

			return nil
		})
}

// AddLLMProfile registers the flag for a workload's LLM profile, and refuses a value
// that isn't a Claude Code profile name, codex:NAME or agy:NAME. Call it after
// [RequireLocal], whose check comes first.
func AddLLMProfile(cmd *cobra.Command) *string {
	name := cmd.Flags().String("llm-profile", "",
		"LLM profile for model requests (NAME for Claude Code, codex:NAME, or agy:NAME)")
	before := cmd.PreRunE
	cmd.PreRunE = func(command *cobra.Command, args []string) error {
		err := before(command, args)
		if err == nil && command.Flags().Changed("llm-profile") {
			_, parseErr := parseLLMProfile(*name)
			if parseErr != nil {
				return cmdutil.FlagErrorFunc(command, parseErr)
			}
		}

		return err
	}

	return name
}

// ReadyLLMProfile returns the reference of the profile after the server has loaded its
// secret, which can wait for a person. A profile that isn't ready is an error. Without
// a name, there's no profile, and no request.
func ReadyLLMProfile(ctx context.Context, server ServerLLMProfiles, name string) (string, error) {
	if name == "" {
		return "", nil
	}

	parsed, err := parseLLMProfile(name)
	if err != nil {
		return "", err
	}

	ref := parsed.String()
	profile, err := server.ViewLLMProfile(ctx, ref)

	if code, _ := cmdutil.ErrorCode(err); code == "profile-not-found" {
		err = cmdutil.NewCodeError(code, "The afakt server has no LLM profile "+ref+". "+
			"Create it: afakt llm profile create "+string(parsed.Provider)+" "+parsed.Name)
	}

	if err != nil {
		return "", errors.Join(err)
	}

	if state := string(profile.State); state != string(llmprofile.StateReady) {
		if profile.StateReason != nil {
			state += ", " + string(*profile.StateReason)
		}

		return "", errors.Join(cmdutil.NewCodeError("profile-not-ready",
			fmt.Sprintf("The LLM profile %s isn't ready: %s.", ref, state)))
	}

	return ref, nil
}
