// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package guestrules checks what the schemas of the guest's messages can't
// state. The guest and the host both use it, after the typed decode.
package guestrules

import (
	"crypto/sha1" //nolint:gosec // Only the length of its object IDs.
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"path"
	"regexp"
	"slices"
	"strings"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/support/wire"
)

const (
	// maxCertificate is the schema's limit on ca_certificate. The validator would
	// quote a longer one.
	maxCertificate = 8192
	// maxBundle is the schema's limit on the size of a checkout's bundle.
	maxBundle = 512 << 20
)

// taskID is the schema's pattern of a task's id, which also names files.
var taskID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

var (
	errTarget = errors.New("signal names one of container and task_id")
	errHold   = errors.New("hold takes no args, working_dir, security.main, tty or stdin")
	errMain   = errors.New("without hold, args, working_dir and security.main are required")
	errPath   = errors.New("working_dir isn't a clean path")
	errNUL    = errors.New("a NUL in an argument, a variable or a path")
	errTaskID = errors.New("tty_size and tunnel need a task_id")
	errTunnel = errors.New("tunnel has one id for both streams")
	errCode   = errors.New("code is absent for lost, and required otherwise")
	errStatus = errors.New("truncated has only missed_bytes")
	errNoMiss = errors.New("exit has no missed_bytes")
	errCA     = errors.New("ca_certificate isn't just one PEM certificate of an authority")
	errID     = errors.New("id isn't a task's id")
	errFormat = errors.New("format isn't sha1 or sha256")
	errCommit = errors.New("commit isn't a whole object ID of its format")
	errSize   = errors.New("size is out of range")
)

var errTtyStdin = errors.New("tty requires stdin")

// Signal checks that params names one thing to signal. It returns
// wire.ErrInvalid otherwise, as all the checks of this package do.
func Signal(params guestv1.SignalParams) error {
	if (params.Container == nil) == (params.TaskId == nil) {
		return invalid(errTarget)
	}

	return nil
}

// ContainerCreate checks that hold goes without a main process, and that the
// main process is complete otherwise. It also checks that no private key can be
// in ca_certificate. No error quotes that.
func ContainerCreate(params guestv1.ContainerCreateParams) error {
	err := mainProcess(params)
	if err != nil {
		return err
	}

	dir := value(params.WorkingDir)
	if params.WorkingDir != nil && path.Clean(dir) != dir {
		return invalid(errPath)
	}

	if params.CaCertificate != nil && !authority(*params.CaCertificate) {
		return invalid(errCA)
	}

	return noNUL(value(params.Args), value(params.ImageEnv), value(params.Env), []string{dir})
}

// authority reports whether text is exactly one certificate of an authority.
// Decode skips what's in front of a block, so the comparison finds that, as well
// as headers and anything behind the block.
func authority(text string) bool {
	block, _ := pem.Decode([]byte(text))
	if block == nil || len(text) > maxCertificate {
		return false
	}

	only := pem.Block{Type: "CERTIFICATE", Headers: nil, Bytes: block.Bytes}
	if string(pem.EncodeToMemory(&only)) != text {
		return false
	}

	certificate, err := x509.ParseCertificate(block.Bytes)

	return err == nil && certificate != nil && certificate.IsCA
}

func mainProcess(params guestv1.ContainerCreateParams) error {
	parts := []bool{params.Args != nil, params.WorkingDir != nil, params.Security.Main != nil}

	if params.Hold {
		if slices.Contains(parts, true) || params.Tty || params.Stdin {
			return invalid(errHold)
		}

		return nil
	}

	if slices.Contains(parts, false) {
		return invalid(errMain)
	}

	if params.Tty && !params.Stdin {
		return invalid(errTtyStdin)
	}

	return nil
}

// ContainerStart checks that only a task has a terminal size and streams.
func ContainerStart(params guestv1.ContainerStartParams) error {
	if params.TaskId == nil && (params.TtySize != nil || params.Tunnel != nil) {
		return invalid(errTaskID)
	}

	return tunnel(params.Tunnel)
}

// ContainerExited checks that only a lost container has no exit code.
func ContainerExited(params guestv1.ContainerExitedParams) error {
	if (params.Reason == guestv1.ExitReasonLost) != (params.Code == nil) {
		return invalid(errCode)
	}

	return nil
}

// Exec checks the command and its streams.
func Exec(params guestv1.ExecParams) error {
	err := tunnel(params.Tunnel)
	if err != nil {
		return err
	}

	return noNUL(
		params.Command.Args,
		value(params.Command.Env),
		[]string{value(params.Command.Dir)},
	)
}

// WorkspaceCheckout checks the limits of each field, which a guest has no schema
// validator for. A missing one has its zero value, which is refused too.
func WorkspaceCheckout(params guestv1.WorkspaceCheckoutParams) error {
	// Two hexadecimal digits for each byte of the format's hash.
	digits := map[guestv1.ObjectFormat]int{
		guestv1.ObjectFormatSha1:   2 * sha1.Size,
		guestv1.ObjectFormatSha256: 2 * sha256.Size,
	}[params.Format]

	switch {
	case !taskID.MatchString(params.Id):
		return invalid(errID)
	case digits == 0:
		return invalid(errFormat)
	case len(params.Commit) != digits || strings.Trim(params.Commit, "0123456789abcdef") != "":
		return invalid(errCommit)
	case params.Size < 1 || params.Size > maxBundle:
		return invalid(errSize)
	}

	return tunnel(&params.Tunnel)
}

// Attach checks the streams.
func Attach(params guestv1.AttachParams) error {
	return tunnel(&params.Tunnel)
}

// ExecStatus checks that the fields are those of the status's type.
func ExecStatus(status guestv1.ExecStatus) error {
	if status.Type == guestv1.ExecStatusTypeTruncated {
		if status.MissedBytes == nil || status.Code != nil || status.Lost != nil {
			return invalid(errStatus)
		}

		return nil
	}

	if status.MissedBytes != nil {
		return invalid(errNoMiss)
	}

	if value(status.Lost) != (status.Code == nil) {
		return invalid(errCode)
	}

	return nil
}

func tunnel(streams *guestv1.ExecTunnel) error {
	if streams != nil && streams.Id == streams.InputId {
		return invalid(errTunnel)
	}

	return nil
}

func noNUL(lists ...[]string) error {
	nul := func(text string) bool { return strings.ContainsRune(text, 0) }
	if slices.ContainsFunc(slices.Concat(lists...), nul) {
		return invalid(errNUL)
	}

	return nil
}

func invalid(err error) error {
	return wire.Invalid(err)
}

//nolint:ireturn // The field's own type.
func value[T any](field *T) T {
	if field == nil {
		var zero T

		return zero
	}

	return *field
}
