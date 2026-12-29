// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package factory supplies dependencies for afakt commands.
package factory

import (
	"context"
	"errors"
	"io"

	"github.com/spf13/cobra"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/cmdutil/service"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// LocalWorkloads performs workload operations without a service.
type LocalWorkloads interface {
	// Create runs command as the main process. An empty one never ends.
	// Repository copy messages go to stderr.
	Create(
		ctx context.Context, opts workload.LocalOptions, command []string, stderr io.Writer,
	) (string, error)
	// Run is Create, then waits for the main process. A nil stdin gives it an empty input.
	Run(ctx context.Context, opts workload.LocalRun, stdin io.Reader,
		stdout, stderr io.Writer) (int, error)
	Exec(
		ctx context.Context,
		workloadID string,
		args []string,
		stdin io.Reader, // A nil reader gives the command an empty input.
		stdout, stderr io.Writer,
	) (int, error)
	Shell(
		ctx context.Context,
		workloadID, terminalType string,
		stdin io.Reader, // A terminal.
		stdout, stderr io.Writer,
	) (int, error)
	Delete(ctx context.Context, workloadID string) error
	List(ctx context.Context) ([]workload.Local, error)
	View(ctx context.Context, workloadID string) (workload.LocalView, error)
}

// Secret is the server's record of a secret, without its value.
type Secret = serverv1.Secret

// LLMProfile is the server's record of an LLM profile.
type LLMProfile = serverv1.LLMProfile

// ServerSecrets manages the secrets of the running server.
type ServerSecrets interface {
	Secrets(ctx context.Context) ([]Secret, error)
	// PrepareSecret stores nothing. It returns the path of the vendor's program for
	// the sign-in, or "".
	PrepareSecret(ctx context.Context, name, kind string, skipTool bool) (string, error)
	CreateSecret(
		ctx context.Context, name, kind string, value secret.Bytes, skipCheck bool,
	) (Secret, error)
}

// Worker is the server's record of a worker.
type Worker = serverv1.Worker

// WorkerCondition says whether a worker is ready.
type WorkerCondition = serverv1.WorkerCondition

// The workloads that the view of a worker lists, and a removed worker.
type (
	// WorkerWorkloads are the workloads that a worker's view lists.
	WorkerWorkloads = serverv1.WorkerWorkloads
	// WorkerWorkload is one of them.
	WorkerWorkload = serverv1.WorkerWorkload
	// WorkerRemoval is a removed worker with the workloads that are now lost.
	WorkerRemoval = serverv1.WorkerRemoval
)

// ServerWorkers shows, changes and removes the workers that the running server knows.
type ServerWorkers interface {
	// Workers returns the workers that nobody has removed, by name.
	Workers(ctx context.Context) ([]Worker, error)
	// Worker returns the worker with this name or ID, and the tag that a change needs.
	Worker(ctx context.Context, ref string) (Worker, string, error)
	// DeleteWorker removes the worker with this ID, unless its tag has changed. With
	// force, the server marks its workloads as lost.
	DeleteWorker(ctx context.Context, id, tag string, force bool) (WorkerRemoval, error)
	// LabelWorker changes the labels that people set, unless the tag has changed.
	LabelWorker(ctx context.Context, id, tag string, changes []worker.LabelChange) (Worker, error)
	// CordonWorker closes it to new workloads or opens it, unless the tag has changed.
	CordonWorker(ctx context.Context, id, tag string, unschedulable bool) (Worker, error)
}

// ServerLLMProfiles manages the LLM profiles of the running server.
type ServerLLMProfiles interface {
	LLMProfiles(ctx context.Context) ([]LLMProfile, error)
	CreateLLMProfile(ctx context.Context, provider, name, secretID string) (LLMProfile, error)
	// ViewLLMProfile loads the profile's secret, so it can wait for a person.
	ViewLLMProfile(ctx context.Context, ref string) (LLMProfile, error)
}

// Server is the afakt server that runs on this computer. A command that got no answer
// to a request must not repeat it, because the server may have saved it.
type Server interface {
	ServerSecrets
	ServerLLMProfiles
	ServerWorkers
	// Watch returns a context that ends when the server stops. It's for the time in
	// which a command waits for a person or a tool. Cancel it before the next request
	// that saves something.
	Watch(ctx context.Context) (context.Context, context.CancelFunc)
}

// Prompter asks a person at the terminal. From the first question until the end of the
// program, the terminal shows no input, and Ctrl+C after a question ends the command's
// context.
type Prompter interface {
	// Secret returns hidden input. After Ctrl+C or Ctrl+D, the error is a
	// [cmdutil.CancelError], and after the end of ctx, its cause. Over 32 KiB, it has the
	// code secret-too-large.
	Secret(ctx context.Context, prompt string) (secret.Bytes, error)
}

// Factory holds dependencies for one invocation.
type Factory struct {
	service.Streams

	Version        string
	StartServer    service.Handler
	StartWorker    service.Handler
	LocalWorkloads LocalWorkloads
	Server         Server
	Prompter       Prompter // It's nil if the command may ask no questions.
}

var errLocal = errors.New("--local is required; server workloads are not available yet")

// RequireLocal registers the local flag and refuses the unavailable server path.
func RequireLocal(cmd *cobra.Command) {
	local := cmd.Flags().Bool("local", false, "Use the local workload supervisor on macOS or Linux")
	cmd.PreRunE = func(command *cobra.Command, _ []string) error {
		if !*local {
			return cmdutil.FlagErrorFunc(command, errLocal)
		}

		return nil
	}
}
