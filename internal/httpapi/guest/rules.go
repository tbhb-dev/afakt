// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guest

import (
	"crypto/x509"
	"encoding/pem"
	"errors"
	"math"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// What a request's JSON can't state. The host is trusted, so these keep a mistake of the host out of the guest.
const (
	maxCertificate           = 8192
	maxBundle                = 512 << 20
	maxGraceMs               = 60_000
	sha1Digits, sha256Digits = 40, 64
	hexadecimal              = "0123456789abcdef"
)

var (
	taskIDForm   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	objectIDForm = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
)

var (
	errHold     = errors.New("hold takes no args, working_dir, security.main, tty or stdin")
	errMain     = errors.New("without hold, args, working_dir and security.main are required")
	errTTYStdin = errors.New("tty requires stdin")
	errPath     = errors.New("working_dir isn't a clean path")
	errNUL      = errors.New("a NUL in an argument, a variable or a path")
	errTaskID   = errors.New("tty_size needs a task_id")
	errCA       = errors.New("ca_certificate isn't just one PEM certificate of an authority")
	errID       = errors.New("id isn't a task's id")
	errFormat   = errors.New("format isn't sha1 or sha256")
	errCommit   = errors.New("commit isn't a whole object ID of its format")
	errRange    = errors.New("a number is out of range")
	errSignal   = errors.New("unknown signal")
)

// text, texts and number are what an optional field names, or the zero value without one.
func text(field *string) string {
	if field == nil {
		return ""
	}

	return *field
}

func texts(field *[]string) []string {
	if field == nil {
		return nil
	}

	return *field
}

func number(field *int) int {
	if field == nil {
		return 0
	}

	return *field
}

// size is the size of a checked terminal, or nil.
func size(tty *TtySize) *workloads.GuestSize {
	if tty == nil {
		return nil
	}

	width, height := tty.Width, tty.Height
	if width < 1 || width > math.MaxUint16 || height < 1 || height > math.MaxUint16 {
		return nil
	}

	return &workloads.GuestSize{Width: uint16(width), Height: uint16(height)}
}

func checkSize(tty TtySize) error {
	if size(&tty) == nil {
		return invalid(errRange)
	}

	return nil
}

func checkClock(params Clock) error {
	_, err := time.Parse(time.RFC3339Nano, params.Now)
	if err != nil {
		return invalid(err)
	}

	return nil
}

func checkContainer(params ContainerCreate) error {
	err := checkMain(params)
	if err != nil {
		return err
	}

	dir := text(params.WorkingDir)
	if params.WorkingDir != nil && path.Clean(dir) != dir {
		return invalid(errPath)
	}

	if params.CaCertificate != nil && !authority(*params.CaCertificate) {
		return invalid(errCA)
	}

	return noNUL(texts(params.Args), texts(params.ImageEnv), texts(params.Env), []string{dir})
}

func checkMain(params ContainerCreate) error {
	parts := []bool{params.Args != nil, params.WorkingDir != nil, params.Security.Main != nil}

	switch {
	case params.Hold && (slices.Contains(parts, true) || params.Tty || params.Stdin):
		return invalid(errHold)
	case !params.Hold && slices.Contains(parts, false):
		return invalid(errMain)
	case params.Tty && !params.Stdin:
		return invalid(errTTYStdin)
	}

	return nil
}

// authority reports whether text is just one PEM certificate of an authority.
func authority(certificate string) bool {
	block, _ := pem.Decode([]byte(certificate))
	if block == nil || len(certificate) > maxCertificate {
		return false
	}

	only := pem.Block{Type: "CERTIFICATE", Headers: nil, Bytes: block.Bytes}
	if string(pem.EncodeToMemory(&only)) != certificate {
		return false
	}

	parsed, err := x509.ParseCertificate(block.Bytes)

	return err == nil && parsed != nil && parsed.IsCA
}

func checkStart(params ContainerStart) error {
	if params.TtySize == nil {
		return nil
	}

	if params.TaskId == nil {
		return invalid(errTaskID)
	}

	return checkSize(*params.TtySize)
}

func checkExec(params Exec) error {
	if !taskIDForm.MatchString(params.Id) {
		return invalid(errID)
	}

	if params.TtySize != nil {
		err := checkSize(*params.TtySize)
		if err != nil {
			return err
		}
	}

	return noNUL(
		params.Command.Args, texts(params.Command.Env), []string{text(params.Command.Dir)},
	)
}

func checkSignal(params Signal) error {
	if !params.Signal.Valid() {
		return invalid(errSignal)
	}

	return nil
}

func checkShutdown(params Shutdown) error {
	if grace := number(params.GraceMs); grace < 0 || grace > maxGraceMs {
		return invalid(errRange)
	}

	return nil
}

func checkCheckout(params CheckoutParams) error {
	digits := map[ObjectFormat]int{
		ObjectFormatSha1: sha1Digits, ObjectFormatSha256: sha256Digits,
	}[params.Format]

	switch {
	case !taskIDForm.MatchString(params.Id):
		return invalid(errID)
	case digits == 0:
		return invalid(errFormat)
	case len(params.Commit) != digits || strings.Trim(params.Commit, hexadecimal) != "":
		return invalid(errCommit)
	case params.Size < 1 || params.Size > maxBundle:
		return invalid(errRange)
	}

	return nil
}

func checkDiff(params Diff) error {
	switch {
	case !taskIDForm.MatchString(params.Id):
		return invalid(errID)
	case !objectIDForm.MatchString(params.From):
		return invalid(errCommit)
	}

	return nil
}

func noNUL(lists ...[]string) error {
	nul := func(value string) bool { return strings.ContainsRune(value, 0) }
	if slices.ContainsFunc(slices.Concat(lists...), nul) {
		return invalid(errNUL)
	}

	return nil
}
