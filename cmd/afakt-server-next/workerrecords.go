// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The records of workers and of their tokens, as the routes call them.

package main

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	workerapi "go.tbhb.dev/afakt/internal/httpapi/worker"
	workersapi "go.tbhb.dev/afakt/internal/httpapi/workers"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	workloadsserver "go.tbhb.dev/afakt/internal/modules/workloads/afaktserver"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
)

// workerJoins is what the server calls of the module of workloads for worker tokens
// and joins.
type workerJoins interface {
	Join(
		ctx context.Context, join workloads.Join, address string,
	) (workloads.WorkerRecord, error)
	Worker(ctx context.Context, workerID string) (workloads.WorkerRecord, error)
	StoredKey(ctx context.Context, workerID string) ([]byte, error)
	CreateToken(ctx context.Context, actor string) (workloads.WorkerToken, error)
	ListTokens(ctx context.Context) ([]workloads.WorkerToken, error)
	DeleteToken(ctx context.Context, actor, tokenID string) error
}

// workerRecords are the records of workers as the routes to join call them.
type workerRecords struct{ joins workerJoins }

// Join uses the token up and creates the worker.
func (r workerRecords) Join(
	ctx context.Context, joining workerapi.Joining,
) (workloads.WorkerRecord, error) {
	var none workloads.WorkerRecord

	key, err := x509.ParsePKIXPublicKey(joining.LastingKey)
	if err != nil {
		return none, fmt.Errorf("read the lasting key: %w", err)
	}

	record, err := r.joins.Join(ctx, workloads.Join{
		TokenID: joining.TokenID, LastingKey: key, Name: joining.Name,
		Version: joining.Version, OS: joining.OS, Architecture: joining.Architecture,
		Hypervisor: joining.Hypervisor,
	}, joining.Address)

	switch {
	case errors.Is(err, workloads.ErrWorkerTokenRefused):
		return none, fmt.Errorf("%w: %w", workerapi.ErrTokenRefused, err)
	case errors.Is(err, workloads.ErrWorkerTokenUsed):
		return none, fmt.Errorf("%w: %w", workerapi.ErrTokenUsed, err)
	case err != nil:
		return none, err
	}

	return record, nil
}

// Worker returns a worker that nobody has removed.
func (r workerRecords) Worker(ctx context.Context, id string) (workloads.WorkerRecord, error) {
	return r.joins.Worker(ctx, id)
}

// LastingKey returns a worker's public key, also of a removed one.
func (r workerRecords) LastingKey(ctx context.Context, id string) ([]byte, error) {
	return r.joins.StoredKey(ctx, id)
}

// actor names the person behind a request on the API socket, as a record keeps it.
func actor(ctx context.Context) string {
	caller, _ := httpserver.CallerFrom(ctx)

	return "uid:" + strconv.Itoa(caller.UID)
}

// workerTokens are the records of worker tokens as their routes call them.
type workerTokens struct {
	joins workerJoins
	open  bool // Whether the server has a worker API.
}

// CreateWorkerToken creates a token, which only a server with a worker API can do.
func (t workerTokens) CreateWorkerToken(ctx context.Context) (workersapi.Token, error) {
	var none workersapi.Token

	if !t.open {
		return none, problemdetails.New(http.StatusConflict, "NoWorkerAPI",
			"the server has no worker API: set server.worker_api_origin and "+
				"server.workload_api_origin, and start it again")
	}

	token, err := t.joins.CreateToken(ctx, actor(ctx))
	if err != nil {
		return none, err
	}

	return tokenView(token), nil
}

// WorkerTokens lists the tokens.
func (t workerTokens) WorkerTokens(ctx context.Context) ([]workersapi.Token, error) {
	tokens, err := t.joins.ListTokens(ctx)
	if err != nil {
		return nil, err
	}

	shown := make([]workersapi.Token, 0, len(tokens))
	for _, token := range tokens {
		shown = append(shown, tokenView(token))
	}

	return shown, nil
}

// DeleteWorkerToken ends a token that nobody has used.
func (t workerTokens) DeleteWorkerToken(ctx context.Context, id string) error {
	err := t.joins.DeleteToken(ctx, actor(ctx), id)

	switch {
	case errors.Is(err, workloads.ErrWorkerTokenNotFound):
		return fmt.Errorf("%w: %w", workersapi.ErrTokenNotFound, err)
	case errors.Is(err, workloads.ErrWorkerTokenUsed):
		return fmt.Errorf("%w: %w", workersapi.ErrTokenUsed, err)
	default:
		return err
	}
}

func tokenView(token workloads.WorkerToken) workersapi.Token {
	return workersapi.Token{
		ID: token.ID, CreatedAt: token.CreatedAt, ExpiresAt: token.ExpiresAt,
		UsedBy: token.WorkerID,
	}
}

// workerDirectory names who removes a worker, for the audit record.
type workerDirectory struct {
	workersapi.Directory

	module *workloadsserver.Module
}

// Remove removes a worker on behalf of the caller of the request.
func (d workerDirectory) Remove(
	ctx context.Context, ref, id string, revision uint64, force bool,
) (workloads.Removal, error) {
	return d.module.RemoveWorker(ctx, actor(ctx), ref, id, revision, force)
}
