// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

// WorkerSocket is the name of the Unix socket of a worker's local API, in the worker's folder.
const WorkerSocket = "worker.sock"

// WorkerServer is the server that a worker has joined, as the worker knows it.
type WorkerServer struct {
	Address     string // https://HOST or https://HOST:PORT.
	TrustDomain string
	WorkerID    string // The ID that the server gave the worker, or empty before that.
}

// Why a worker's join can fail, besides [ErrInvalidJoinString] and [ErrNameInUse].
const (
	ErrWorkerHasServer   Error = "the worker has a server already"
	ErrWorkerWrongServer Error = "the server isn't the one of the string"
	ErrWorkerTokenUsed   Error = "another worker has used the token"
	ErrWorkerTokenEnded  Error = "the token has ended"
	ErrWorkerKeychain    Error = "the keychain doesn't answer"
	ErrWorkerServerAway  Error = "the server doesn't answer"
)

// WorkerHasServerError refuses a join, because the worker keeps the server that it has.
type WorkerHasServerError struct{ Server WorkerServer }

func (e *WorkerHasServerError) Error() string { return string(ErrWorkerHasServer) }

// Unwrap makes the error an [ErrWorkerHasServer].
func (e *WorkerHasServerError) Unwrap() error { return ErrWorkerHasServer }

// WorkerTokenUsedError refuses a join with a token that another worker has used.
type WorkerTokenUsedError struct{ TokenID string }

func (e *WorkerTokenUsedError) Error() string { return string(ErrWorkerTokenUsed) }

// Unwrap makes the error an [ErrWorkerTokenUsed].
func (e *WorkerTokenUsedError) Unwrap() error { return ErrWorkerTokenUsed }

// NoWorkerError means that no worker answers on the socket in its folder.
type NoWorkerError struct{ Folder string }

func (e *NoWorkerError) Error() string { return "no worker runs with the folder " + e.Folder }
