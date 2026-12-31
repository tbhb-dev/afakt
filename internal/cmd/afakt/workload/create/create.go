// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package create launches a local workload.
package create

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

var (
	errImage       = errors.New("--image needs a value")
	errRepo        = errors.New("--repo needs a path")
	errRepoCommand = errors.New("--repo can't be used with a command after --; " +
		"leave out the command and use exec or shell")
	errSeparator = errors.New("put -- before the command")
)

// Runner creates a workload and writes its ID.
type Runner func(
	context.Context, factory.LocalWorkloads, workload.LocalOptions, []string, io.Writer, io.Writer,
) error

// NewCmdCreate constructs the create command.
func NewCmdCreate(deps factory.Factory, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use = "create [--disk NAME=SIZE] [--image REF] [--llm-profile NAME] [--repo PATH] " +
		"[--allow-private ADDRESS:PORT]... [-- COMMAND [ARG...]]"
	cmd.Short = "Create a workload"
	cmd.Long = "Create a local workload and print its ID. A command after -- is its main process, " +
		"and the workload takes no more commands once that ends. Without one, it runs until deleted."
	cmd.Example = "  afakt workload create --local\n  afakt workload create --local --repo .\n" +
		"  afakt workload create --local --allow-private 10.0.0.5:5432\n" +
		"  afakt workload create --local --image debian:stable -- sleep 600"
	// The separator keeps a mistyped argument from running as a command.
	cmd.Args = cmdutil.WrapArgs(func(command *cobra.Command, args []string) error {
		if len(args) > 0 && command.ArgsLenAtDash() != 0 {
			return errSeparator
		}

		return nil
	})
	factory.RequireLocal(cmd)
	profile := factory.AddLLMProfile(cmd)
	disks := factory.AddDisks(cmd)

	var opts workload.LocalOptions

	cmd.Flags().StringVar(&opts.Image, "image", "", "Container image reference")
	cmd.Flags().StringVar(&opts.Repository, "repo", "",
		"Copy checked-out commit and its history into /workspace")
	factory.AddAllowPrivate(cmd, &opts.AllowPrivate)

	requireLocal := cmd.PreRunE
	cmd.PreRunE = func(command *cobra.Command, args []string) error {
		err := requireLocal(command, args)
		if err != nil {
			return err
		}

		err = checkFlags(command, opts, args)
		if err != nil {
			return cmdutil.FlagErrorFunc(command, err)
		}

		return nil
	}

	local, server := deps.LocalWorkloads, deps.Server
	cmd.RunE = func(command *cobra.Command, args []string) error {
		var err error

		opts.LLMProfile, err = factory.ReadyLLMProfile(command.Context(), server, *profile)
		if err != nil {
			return errors.Join(err)
		}

		opts.Disks = *disks

		return run(
			command.Context(), local, opts, args, command.OutOrStdout(), command.ErrOrStderr(),
		)
	}

	return cmd
}

func checkFlags(command *cobra.Command, opts workload.LocalOptions, args []string) error {
	switch {
	case command.Flags().Changed("image") && strings.TrimSpace(opts.Image) == "":
		return errImage
	case command.Flags().Changed("repo") && strings.TrimSpace(opts.Repository) == "":
		return errRepo
	case command.Flags().Changed("repo") && len(args) > 0:
		return errRepoCommand
	default:
		return nil
	}
}

// Run creates a workload and prints its ID.
func Run(
	ctx context.Context,
	local factory.LocalWorkloads,
	opts workload.LocalOptions,
	command []string,
	out, stderr io.Writer,
) error {
	id, err := local.Create(ctx, opts, command, stderr)
	if err != nil {
		return errors.Join(err)
	}

	_, err = fmt.Fprintln(out, id)

	return errors.Join(err)
}
