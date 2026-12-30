// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"errors"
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
	test reporter, projectID string, wanted forge.NewRepository,
) (forge.Repository, error) {
	test.Helper()

	return env.first.repositories.Add(test.Context(), projectID, wanted)
}

func checkAdd(t *testing.T, env world) {
	t.Helper()

	project := env.projects.add()
	connection, installation := env.first.installed(t, forgeAddress, "1", forge.InstallationActive)

	added, err := env.add(t, project, newRepository("HTTPS://Forge.Test:443/", "1", "10"))
	// The repository's own address has the forge's address in its one spelling.
	must(t, err)
	checkAdded(t, added, project, connection, installation)
	env.first.wantRows(t, "1 1 1 1 4 4")
	env.first.wantRevision(t, forge.IntegrationKind, added.IntegrationID, 1,
		byOperator(project, map[string]string{
			"forgeConnectionID": connection.ID, "forgeInstallationID": installation.ID,
		}))
	env.first.wantRevision(t, forge.RepositoryKind, added.ID, 1,
		byOperator(project, map[string]string{
			"integrationID": added.IntegrationID, "externalID": "10",
			"name": repoName, "address": added.Address,
		}))
	env.first.wantEvents(t, project, forge.IntegrationKind, added.IntegrationID, "1")
	env.first.wantEvents(t, project, forge.RepositoryKind, added.ID, "1")
	checkFound(t, env, added)

	// A second repository of the installation has the same integration.
	next, err := env.add(t, project, newRepository(forgeAddress, "1", "11"))
	must(t, err)

	if next.IntegrationID != added.IntegrationID || next.Installation != added.Installation {
		t.Errorf("second repository %+v, want the integration of %+v", next, added)
	}

	env.first.wantRows(t, "1 1 1 2 5 5")

	// A removed installation stays, and so do its repositories.
	env.first.installed(t, forgeAddress, "1", forge.InstallationRemoved)

	found, err := env.first.repositories.Find(t.Context(), forgeAddress, "10")
	must(t, err)

	if found.Installation.State != forge.InstallationRemoved {
		t.Errorf("found %+v, want a removed installation", found)
	}
}

func checkAdded(
	t *testing.T, added forge.Repository, projectID string,
	connection forge.Connection, installation forge.Installation,
) {
	t.Helper()

	if added.ProjectID != projectID || added.Revision != 1 || added.DefaultBranch != "" ||
		added.Connection != connection || added.Installation != installation ||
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

	first, second := env.projects.add(), env.projects.add()
	env.first.installed(t, forgeAddress, "1", forge.InstallationActive)
	env.first.installed(t, forgeAddress, "2", forge.InstallationActive)
	env.first.installed(t, forgeAddress, "3", forge.InstallationRemoved)
	_, err := env.add(t, first, newRepository(forgeAddress, "1", "10"))
	must(t, err)

	free := newRepository(forgeAddress, "2", "12")
	before := env.first.rows(t)

	for _, attempt := range []refusal{
		// The integration would be new.
		{second, newRepository("https://Forge.test", "2", "10"), forge.TakenError{SameProject: false}},
		{first, newRepository(forgeAddress, "2", "10"), forge.TakenError{SameProject: true}},
		{first, newRepository(forgeAddress, "9", "12"), forge.ErrInstallationUnknown},
		{first, newRepository("https://new.test", "1", "12"), forge.ErrInstallationUnknown},
		{first, newRepository(forgeAddress, "3", "12"), forge.ErrInstallationRemoved},
		{first, newRepository(forgeAddress, "2", "012"), forge.ErrInvalid},
		{"project_missing", free, forge.ErrProjectNotFound},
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

	project := env.projects.add()
	env.first.installed(t, forgeAddress, "1", forge.InstallationActive)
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
