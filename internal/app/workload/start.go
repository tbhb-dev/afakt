// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"slices"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// workloadLabel holds the ID of a workload among its labels.
const workloadLabel = "afakt.workload"

// Create boots a new unmanaged workload and returns its ID. A command becomes
// its main process. Repository copy messages go to stderr.
func (s Service) Create(
	ctx context.Context, opts workload.LocalOptions, command []string, stderr io.Writer,
) (string, error) {
	if s.Unavailable != nil {
		return "", s.Unavailable
	}

	if opts.Repository != "" {
		return s.createWithRepository(ctx, opts, command, stderr)
	}

	return s.create(ctx, opts, command, func(boot Boot, start Start) error {
		_, err := boot.Launch(ctx, start)

		return errors.Join(err)
	})
}

// Run boots a workload with opts.Command as its main process and waits for it.
// opts.Remove deletes the workload afterwards. Without it, the new ID goes to
// stderr. A nil stdin gives the command an empty input. With a terminal in
// opts.Streams, stdin is that one, and it's in raw mode while the command runs.
func (s Service) Run(
	ctx context.Context, opts workload.LocalRun, stdin io.Reader, stdout, stderr io.Writer,
) (int, error) {
	if s.Unavailable != nil {
		return 0, s.Unavailable
	}

	interrupts, ignore := s.Signals.Interrupts()
	defer ignore()

	var (
		attached   Attached
		workloadID string
	)

	// The same signals cancel ctx, and so does a closed terminal until the
	// command has started. A canceled launch leaves no workload.
	launching, stop, _ := s.Signals.Hangup(ctx)
	defer stop()

	_, err := s.create(launching, opts.Options, opts.Command, func(boot Boot, start Start) error {
		workloadID = start.Spec.Labels[workloadLabel]
		start.Spec.Streams, start.Remove = opts.Streams, opts.Remove

		// The ID must be out before anything can take the terminal away.
		if !opts.Remove {
			_, err := fmt.Fprintln(stderr, workloadID)
			if err != nil {
				return errors.Join(err)
			}
		}

		launched, err := boot.Run(launching, start)
		attached = launched

		return errors.Join(err)
	})

	interrupted := context.Cause(launching) != nil
	// From here on a hangup ends afakt, and the supervisor sees it go.
	stop()

	if interrupted {
		if attached != nil {
			err = DeletionAdvice(workloadID, attached.Remove(context.WithoutCancel(ctx)))
		}

		return 0, errors.Join(ErrInterrupted, err)
	}

	if err != nil || attached == nil {
		return 0, err
	}

	return Attend(ctx, attached, s.Terminal, workloadID, opts, stdin, stdout, stderr, interrupts)
}

// RunMain runs command as the main process of a new workload, without a terminal
// or input, copies its output, and removes the workload. The end of ctx stops the
// workload. The exit status is -1 if nobody knows it. With a known status, an error
// means that the removal isn't confirmed. Without one, [workload.ErrNotStarted]
// says that the process certainly didn't run. A write to stdout or stderr that
// doesn't return keeps the end of ctx from reaching the removal.
func (s Service) RunMain(
	ctx context.Context, opts workload.LocalOptions, command []string, stdout, stderr io.Writer,
) (string, int, error) {
	if s.Unavailable != nil {
		return "", UnknownStatus, errors.Join(workload.ErrNotStarted, s.Unavailable)
	}

	var (
		attached   Attached
		workloadID string
	)

	_, err := s.create(ctx, opts, command, func(boot Boot, start Start) error {
		workloadID = start.Spec.Labels[workloadLabel]
		start.Remove, start.Worker = true, opts.Worker
		launched, err := boot.Run(ctx, start)
		attached = launched

		return errors.Join(err)
	})
	if err != nil || attached == nil { // The linter can't tell that launch sets it.
		return workloadID, UnknownStatus, errors.Join(workload.ErrNotStarted, err)
	}

	code, err := AttendHeadless(ctx, attached, stdout, stderr)

	return workloadID, code, err
}

// createWithRepository also ends if its terminal goes away while it copies.
func (s Service) createWithRepository(
	ctx context.Context, opts workload.LocalOptions, command []string, stderr io.Writer,
) (string, error) {
	copying, stop, _ := s.Signals.Hangup(ctx)
	defer stop()

	return CreateWithRepository(copying, opts.Repository, stderr, s.Repository,
		repositoryTarget{service: s, opts: opts, command: command})
}

// repositoryTarget is a new workload that gets a copy of a repository.
type repositoryTarget struct {
	service Service
	opts    workload.LocalOptions
	command []string
}

//nolint:ireturn // The copy only needs what every guest can do.
func (t repositoryTarget) Launch(
	ctx context.Context, before func() error,
) (string, port.Guest, error) {
	var guest port.Guest

	workloadID, err := t.service.create(ctx, t.opts, t.command,
		func(boot Boot, start Start) error {
			err := before()
			if err != nil {
				return err
			}

			guest, err = boot.Launch(ctx, start)

			return errors.Join(err)
		})

	return workloadID, guest, err
}

// create prepares a new workload that runs command, and launch boots it.
func (s Service) create(ctx context.Context, opts workload.LocalOptions, command []string,
	launch func(Boot, Start) error,
) (string, error) {
	err := CheckCommand(command)
	if err != nil {
		return "", err
	}

	boot, link, err := s.Host.Open(ctx)
	if err != nil {
		return "", errors.Join(err)
	}

	if opts.LLMProfile != "" {
		err = s.ModelSocket.Check(ctx, link)
		if err != nil {
			return "", errors.Join(err)
		}
	}

	disk, err := boot.Prepare(ctx)
	if err != nil {
		return "", errors.Join(err)
	}

	free, err := s.DiskSpace.Free(disk.Folder)
	if err != nil {
		return "", fmt.Errorf("read the free space of the disk for workloads: %w", err)
	}

	err = checkSpace(free)
	if err != nil {
		return "", err
	}

	image, err := boot.Resolve(ctx, opts.Image)
	if err != nil {
		return "", errors.Join(err)
	}

	workloadID := rand.Text()

	var start Start

	start.Profile = opts.LLMProfile
	start.Spec.Labels = map[string]string{workloadLabel: workloadID}
	start.Spec.ImageRef = image
	start.Spec.Command = command
	start.Spec.AllowPrivate = slices.Clone(opts.AllowPrivate)

	err = DeletionAdvice(workloadID, launch(boot, start))
	if errors.Is(err, workload.ErrStopped) {
		// The guest's console is lost, so name the likely cause.
		return "", fmt.Errorf("stopped while booting: if the log doesn't say why, "+
			"the image may lack a tool, or check %s: %w", disk.Template, err)
	}

	if err != nil {
		return "", err
	}

	return workloadID, nil
}
