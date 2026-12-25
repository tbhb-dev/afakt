// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package factory

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
)

var errLLMProfile = errors.New("--llm-profile needs the name of a Claude Code profile, " +
	"such as primary, with only lowercase letters, digits, and hyphens")

// AddLLMProfile registers the flag for a workload's LLM profile, and refuses a value
// that can't be a profile's name. Call it after [RequireLocal], whose check comes first.
func AddLLMProfile(cmd *cobra.Command) *string {
	name := cmd.Flags().String("llm-profile", "", "Claude Code profile for model requests")
	before := cmd.PreRunE
	cmd.PreRunE = func(command *cobra.Command, args []string) error {
		err := before(command, args)
		if err == nil && command.Flags().Changed("llm-profile") &&
			llmprofile.CheckName(*name) != nil {
			return cmdutil.FlagErrorFunc(command, errLLMProfile)
		}

		return err
	}

	return name
}

// ReadyLLMProfile returns the reference of the Claude Code profile with this name after
// the server has loaded its secret, which can wait for a person. A profile that isn't
// ready is an error. Without a name, there's no profile, and no request.
func ReadyLLMProfile(ctx context.Context, server ServerLLMProfiles, name string) (string, error) {
	if name == "" {
		return "", nil
	}

	ref := llmprofile.Ref{Provider: llmprofile.ClaudeCode, Name: name}.String()
	profile, err := server.ViewLLMProfile(ctx, ref)

	if code, _ := cmdutil.ErrorCode(err); code == "profile-not-found" {
		err = cmdutil.NewCodeError(code, "The afakt server has no LLM profile "+ref+". "+
			"Create it: afakt llm profile create "+string(llmprofile.ClaudeCode)+" "+name)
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
