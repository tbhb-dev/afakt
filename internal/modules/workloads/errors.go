// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"errors"
	"fmt"
	"strings"
)

// Error is a comparable failure of a provider or of an image pull.
type Error string

func (e Error) Error() string { return string(e) }

// VMProvider errors.
const (
	ErrStopped     Error = "workload stopped"
	ErrUnsupported Error = "unsupported workload operation"
	ErrImage       Error = "workload image not ready" // A launch couldn't fetch or make it.
	ErrUnsaved     Error = "guest stopped before it saved its disks: unwritten data is lost"
	ErrFilesLeft   Error = "workload stopped, but not all its files were deleted"
	// ErrNoScope says why a Linux worker takes no workload, and what to do about it.
	ErrNoScope Error = "no scope from a systemd user manager: run the worker as a systemd user service, with linger on"
	// ErrNoBreakaway says why a Windows worker takes no workload, and what to do about it.
	ErrNoBreakaway Error = "the worker's job object allows no breakaway, so a workload would end " +
		"with it: start the worker from outside that job"
	// ErrManaged marks a workload from the server. A named worker keeps those,
	// and no command for local workloads touches them.
	ErrManaged Error = "it's a workload from the server, so --local commands don't reach it"
	// ErrNotCheckedOut marks a workload that ended without a checkout of its repository.
	ErrNotCheckedOut Error = "the repository wasn't checked out, so the command didn't start"
)

// ErrWorkloadNotFound also covers a workload outside the caller's project.
const ErrWorkloadNotFound Error = "no such workload"

// ErrWorkerPlatform means that this platform doesn't support a named worker.
const ErrWorkerPlatform Error = "this platform doesn't support a named worker"

// ErrWorkerNoLaunches means that a named worker reports to its server, but takes
// no launches.
const ErrWorkerNoLaunches Error = "named workers on Linux report, but take no launches yet"

// ErrNoRepository means that a launch has no repository, or none anymore.
const ErrNoRepository Error = "the launch has no repository"

// ErrNoImageToken means that no checked secret can read afakt's private image.
const ErrNoImageToken Error = "image-token-missing"

// The kinds of an ImageError.
const (
	ErrImageNotFound Error = "image-not-found"
	ErrImageRefused  Error = "image-token-refused"
	ErrImageUnsigned Error = "image-not-signed"
	ErrImagePull     Error = "image-pull-failed"
	// ErrImageUnreachable means that the registry gave no answer in time, and the image isn't
	// in the server's cache.
	ErrImageUnreachable Error = "image-registry-unreachable"
)

// ImageError says why a pull failed. A log can have all of it, so whoever makes one
// uses only the errors above and fixed words.
type ImageError struct {
	Kind   error  // One of the errors above.
	Reason string // In afakt's own words, or "". Never text from a vendor, or an address.
}

func (e *ImageError) Error() string {
	if e.Reason == "" {
		return e.Kind.Error()
	}

	return e.Kind.Error() + ": " + e.Reason
}

func (e *ImageError) Unwrap() error { return e.Kind }

// ErrImageProcessor means that an image has no build for the processor of any worker.
const ErrImageProcessor Error = "image-for-other-processor"

// ProcessorError says which processors an image and the workers have. It wraps
// [ErrImageProcessor].
type ProcessorError struct {
	Image   []string // The ones that the image has a linux build for.
	Workers []string
}

func (e *ProcessorError) Error() string {
	image := "no linux build"
	if len(e.Image) > 0 {
		image = strings.Join(e.Image, " and ")
	}

	return "the image has " + image + ", and the workers have " + strings.Join(e.Workers, " and ")
}

// Unwrap makes the error an [ErrImageProcessor].
func (e *ProcessorError) Unwrap() error { return ErrImageProcessor }

// RefusedImageError says why the server makes no workload from an image. It has only the
// reference, which the person gave, the names of processors, and fixed words.
type RefusedImageError struct {
	Image string
	Cause error // An [ImageError], or a [ProcessorError].
}

func (e *RefusedImageError) Error() string { return e.Image + ": " + e.Cause.Error() }

// Unwrap returns the cause.
func (e *RefusedImageError) Unwrap() error { return e.Cause }

// ErrPrivateTarget reports a value that isn't a plain private IPv4 address
// and nonzero port.
const ErrPrivateTarget Error = "needs a private IPv4 address (10.0.0.0/8, 172.16.0.0/12, " +
	"or 192.168.0.0/16) and a port, such as 10.0.0.5:5432"

// The errors of stored content. Each text is the code of the API's answer.
const (
	ErrContentTooLarge         Error = "content-too-large"
	ErrContentSize             Error = "content-size-mismatch"
	ErrContentDigest           Error = "content-digest-mismatch"
	ErrContentBusy             Error = "content-writes-busy"
	ErrContentStoreFull        Error = "content-store-full"
	ErrContentStoreUnavailable Error = "content-store-unavailable"
	ErrContentDamaged          Error = "content-damaged"
	// ErrContentNotAvailable means that nothing can refer to the content.
	ErrContentNotAvailable Error = "content-not-available"
	// ErrInvalidContentHold means that a content hold's owner is empty, invalid UTF-8,
	// contains a NUL byte, or exceeds the maximum length.
	ErrInvalidContentHold Error = "invalid-content-hold"
	// ErrInputRefused means that the sender doesn't hold the claim of an instance
	// that still runs.
	ErrInputRefused Error = "input-not-accepted"
	// ErrNoInput means that the instance has no input.
	ErrNoInput Error = "no-input"
)

// The errors of an output part.
const (
	// ErrOutputRefused means that the sender doesn't hold this instance's claim.
	ErrOutputRefused Error = "output-not-accepted"
	// ErrOutputConflict means that the offset leaves a gap, or has other bytes.
	ErrOutputConflict Error = "output-conflict"
)

// The errors of a workspace patch.
const (
	// ErrPatchRefused means that the sender doesn't hold this instance's claim.
	ErrPatchRefused Error = "patch-not-accepted"
	// ErrPatchConflict means that the instance already has a patch with another digest.
	ErrPatchConflict Error = "patch-conflict"
	// ErrNoPatch means that the instance has no stored patch.
	ErrNoPatch Error = "no-patch"
)

// ErrOutputOffset means that a read starts behind what's stored of the stream.
const ErrOutputOffset Error = "output-offset-past-end"

// ErrWorkerNotFound means that no worker has this name or ID, or that somebody removed it.
var ErrWorkerNotFound = errors.New("worker not found")

// ErrWorkerTokenNotFound means that no worker token has this ID.
var ErrWorkerTokenNotFound = errors.New("worker token not found")

// ErrWorkerTokenRefused means that nobody can join with this token: it has
// ended, somebody has deleted it, or there never was one.
var ErrWorkerTokenRefused = errors.New("worker token refused")

// ErrWorkerTokenUsed means that a worker has joined with the token already.
var ErrWorkerTokenUsed = errors.New("worker token used")

// WorkerTokenUsedError says which token somebody has used.
type WorkerTokenUsedError struct{ TokenID string }

func (e *WorkerTokenUsedError) Error() string {
	return fmt.Sprintf("%s: %s", ErrWorkerTokenUsed, e.TokenID)
}

// Unwrap makes the error an [ErrWorkerTokenUsed].
func (e *WorkerTokenUsedError) Unwrap() error { return ErrWorkerTokenUsed }

// ErrStale means that the worker with this ID isn't at this revision.
var ErrStale = errors.New("worker changed")

// ErrRemoved means that somebody removed the worker with this ID. It never comes back.
var ErrRemoved = errors.New("worker removed")

// ErrInvalidLabel means that a person can't make this change to any worker.
var ErrInvalidLabel = errors.New("invalid label change")

// ErrNoLabel means that a change replaces or removes a label that the worker lacks.
var ErrNoLabel = errors.New("no such label")

// ErrTooManyLabels means that the changes leave more labels than a worker may have.
var ErrTooManyLabels = errors.New("too many labels")

// ErrImageNotResolved means that nobody has looked up the digest of the instance's
// image, so no worker may boot it.
var ErrImageNotResolved = errors.New("the instance's image has no digest")

// ErrHasWorkloads means that the server still has workloads on the worker.
var ErrHasWorkloads = errors.New("the worker still has workloads")

// HasWorkloadsError refuses to remove a worker that the server still has
// workloads on.
type HasWorkloadsError struct{ Held Held }

func (e *HasWorkloadsError) Error() string {
	return fmt.Sprintf("%s: %d", ErrHasWorkloads, e.Held.Total)
}

// Unwrap makes the error an [ErrHasWorkloads].
func (e *HasWorkloadsError) Unwrap() error { return ErrHasWorkloads }

// ErrClaimRefused means that the sender doesn't hold the claim of this instance.
var ErrClaimRefused = errors.New("the worker doesn't hold this instance's claim")

// Errors that a caller can correct when creating a workload.
const (
	ErrInvalidWorkload         Error = "invalid workload specification or create request"
	ErrWorkloadNameInUse       Error = "workload name in use"
	ErrWorkloadRequestConflict Error = "workload request key already used with different values"
)

// ErrCredentialsUnavailable means that the server couldn't resolve an instance's credentials.
var ErrCredentialsUnavailable = errors.New("workload credentials unavailable")

// ErrNameInUse means that another worker has this name.
var ErrNameInUse = errors.New("worker name in use")

// RefusalError is the server's final answer that it takes no message about an instance
// from this worker.
type RefusalError struct {
	// Answer is the server's code for it, such as not-found.
	Answer string
}

func (r RefusalError) Error() string { return "the server refused it for good: " + r.Answer }

// PreparationError says why a worker couldn't prepare an instance, as one of the
// reasons of a [Refusal].
type PreparationError struct {
	Reason string
	Cause  error
}

func (e PreparationError) Error() string { return e.Reason + ": " + e.Cause.Error() }

// Unwrap returns what went wrong.
func (e PreparationError) Unwrap() error { return e.Cause }

// The errors of the server's answers about the tokens of an instance.
var (
	// ErrRunSuperseded means that a newer run of this worker has reported.
	ErrRunSuperseded = errors.New("a newer run of the worker has reported")
	// ErrInstanceEnded means that an instance that this worker had claimed has
	// ended, so the worker has to end its machine. It's also the cause of a
	// request's context that ended with its instance.
	ErrInstanceEnded = errors.New("the instance has ended")
	// ErrInstanceNotCurrent means that a workload and a number name no instance
	// whose tokens still count.
	ErrInstanceNotCurrent = errors.New("this isn't the workload's current instance")
)
