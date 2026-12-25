// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package fixture

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
)

func onlyLogs() {
	err := save()
	if err != nil { // want fault-handling-002
		slog.Error("save", "reason", err)
	}
}

func logsAndReturns() {
	err := save()
	if err != nil { // want fault-handling-002
		slog.Error("save", "reason", err)

		return
	}
}

func logsAndContinues(ctx context.Context, log *slog.Logger) {
	for _, item := range items {
		err := send(item)
		if err != nil { // want fault-handling-002
			log.WarnContext(ctx, "send", "reason", err)

			continue
		}
	}
}

func logsThroughTheDefault() {
	err := save()
	if err != nil { // want fault-handling-002
		slog.Default().Warn("save", "reason", err)
	}
}

func logsThroughAField(s *server) {
	err := save()
	if err != nil { // want fault-handling-002
		s.Logger.Warn("save", "reason", err)
	}
}

func logsOneKind() {
	err := save()
	if err != nil && !errors.Is(err, errGone) { // want fault-handling-002
		slog.Error("save", "reason", err)
	}
}

func returnsNil() error {
	if err := save(); err != nil { // want fault-handling-002
		slog.Error("save", "reason", err)

		return nil
	}

	return nil
}

func returnsAnotherValue() error {
	err := save()
	if err != nil { // want fault-handling-002
		slog.Error("save", "reason", err)

		return errGone
	}

	return nil
}

func overwritesAfterTheIf() error {
	err := save()
	if err != nil { // want fault-handling-002
		slog.Error("save", "reason", err)
	}

	err = load()

	return err
}

func overwritesInTheIf() error {
	err := save()
	if err != nil { // want fault-handling-002
		slog.Error("save", "reason", err)
		err = load()
	}

	return err
}

func returnsAnotherErr() error {
	err := load()
	if err != nil {
		return err
	}

	if err := save(); err != nil { // want fault-handling-002
		slog.Error("save", "reason", err)
	}

	return err
}

func returnsNilDespiteTheName() (err error) {
	err = save()
	if err != nil { // want fault-handling-002
		slog.Error("save", "reason", err)

		return nil
	}

	return
}

func returnsNilLaterDespiteTheName() (err error) {
	err = save()
	if err != nil { // want fault-handling-002
		slog.Error("save", "reason", err)
	}

	return nil
}

func overwritesTheNamedResult() (err error) {
	err = save()
	if err != nil { // want fault-handling-002
		slog.Error("save", "reason", err)
	}

	err = load()

	return
}

func clearsTheNamedResult() (err error) {
	err = save()
	if err != nil { // want fault-handling-002
		slog.Error("save", "reason", err)
		err = nil

		return
	}

	return
}

func clearsInTheIf() error {
	err := save()
	if err != nil { // want fault-handling-002
		slog.Error("save", "reason", err)
		err = nil
	}

	return err
}

func blanks() {
	err := save()
	if err != nil { // want fault-handling-002
		slog.Error("save", "reason", err)
	}

	_ = err
}

func savesAfterADeferredClose(f *os.File) {
	defer f.Close()
	if err := save(); err != nil { // want fault-handling-002
		slog.Error("save", "reason", err)
	}
}

func savesACleanPath(path string) {
	if err := save(filepath.Clean(path)); err != nil { // want fault-handling-002
		slog.Error("save", "reason", err)
	}
}

// An earlier if with the same variable doesn't stand for a later one.
func asksThreeTimes() error {
	err := load()
	if err != nil {
		return err
	}

	err = save()
	if err != nil { // want fault-handling-002
		slog.Error("save", "reason", err)
	}

	err = load()
	if err != nil {
		slog.Error("load", "reason", err)

		return err
	}

	err = save()
	if err != nil { // want fault-handling-002
		slog.Error("save", "reason", err)
	}

	return nil
}

func wraps() error {
	err := save()
	if err != nil {
		slog.Error("save", "reason", err)

		return fmt.Errorf("save: %w", err)
	}

	return nil
}

func stores() {
	err := save()
	if err != nil {
		slog.Error("save", "reason", err)
		last.Store(&err)
	}
}

func sends(failures chan<- error) {
	err := save()
	if err != nil {
		slog.Error("save", "reason", err)
		failures <- err
	}
}

func assigns(s *server) {
	err := save()
	if err != nil {
		slog.Error("save", "reason", err)
		s.last = err
	}
}

func cancels(cancel context.CancelCauseFunc) {
	err := save()
	if err != nil {
		slog.Error("save", "reason", err)
		cancel(err)
	}
}

func joinsFurtherDown() error {
	err := save()
	if err != nil {
		slog.Error("save", "reason", err)
	}

	count = 0

	return errors.Join(errGone, err)
}

func breaks() error {
	var err error

	for range items {
		err = save()
		if err != nil {
			slog.Error("save", "reason", err)

			break
		}
	}

	return err
}

func returnsByName() (err error) {
	err = save()
	if err != nil {
		slog.Error("save", "reason", err)

		return
	}

	return
}

func returnsAfterTheElse(ready bool) error {
	var err error

	if ready {
		count = 0
	} else if err != nil {
		slog.Error("save", "reason", err)
	}

	return err
}

// A failed cleanup may end in the log.
func cleansUp(folder string) {
	err := os.RemoveAll(folder)
	if err != nil {
		slog.Warn("folder not deleted", "reason", err)
	}
}

// Another function that returns an err says nothing about this one.
func logsBeforeAnotherFunction() {
	err := save()
	if err != nil { // want fault-handling-002
		slog.Error("save", "reason", err)
	}
}

func returnsItsArgument(err error) error {
	return err
}
