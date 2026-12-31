// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The type for events, as YAML files. An event says that something changed, and where to look.
package docs

import (
	"list"
	"strings"
)

#Event: {
	#Record...
	type!:                            "Event"
	title!:                           #Clause & strings.MaxRunes(60)
	description!:                     #Prose
	"x-afakt-event-status"~(status)!: #Approval
	"x-afakt-event-stream"~(stream)!: "AFAKT_EVENTS" | "AFAKT_EXTERNAL_EVENTS"
	"x-afakt-event-type"!:            string
	"x-afakt-event-sent-when"!:       #Clause
	"x-afakt-event-schema"?:          =~"^api/events/v1/[a-z]+(-[a-z]+)*\\.json$"
	"x-afakt-relations"!:             #Relations & {#type: "Event", #retired: status == "retired"} & {"sent-by"!: list.MinItems(1)}

	if stream == "AFAKT_EVENTS" {"x-afakt-event-type"!: =~"^dev\\.afakt\\.[a-z]+(-[a-z]+)*\\.(changed|deleted)$"}
	if stream == "AFAKT_EXTERNAL_EVENTS" {"x-afakt-event-type"!: =~"^dev\\.afakt\\.external\\.[a-z]+(-[a-z]+)*\\.changed$"}

	// Nobody builds an event that nobody reads.
	if status == "approved" {
		"x-afakt-event-schema"!: _
		"x-afakt-relations"!: "read-by"!: _
	}
}

records: events: #Event
