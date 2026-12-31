// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestclient

import (
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// The generated client checks neither lengths, ranges, enums nor missing members, so these do, for each answer that
// the guest gives. The rules are those of api/guest/v1.

const (
	maxExitCode    = 255
	maxInteger     = 1<<53 - 1
	maxMillis      = 253402300799999
	maxReason      = 64
	maxMessageText = 2048
	maxNested      = 256
	maxPath        = 4096
	maxBranch      = 255
	maxSaved       = 3
)

var (
	reasonForm   = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	digestForm   = regexp.MustCompile(`^[0-9a-f]{64}$`)
	taskIDForm   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	hostNameForm = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	objectForm   = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
)

var (
	errMissing = errors.New("a required member is missing or null")
	errValue   = errors.New("a value is out of range or not of its form")
)

// parse decodes one JSON object into value. It refuses unknown and duplicate members, invalid UTF-8, a null member
// and a missing one of required.
func parse(data []byte, value any, required ...string) error {
	var members map[string]jsontext.Value

	err := json.Unmarshal(data, &members)
	if err != nil {
		return fmt.Errorf("not a JSON object: %w", err)
	}

	for _, name := range required {
		if _, found := members[name]; !found {
			return fmt.Errorf("%w: %s", errMissing, name)
		}
	}

	for _, member := range members {
		if member.Kind() == jsontext.KindNull {
			return errMissing
		}
	}

	err = json.Unmarshal(data, value, json.RejectUnknownMembers(true))
	if err != nil {
		return fmt.Errorf("doesn't fit its type: %w", err)
	}

	return nil
}

// checked is the check of one type of answer: parse, and then valid.
func checked[T any](valid func(T) bool, required ...string) func([]byte) error {
	return func(data []byte) error {
		var value T

		err := parse(data, &value, required...)
		if err == nil && !valid(value) {
			err = errValue
		}

		return err
	}
}

func within(value, low, high int) bool { return value >= low && value <= high }

func exitCode(value *int) bool { return value == nil || within(*value, 0, maxExitCode) }

func validHealth(health Health) bool { return within(health.UptimeMs, 0, maxInteger) }

func validHello(struct{}) bool { return true }

func validCreated(created ContainerCreated) bool {
	main := created.Applied.Main

	return created.Applied.Exec.Landlock.Valid() && (main == nil || main.Landlock.Valid())
}

func validStarted(Started) bool { return true }

// validHydrated takes a commit with or without a branch, or neither.
func validHydrated(got Hydrated) bool {
	if got.Commit == nil {
		return got.Branch == nil
	}

	branch := got.Branch == nil || *got.Branch != "" && len(*got.Branch) <= maxBranch &&
		!strings.ContainsFunc(*got.Branch, unicode.IsControl)

	return objectForm.MatchString(*got.Commit) && branch
}

func validContainerExit(exit ContainerExit) bool {
	if !exit.Reason.Valid() || !exitCode(exit.Code) ||
		(exit.Reason == ExitReasonLost) != (exit.Code == nil) {
		return false
	}

	started := exit.StartedAtMs == nil || within(*exit.StartedAtMs, 0, maxMillis)

	return started && within(exit.FinishedAtMs, 0, maxMillis)
}

func validTaskExit(exit TaskExit) bool {
	return exitCode(exit.Code) && (exit.Lost != nil && *exit.Lost) == (exit.Code == nil)
}

func validTransfer(status TransferStatus) bool {
	long := func(path string) bool { return len(path) > maxPath }
	nested := status.NestedRepositories

	return within(status.Bytes, 0, MaxPatch) && digestForm.MatchString(status.Sha256) &&
		len(nested) <= maxNested && !slices.ContainsFunc(nested, long) &&
		within(status.IgnoredNewFiles, 0, maxInteger)
}

func validShutdown(result ShutdownResult) bool {
	seen := []SavedDisk{}

	for _, disk := range result.Saved {
		if !disk.Valid() || slices.Contains(seen, disk) {
			return false
		}

		seen = append(seen, disk)
	}

	return len(result.Saved) <= maxSaved
}

func validError(refused Error) bool {
	return len(refused.Reason) <= maxReason && reasonForm.MatchString(refused.Reason) &&
		len([]rune(refused.Message)) <= maxMessageText
}

// checkReport reads one line of the guest's reports of connections.
func checkReport(line []byte) (Connection, error) {
	var got Connection

	err := parse(line, &got, "id", "name", "port")
	if err == nil && !validReport(got) {
		err = errValue
	}

	return got, err
}

// validReport reports whether a connection has an id, a port and a name of the form that the host may look up: a
// host name, or an IP address without a zone.
func validReport(got Connection) bool {
	address, notIP := netip.ParseAddr(got.Name)
	named := hostNameForm.MatchString(got.Name) || (notIP == nil && address.Zone() == "")

	return taskIDForm.MatchString(got.Id) && within(got.Port, 1, math.MaxUint16) &&
		len(got.Name) <= maxHostName && named
}

// event is one line of a task's output, checked and decoded.
type event struct {
	Event

	exit bool
}

// checkEvent reads one line of a task's output. It takes only the members that its type has.
func checkEvent(line []byte) (event, error) {
	var raw TaskEvent

	err := parse(line, &raw, "type")
	if err != nil {
		return event{}, err
	}

	var got event

	got.Type = raw.Type
	valid := false

	switch raw.Type {
	case TaskEventTypeStdout, TaskEventTypeStderr:
		got.Data, valid = piece(raw)
	case TaskEventTypeTruncated:
		got.MissedBytes, valid = missed(raw)
	case TaskEventTypeExit:
		got.Code, got.Lost, valid = ending(raw)
		got.exit = true
	}

	if !valid {
		return event{}, errValue
	}

	return got, nil
}

// piece is the output of an event of stdout or stderr.
func piece(raw TaskEvent) ([]byte, bool) {
	if raw.Data == nil || raw.Code != nil || raw.Lost != nil || raw.MissedBytes != nil {
		return nil, false
	}

	data, err := base64.StdEncoding.Strict().DecodeString(*raw.Data)

	return data, err == nil && len(data) <= maxPiece
}

// missed is the count of a truncated event.
func missed(raw TaskEvent) (int, bool) {
	if raw.MissedBytes == nil || raw.Data != nil || raw.Code != nil || raw.Lost != nil {
		return 0, false
	}

	return *raw.MissedBytes, within(*raw.MissedBytes, 1, maxInteger)
}

// ending is the code of an exit event, or that it's lost.
func ending(raw TaskEvent) (*int, bool, bool) {
	lost := raw.Lost != nil && *raw.Lost
	valid := raw.Data == nil && raw.MissedBytes == nil && exitCode(raw.Code) &&
		lost == (raw.Code == nil)

	return raw.Code, lost, valid
}
