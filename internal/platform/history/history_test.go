// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package history_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/history"
)

const (
	projectID = "project_01kc000000e008000000000001"
	actor     = "actor"
	kind      = "kind"
	reason    = "reason"
	source    = "source URL"
	fields    = "fields"
	agentID   = "agent_01kc000000e008000000000001"
)

func valid() history.Change {
	var change history.Change

	change.Kind, change.RecordID, change.ProjectID = history.Project, projectID, projectID
	change.Revision, change.Actor = 1, history.Actor{Kind: history.Operator, ID: ""}
	change.HappenedAt = time.Unix(1, 0)
	change.Fields = []history.Field{{Name: "name", Value: "afakt"}}

	return change
}

func TestCheck(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		edit func(*history.Change)
		want string // Empty for a change that passes.
	}{
		{func(*history.Change) {}, ""},
		{func(c *history.Change) { c.ProjectID = "" }, ""},
		{func(c *history.Change) { c.Actor = history.Actor{Kind: history.Server, ID: ""} }, ""},
		{func(c *history.Change) { c.Actor = history.Actor{Kind: history.Agent, ID: agentID} }, ""},
		{func(c *history.Change) { c.Actor = history.Actor{Kind: history.Account, ID: ""} }, actor},
		{func(c *history.Change) { c.Actor.ID = agentID }, actor},
		{func(c *history.Change) { c.Actor.Kind = "somebody" }, actor},
		{func(c *history.Change) { c.Kind = "Project" }, kind},
		{func(c *history.Change) { c.Kind = history.Kind(strings.Repeat("a", 64)) }, kind},
		{func(c *history.Change) { c.RecordID = strings.TrimPrefix(projectID, "project_") }, "record ID"},
		{func(c *history.Change) { c.ProjectID = agentID }, "project ID"},
		{func(c *history.Change) { c.Revision = 0 }, "revision"},
		{func(c *history.Change) { c.Reason = strings.Repeat("é", 1024) }, ""},
		{func(c *history.Change) { c.Reason = strings.Repeat("a", 1025) }, reason},
		{func(c *history.Change) { c.Reason = "a\x00" }, reason},
		{func(c *history.Change) { c.SourceURL = "https://example.com/1" }, ""},
		{func(c *history.Change) { c.SourceURL, c.Revision = "https://example.com/1", 2 }, source},
		{func(c *history.Change) { c.SourceURL = strings.Repeat("a", 2049) }, source},
		{func(c *history.Change) { c.HappenedAt = time.Time{} }, "time"},
		{func(c *history.Change) { c.Fields[0].Name = "" }, fields},
		{func(c *history.Change) { c.Fields = append(c.Fields, c.Fields[0]) }, fields},
	} {
		change := valid()
		test.edit(&change)

		want := "<nil>"
		if test.want != "" {
			want = history.ErrInvalid.Error() + ": " + test.want
		}

		err := change.Check()
		if fmt.Sprint(err) != want || errors.Is(err, history.ErrInvalid) != (test.want != "") {
			t.Errorf("Check(%+v) = %v, want %s", change, err, want)
		}
	}
}

// Each step repairs what the one before it named, in a change that has all of it
// wrong.
func TestCheckNamesTheFirstWrongPart(t *testing.T) {
	t.Parallel()

	good := valid()

	var change history.Change

	change.Kind, change.ProjectID, change.SourceURL = "Project", agentID, "a\x00"
	change.Reason, change.Fields = "a\x00", []history.Field{{Name: "", Value: ""}}

	for _, step := range []struct {
		want   string
		repair func()
	}{
		{kind, func() { change.Kind = good.Kind }},
		{"record ID", func() { change.RecordID = good.RecordID }},
		{"project ID", func() { change.ProjectID = good.ProjectID }},
		{"revision", func() { change.Revision = good.Revision }},
		{actor, func() { change.Actor = good.Actor }},
		{reason, func() { change.Reason = good.Reason }},
		{source, func() { change.SourceURL = good.SourceURL }},
		{"time", func() { change.HappenedAt = good.HappenedAt }},
		{fields, func() { change.Fields = good.Fields }},
	} {
		want := history.ErrInvalid.Error() + ": " + step.want

		err := change.Check()
		if fmt.Sprint(err) != want {
			t.Fatalf("Check(%+v) = %v, want %s", change, err, want)
		}

		step.repair()
	}
}

func TestNames(t *testing.T) {
	t.Parallel()

	for _, names := range []struct {
		kind                 history.Kind
		prefix, event, topic string
	}{
		{
			"forge-provider", "forge_provider", "dev.afakt.forge-provider.changed",
			"afakt.events._operator.forge-provider.forge_provider_x",
		},
		{
			"forge-connection", "forge_connection", "dev.afakt.forge-connection.changed",
			"afakt.events._operator.forge-connection.forge_connection_x",
		},
	} {
		change := valid()
		change.Kind, change.RecordID, change.ProjectID = names.kind, names.prefix+"_x", ""

		for got, want := range map[string]string{
			change.Kind.IDPrefix(): names.prefix,
			change.EventType():     names.event,
			change.Subject():       names.topic,
		} {
			if got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		}
	}

	if got, want := valid().Subject(),
		"afakt.events."+projectID+".project."+projectID; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
