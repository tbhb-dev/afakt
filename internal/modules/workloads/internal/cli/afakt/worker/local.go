// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/admin"
)

// local asks the worker on this computer, over the socket in its folder.
type local struct {
	api    *admin.ClientWithResponses
	folder string
}

// dialLocal finds the worker's folder as the worker's program does: dataDir, which is
// --data-dir, or the variable. It sends nothing yet.
func (o Options) dialLocal(dataDir string) (local, error) {
	var none local

	folder := dataDir
	if folder == "" {
		folder = o.Process.Getenv(o.FolderVariable)
	}

	switch {
	case folder == "":
		return none, cli.NewCodeError("worker-folder-required", "Name the worker's folder "+
			"with --data-dir or "+o.FolderVariable+". It's the folder that the worker runs with.")
	case !filepath.IsAbs(folder):
		return none, cli.NewCodeError("worker-folder-not-absolute",
			"--data-dir and "+o.FolderVariable+" take an absolute path.")
	}

	folder = filepath.Clean(folder)

	through, err := o.Worker(folder)
	if err != nil {
		return none, errors.Join(err)
	}

	api, err := admin.NewClientWithResponses(through.URL(), admin.WithHTTPClient(through))
	if err != nil {
		return none, fmt.Errorf("make the client of the worker: %w", err)
	}

	return local{api: api, folder: folder}, nil
}

// Server returns the server that the worker has, and false without one.
func (l local) Server(ctx context.Context) (workloads.WorkerServer, bool, error) {
	var none workloads.WorkerServer

	answer, err := l.api.GetWorkerServerWithResponse(ctx)

	switch {
	case err != nil:
		return none, false, l.failure(err)
	case answer.JSON200 == nil:
		return none, false, unread()
	case answer.JSON200.Server == nil:
		return none, false, nil
	default:
		return serverOf(*answer.JSON200.Server), true, nil
	}
}

// Join gives the worker the pasted string, and returns once the worker has joined.
func (l local) Join(ctx context.Context, text, name string) (workloads.WorkerServer, error) {
	var none workloads.WorkerServer

	answer, err := l.api.JoinServerWithResponse(ctx,
		admin.JoinRequest{JoinString: text, Name: name})

	switch {
	case err != nil:
		return none, l.failure(err)
	case answer.JSON200 == nil:
		return none, unread()
	default:
		return serverOf(*answer.JSON200), nil
	}
}

// Leave makes the worker forget its server, and with newKey its lasting key.
func (l local) Leave(ctx context.Context, newKey bool) error {
	answer, err := l.api.LeaveServerWithResponse(ctx, admin.LeaveRequest{NewKey: newKey})

	switch {
	case err != nil:
		return l.failure(err)
	case answer.StatusCode() != http.StatusNoContent:
		return unread()
	default:
		return nil
	}
}

func serverOf(found admin.WorkerServer) workloads.WorkerServer {
	server := workloads.WorkerServer{
		Address: found.Address, TrustDomain: found.TrustDomain, WorkerID: "",
	}
	if found.WorkerID != nil {
		server.WorkerID = *found.WorkerID
	}

	return server
}

func unread() error {
	return cli.NewCodeError("worker-answer",
		"The worker gave an answer that this afakt can't read.")
}

// failure turns a failed request into the module's error, or into one with a code.
func (l local) failure(err error) error {
	refused, answered := errors.AsType[*sdk.Error](err)

	switch {
	case cli.Interrupted(err):
		return err
	case answered:
		return refusal(refused)
	// Another program may listen there, so nothing was sent.
	case errors.Is(err, os.ErrPermission) || errors.Is(err, errors.ErrUnsupported):
		return cli.NewCodeError("worker-socket-refused", "Nothing was sent, because this "+
			"computer can't say that the socket in "+l.folder+" is your own worker's.")
	case errors.Is(err, sdk.ErrUnreachable):
		return &workloads.NoWorkerError{Folder: l.folder}
	case errors.Is(err, sdk.ErrUnknownResult):
		return cli.NewCodeError("unknown-result", "The worker's answer was lost, so it may "+
			"have done what you asked. Run the command again to see.")
	default:
		return unread() // A decoder's text can quote the answer.
	}
}

// refusal is the module's error for a problem that the worker answered with.
func refusal(refused *sdk.Error) error {
	var join admin.JoinRefusal

	// What doesn't decode leaves the server and the token's ID empty.
	_ = json.Unmarshal(refused.Body, &join)

	code := refused.Problem.Code
	switch code {
	case "WorkerHasServer":
		has := &workloads.WorkerHasServerError{Server: workloads.WorkerServer{
			Address: "", TrustDomain: "", WorkerID: "",
		}}
		if join.Server != nil {
			has.Server = serverOf(*join.Server)
		}

		return has
	case "WorkerTokenUsed":
		used := &workloads.WorkerTokenUsedError{TokenID: ""}
		if join.TokenID != nil {
			used.TokenID = *join.TokenID
		}

		return used
	case "":
		return unread()
	}

	if known, ok := plain()[code]; ok {
		return known
	}

	// Its text has no control characters.
	return cli.NewCodeError("worker-failed", "The worker answered "+refused.Error()+
		". Its log says what failed.")
}

// plain is the module's error for each code whose problem has nothing but the code.
func plain() map[string]error {
	return map[string]error{
		"WrongServer":         workloads.ErrWorkerWrongServer,
		"WorkerTokenEnded":    workloads.ErrWorkerTokenEnded,
		"NameInUse":           workloads.ErrNameInUse,
		"InvalidJoinString":   workloads.ErrInvalidJoinString,
		"KeychainUnavailable": workloads.ErrWorkerKeychain,
		"NoKeyStore":          workloads.ErrWorkerNoKeyStore,
		"ServerUnavailable":   workloads.ErrWorkerServerAway,
	}
}
