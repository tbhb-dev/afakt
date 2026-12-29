// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverapi

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/domain/worker"
)

const workersPath = "/api/v1/workers"

// Workers returns the workers that nobody has removed, by name.
func (c *Client) Workers(ctx context.Context) ([]serverv1.Worker, error) {
	var list serverv1.WorkerList

	ask := call{http.MethodGet, workersPath, nil, shortLimit, maxList, false}
	err := c.do(ctx, ask, &list)

	return list.Workers, err
}

// Worker returns the worker with this name or ID, and its ETag. It refuses an answer
// whose tag is missing, weak, or belongs to another ID, so that no change goes out with
// such a tag.
func (c *Client) Worker(ctx context.Context, ref string) (serverv1.Worker, string, error) {
	var found serverv1.Worker

	ask := call{http.MethodGet, workerPath(ref), nil, shortLimit, maxAnswer, false}

	header, err := c.exchange(ctx, ask, "", &found)
	if err != nil {
		return serverv1.Worker{}, "", err
	}

	tag := header.Get("ETag")
	if !tagOf(tag, found.Id) {
		return serverv1.Worker{}, "", coded("server-error", "The afakt server answered "+
			"without a usable ETag for the worker, so nothing was changed.")
	}

	return found, tag, nil
}

// DeleteWorker removes the worker with this ID if its ETag is still tag. With force,
// the server marks its workloads as lost, which the answer lists.
func (c *Client) DeleteWorker(
	ctx context.Context, identifier, tag string, force bool,
) (serverv1.WorkerRemoval, error) {
	path := workerPath(identifier)
	if force {
		path += "?force=true"
	}

	var removed serverv1.WorkerRemoval

	ask := call{http.MethodDelete, path, nil, shortLimit, maxAnswer, true}
	_, err := c.exchange(ctx, ask, tag, &removed)

	if err == nil && removed.Id != identifier {
		err = coded("server-error", "The afakt server's answer to the removal is about "+
			"another worker. Check with: afakt worker list")
	}

	return removed, err
}

// hasWorkloads turns the list of a refused removal into the domain's error.
func hasWorkloads(list serverv1.WorkerWorkloads) error {
	held := worker.Held{Total: list.Total, Workloads: nil}

	for _, item := range list.Items {
		name := ""

		if item.Name != nil {
			name = *item.Name
		}

		held.Workloads = append(held.Workloads, worker.HeldWorkload{
			ID: item.Id, Name: name, State: string(item.State),
		})
	}

	return &worker.HasWorkloadsError{Held: held}
}

func workerPath(ref string) string { return workersPath + "/" + url.PathEscape(ref) }

// tagOf reports whether tag is a strong tag of the ID identifier, as the server writes it.
func tagOf(tag, identifier string) bool {
	text, quoted := strings.CutPrefix(tag, `"`)
	text, closed := strings.CutSuffix(text, `"`)
	given, revision, _ := strings.Cut(text, ":")
	_, err := strconv.ParseUint(revision, 10, 64)

	return quoted && closed && identifier != "" && given == identifier && err == nil
}
