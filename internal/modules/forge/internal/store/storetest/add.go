// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"errors"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/forge"
	"go.tbhb.dev/afakt/internal/platform/history"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// byOperator is a revision that the operator writes, of a project's record.
func byOperator(projectID string, fields map[string]string) stored {
	return stored{Project: projectID, Actor: string(history.Operator), Fields: fields}
}

// add adds a repository through the first server.
func (env world) add(
	test reporter, projectRef string, wanted forge.NewRepository,
) (forge.Repository, error) {
	test.Helper()

	return env.first.repositories.Add(test.Context(), projectRef, wanted)
}

func checkAdd(t *testing.T, env world) {
	t.Helper()

	project := env.projects.add()
	provider, connection := env.first.saveConnection(t, forgeAddress, "1", forge.ConnectionActive)

	added, err := env.add(t, project.Name, newRepository("HTTPS://Forge.Test:443/", "1", "10"))
	// The repository's own address has the forge's address in its one spelling.
	must(t, err)
	checkAdded(t, added, project.ID, provider, connection)
	env.first.wantRows(t, "1 1 1 1 4 4")
	env.first.wantRevision(t, forge.IntegrationKind, added.IntegrationID, 1,
		byOperator(project.ID, map[string]string{
			"forgeProviderID": provider.ID, "forgeConnectionID": connection.ID,
		}))
	env.first.wantRevision(t, forge.RepositoryKind, added.ID, 1,
		byOperator(project.ID, map[string]string{
			"integrationID": added.IntegrationID, fieldExternalID: "10",
			"name": repoName, "address": added.Address,
		}))
	env.first.wantEvents(t, project.ID, forge.IntegrationKind, added.IntegrationID, "1")
	env.first.wantEvents(t, project.ID, forge.RepositoryKind, added.ID, "1")
	checkFound(t, env, added)

	// A second repository of the connection has the same integration.
	next, err := env.add(t, project.ID, newRepository(forgeAddress, "1", "11"))
	must(t, err)

	if next.IntegrationID != added.IntegrationID || next.Connection != added.Connection {
		t.Errorf("second repository %+v, want the integration of %+v", next, added)
	}

	env.first.wantRows(t, "1 1 1 2 5 5")

	// A removed connection stays, and so do its repositories.
	env.first.saveConnection(t, forgeAddress, "1", forge.ConnectionRemoved)

	found, err := env.first.repositories.Find(t.Context(), forgeAddress, "10")
	must(t, err)

	if found.Connection.State != forge.ConnectionRemoved {
		t.Errorf("found %+v, want a removed connection", found)
	}
}

func checkAdded(
	t *testing.T, added forge.Repository, projectID string,
	provider forge.Provider, connection forge.Connection,
) {
	t.Helper()

	if added.ProjectID != projectID || added.Revision != 1 || added.DefaultBranch != "" ||
		added.Provider != provider || added.Connection != connection ||
		added.Address != forgeAddress+"/owner/repo" || added.ExternalID != "10" ||
		added.Name != repoName || !added.CreatedAt.Equal(added.UpdatedAt) {
		t.Errorf("added %+v", added)
	}
}

func checkFound(t *testing.T, env world, added forge.Repository) {
	t.Helper()

	for _, spelling := range []string{forgeAddress, "https://FORGE.TEST:443/"} {
		found, err := env.second.repositories.Find(t.Context(), spelling, "10")
		if err != nil || found != added {
			t.Errorf("found %+v, %v, want %+v", found, err, added)
		}
	}

	_, err := env.first.repositories.Find(t.Context(), forgeAddress, "11")
	wantError(t, err, forge.ErrRepositoryNotFound)
	_, err = env.first.repositories.Find(t.Context(), "http://forge.test", "10")
	wantError(t, err, forge.ErrInvalid)
}

var errProjects = errors.New("the projects are away")

// refusal is an add that has to fail.
type refusal struct {
	project string
	add     forge.NewRepository
	want    error
}

func checkRefusedAdds(t *testing.T, env world) {
	t.Helper()

	first, second := env.projects.add().ID, env.projects.add().ID
	env.first.saveConnection(t, forgeAddress, "1", forge.ConnectionActive)
	env.first.saveConnection(t, forgeAddress, "2", forge.ConnectionActive)
	env.first.saveConnection(t, forgeAddress, "3", forge.ConnectionRemoved)
	_, err := env.add(t, first, newRepository(forgeAddress, "1", "10"))
	must(t, err)

	free := newRepository(forgeAddress, "2", "12")
	before := env.first.rows(t)

	for _, attempt := range []refusal{
		// The integration would be new.
		{second, newRepository("https://Forge.test", "2", "10"), forge.TakenError{SameProject: false}},
		{first, newRepository(forgeAddress, "2", "10"), forge.TakenError{SameProject: true}},
		{first, newRepository(forgeAddress, "9", "12"), forge.ErrConnectionUnknown},
		{first, newRepository("https://new.test", "1", "12"), forge.ErrConnectionUnknown},
		{first, newRepository(forgeAddress, "3", "12"), forge.ErrConnectionRemoved},
		{first, newRepository(forgeAddress, "2", "012"), forge.ErrInvalid},
		{"project_missing", free, forge.ErrProjectNotFound},
		{strings.TrimPrefix(first, "project_"), free, forge.ErrProjectNotFound},
		{typeid.New("project", time.Now(), idbytes.New()), free, forge.ErrProjectNotFound},
	} {
		_, err = env.add(t, attempt.project, attempt.add)
		wantError(t, err, attempt.want)

		if taken, ok := errors.AsType[forge.TakenError](err); ok {
			wantError(t, taken, forge.ErrRepositoryTaken)
		}
	}

	env.projects.failure = errProjects
	_, err = env.add(t, first, free)
	wantError(t, err, errProjects)

	env.first.wantRows(t, before)
}

// checkRefusedAddEvents makes the event of each record of an add fail in turn.
func checkRefusedAddEvents(t *testing.T, env world) {
	t.Helper()

	project := env.projects.add().ID
	env.first.saveConnection(t, forgeAddress, "1", forge.ConnectionActive)
	before := env.first.rows(t)
	wanted := newRepository(forgeAddress, "1", "10")

	for _, kind := range []history.Kind{forge.IntegrationKind, forge.RepositoryKind} {
		allow := env.first.refuseEvents(t, env.postgres, kind)
		_, err := env.add(t, project, wanted)
		wantText(t, err, "no outbox today")
		env.first.wantRows(t, before)
		allow()
	}

	_, err := env.add(t, project, wanted)
	must(t, err)
}
