// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package label sets and removes the labels that people give a worker.
package label

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/sdk/go/workers"
)

var (
	errForm  = errors.New("neither KEY=VALUE nor KEY-")
	errTwice = errors.New("is given twice")
	errOwn   = errors.New("belongs to the worker, so nobody can set or remove it")
	errLabel = errors.New("a key starts with a lowercase letter and has at most 63 " +
		"lowercase letters, digits, _, . and -, and a value has at most 63 letters, " +
		"digits, _, . and -")
	errMany = errors.New("one call changes 64 labels at most")
)

// minArgs are a name and one change.
const minArgs = 2

// Server is what the command asks the server.
type Server interface {
	// Worker returns the worker with this name or ID, and the tag that a change needs.
	Worker(ctx context.Context, ref string) (workers.Worker, string, error)
	// LabelWorker changes the labels that people set, unless the tag has changed.
	LabelWorker(ctx context.Context, id, tag string, changes []workloads.LabelChange) (
		workers.Worker, error)
}

// Options is what the command gets from its program.
type Options struct {
	Connect func() (Server, error)
}

// Request is one request to change the labels of a worker.
type Request struct {
	Name    string // Its name or its ID.
	Changes []workloads.LabelChange
	Out     io.Writer
}

// Runner changes the labels of a worker.
type Runner func(context.Context, Server, Request) error

// NewCmdLabel constructs the label command.
func NewCmdLabel(opts Options, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use = "label NAME KEY=VALUE... KEY-..."
	cmd.Short = "Set or remove the labels of a worker"
	cmd.Long = "Set or remove the labels that people give a worker on the server on this " +
		"computer. NAME is its name or its ID. KEY=VALUE sets a label, also one that's " +
		"there, and KEY- removes one. An empty value is a value. The labels os, " +
		"architecture, and hypervisor belong to the worker.\n\n" +
		"If somebody else changes one of your keys while the command runs, it changes " +
		"nothing and reports the conflict.\n\n" +
		"Exit status: 0 on success or help, 1 on failure, 2 on an interrupt."
	cmd.Example = "  afakt worker label studio network=home room=study\n" +
		"  afakt worker label studio room-"
	cmd.Args = cli.WrapArgs(cobra.MinimumNArgs(minArgs))

	cmd.RunE = func(command *cobra.Command, args []string) error {
		changes, err := parseChanges(args[1:])
		if err != nil {
			return cli.FlagErrorFunc(command, err)
		}

		server, err := opts.Connect()
		if err != nil {
			return errors.Join(err)
		}

		return run(command.Context(), server,
			Request{Name: args[0], Changes: changes, Out: command.OutOrStdout()})
	}

	return cmd
}

// parseChanges reads KEY=VALUE and KEY- arguments. It refuses what the server would,
// and a key that's there twice, before any request.
func parseChanges(args []string) ([]workloads.LabelChange, error) {
	changes := make([]workloads.LabelChange, 0, len(args))
	seen := make(map[string]bool)

	for _, arg := range args {
		change, err := parseChange(arg)
		if err != nil {
			return nil, err
		}

		if seen[change.Key] {
			return nil, fmt.Errorf("the label %s %w", change.Key, errTwice)
		}

		seen[change.Key] = true

		changes = append(changes, change)
	}

	if len(changes) > domain.MaxUserLabels {
		return nil, errMany
	}

	return changes, nil
}

func parseChange(arg string) (workloads.LabelChange, error) {
	change := workloads.LabelChange{Op: workloads.LabelAdd, Key: "", Value: ""}

	var sets bool

	change.Key, change.Value, sets = strings.Cut(arg, "=")
	if !sets {
		key, removes := strings.CutSuffix(arg, "-")
		if !removes {
			return change, fmt.Errorf("%q is %w", arg, errForm)
		}

		change.Op, change.Key = workloads.LabelRemove, key
	}

	if workloads.OwnLabel(change.Key) {
		return change, fmt.Errorf("the label %s %w", change.Key, errOwn)
	}

	if change.Check() != nil {
		return change, fmt.Errorf("%q isn't a label: %w", arg, errLabel)
	}

	return change, nil
}

// state is what a worker has under one key. A missing label isn't an empty one.
type state struct {
	value string
	there bool
}

func stateOf(labels map[string]string, key string) state {
	value, there := labels[key]

	return state{value, there}
}

// wanted is the state that a change asks for.
func wanted(change workloads.LabelChange) state {
	return state{change.Value, change.Op != workloads.LabelRemove}
}

// pending returns the changes that a worker with these labels still needs.
func pending(labels map[string]string, changes []workloads.LabelChange) []workloads.LabelChange {
	return slices.DeleteFunc(slices.Clone(changes), func(change workloads.LabelChange) bool {
		return stateOf(labels, change.Key) == wanted(change)
	})
}

// Run finds the worker once, and keeps to its ID, so that another worker that takes the
// name meanwhile stays as it is. After a change by somebody else, it reads the same ID
// again and tries once more.
func Run(ctx context.Context, server Server, request Request) error {
	first, tag, err := server.Worker(ctx, request.Name)
	if err != nil {
		return errors.Join(err)
	}

	which := fmt.Sprintf("the worker %s (%s)",
		cli.Escape(first.Name), cli.Escape(first.Id))
	now := first

	if changes := pending(first.Labels, request.Changes); len(changes) > 0 {
		now, err = server.LabelWorker(ctx, first.Id, tag, changes)
		if code, _ := cli.ErrorCode(err); code == "revision-mismatch" {
			now, err = again(ctx, server, first, which, request.Changes)
		}
	}

	if code, _ := cli.ErrorCode(err); code == "worker-not-found" {
		return errors.Join(cli.NewCodeError(code, "Somebody else has removed "+which+
			" meanwhile, so this command changed nothing."))
	}

	if err != nil {
		return errors.Join(err)
	}

	_, err = fmt.Fprintf(request.Out, "Labels that people gave %s: %s\n", which, people(now.Labels))

	return errors.Join(err)
}

// again changes the labels of the worker with this ID as it is now. It changes nothing
// if one of the keys has another state than at the first read, and not the wanted one.
func again(
	ctx context.Context, server Server, first workers.Worker, which string,
	changes []workloads.LabelChange,
) (workers.Worker, error) {
	now, tag, err := server.Worker(ctx, first.Id)
	if err != nil {
		return now, errors.Join(err)
	}

	var conflicts []string

	for _, change := range changes {
		current := stateOf(now.Labels, change.Key)
		if current != stateOf(first.Labels, change.Key) && current != wanted(change) {
			conflicts = append(conflicts, change.Key+" ("+describe(current)+")")
		}
	}

	if len(conflicts) > 0 {
		return now, cli.NewCodeError("label-conflict", "Somebody else has changed "+
			"these labels of "+which+" meanwhile: "+strings.Join(conflicts, ", ")+
			". This command changed nothing. Run afakt worker list, and then this command "+
			"again if you still want your change.")
	}

	left := pending(now.Labels, changes)
	if len(left) == 0 {
		return now, nil
	}

	now, err = server.LabelWorker(ctx, first.Id, tag, left)

	return now, errors.Join(err)
}

func describe(current state) string {
	switch {
	case !current.there:
		return "now removed"
	case current.value == "":
		return "now empty"
	default:
		return "now " + cli.Escape(current.value)
	}
}

// people lists the labels that people set, without the worker's own.
func people(labels map[string]string) string {
	var set []string

	for _, key := range slices.Sorted(maps.Keys(labels)) {
		if !workloads.OwnLabel(key) {
			set = append(set, cli.Escape(key)+"="+cli.Escape(labels[key]))
		}
	}

	if len(set) == 0 {
		return "none"
	}

	return strings.Join(set, ", ")
}
