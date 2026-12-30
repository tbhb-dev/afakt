// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/projects"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

func (w world) create(test reporter, name string) projects.Project {
	test.Helper()

	record, err := w.first.store.CreateProject(test.Context(), name, operator())
	must(test, err)

	return record
}

// wantFields checks the changed fields of one revision of a project.
func (w world) wantFields(t *testing.T, record projects.Project, want string) {
	t.Helper()

	key, err := w.first.handle.ID("project", record.ID)
	must(t, err)

	query := "SELECT changed_fields FROM record_revisions WHERE record_id='" + key +
		"' ORDER BY revision DESC LIMIT 1"

	if got := strings.ReplaceAll(w.first.text(t, query), " ", ""); got != want {
		t.Errorf("changed fields %s, want %s", got, want)
	}
}

func checkCreate(t *testing.T, env world) {
	t.Helper()

	must(t, env.first.store.EnsureDefaultProject(t.Context()))

	// A name that looks like the default project's ID is a name.
	lookalike := strings.TrimPrefix(projects.DefaultID, "project_")
	created := map[string]projects.Project{defaultName: env.read(t, defaultName)}

	for _, name := range []string{"ab", "a0", lookalike, "a-b"} {
		created[name] = env.create(t, name)
	}

	for name, record := range created {
		if record.Name != name || env.read(t, name) != record || env.read(t, record.ID) != record {
			t.Errorf("%q reads as %+v, created as %+v", name, env.read(t, name), record)
		}
	}

	// By bytes, a hyphen comes before a digit, and a digit before a letter.
	env.wantList(t, created[lookalike], created["a-b"], created["a0"], created["ab"],
		created[defaultName])

	for _, ref := range []string{
		"missing", "project_missing", typeid.New("project", time.Now(), idbytes.New()),
	} {
		_, err := env.second.store.ReadProject(t.Context(), ref)
		wantError(t, err, projects.ErrNotFound)
	}

	env.wantFields(t, created["ab"], `{"name":"ab"}`)
	env.wantHistory(t)
}

func (w world) wantList(test reporter, want ...projects.Project) {
	test.Helper()

	got, err := w.second.store.ListProjects(test.Context())
	must(test, err)

	if !slices.Equal(got, want) {
		test.Errorf("listed %+v, want %+v", got, want)
	}
}

func checkRefusedCreates(t *testing.T, env world) {
	t.Helper()

	env.wantList(t)
	env.create(t, "ab")

	for name, want := range map[string]error{
		"ab": projects.ErrNameTaken, "A": projects.ErrInvalidName, "": projects.ErrInvalidName,
	} {
		_, err := env.second.store.CreateProject(t.Context(), name, operator())
		wantError(t, err, want)
	}

	_, err := env.first.store.CreateProject(t.Context(), "cd", stranger())
	wantText(t, err, "invalid change: actor")
	env.wantRows(t, "1 1 1")
}

func checkRename(t *testing.T, env world) {
	t.Helper()

	before := env.create(t, "before")

	after, err := env.first.store.RenameProject(t.Context(), "before", "after", operator())
	must(t, err)

	want := before
	want.Name, want.Revision, want.UpdatedAt = "after", 2, after.UpdatedAt

	if after != want || !after.UpdatedAt.After(before.UpdatedAt) || env.read(t, "after") != after {
		t.Errorf("renamed to %+v, want %+v", after, want)
	}

	_, err = env.first.store.ReadProject(t.Context(), "before")
	wantError(t, err, projects.ErrNotFound)
	env.wantFields(t, after, `{"name":"after"}`)

	// A project that has the name already changes nothing.
	again, err := env.second.store.RenameProject(t.Context(), before.ID, "after", stranger())
	must(t, err)

	if again != after {
		t.Errorf("renamed to its own name: %+v, want %+v", again, after)
	}

	env.wantRows(t, "1 2 2")
	env.wantHistory(t)

	// The old name is free.
	env.create(t, "before")
}

func checkRefusedRenames(t *testing.T, env world) {
	t.Helper()

	record := env.create(t, "one")
	env.create(t, "two")

	for _, test := range []struct {
		ref, name string
		want      error
	}{
		{record.ID, "two", projects.ErrNameTaken},
		{record.ID, "Two", projects.ErrInvalidName},
		{"missing", "three", projects.ErrNotFound},
		{"project_missing", "three", projects.ErrNotFound},
	} {
		_, err := env.first.store.RenameProject(t.Context(), test.ref, test.name, operator())
		wantError(t, err, test.want)
	}

	_, err := env.first.store.RenameProject(t.Context(), record.ID, "three", stranger())
	wantText(t, err, "invalid change: actor")
	env.wantRows(t, "2 2 2")

	if got := env.read(t, record.ID); got != record {
		t.Errorf("after refused renames: %+v, want %+v", got, record)
	}
}

// The event is the last of the three writes, and without it none of them stays.
func checkRefusedEvents(t *testing.T, env world) {
	t.Helper()

	record := env.create(t, "kept")

	refuse := `CREATE TRIGGER refuse_messages BEFORE INSERT ON outbox_messages
		BEGIN SELECT RAISE(ABORT, 'no outbox today'); END`
	if env.postgres {
		refuse = `CREATE FUNCTION refuse_messages() RETURNS trigger LANGUAGE plpgsql AS $$
			BEGIN RAISE EXCEPTION 'no outbox today'; END $$;
			CREATE TRIGGER refuse_messages BEFORE INSERT ON outbox_messages
			FOR EACH ROW EXECUTE FUNCTION refuse_messages()`
	}

	must(t, env.first.execute(t, refuse))

	_, err := env.first.store.CreateProject(t.Context(), "refused", operator())
	wantText(t, err, "no outbox today")

	_, err = env.first.store.RenameProject(t.Context(), record.ID, "refused", operator())
	wantText(t, err, "no outbox today")
	wantText(t, env.first.store.EnsureDefaultProject(t.Context()), "no outbox today")
	env.wantRows(t, "1 1 1")

	if got := env.read(t, record.ID); got != record {
		t.Errorf("after a refused event: %+v, want %+v", got, record)
	}
}

func checkAppendOnly(t *testing.T, env world) {
	t.Helper()

	env.create(t, "kept")

	for _, statement := range []string{
		"UPDATE record_revisions SET reason='other'", "DELETE FROM record_revisions",
	} {
		wantText(t, env.first.execute(t, statement), "record_revisions is append-only")
	}

	env.wantHistory(t)
}
