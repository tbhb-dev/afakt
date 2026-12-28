// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The type for alarms, as YAML files. An alarm asks for help with something that afakt couldn't fix.
package docs

import (
	"list"
	"strings"
)

#Alarm: {
	#Record...
	type!:                            "Alarm"
	title!:                           #Clause & strings.MaxRunes(60) // A text message starts with it.
	description!:                     #Prose
	"x-afakt-alarm-status"~(status)!: #Approval

	// How soon somebody has to act. "now" tells the operator and an agent at the same moment.
	"x-afakt-alarm-level"!: "now" | "today"

	// Whether users of a product have trouble whenever it's open. If so, it opens an incident at once.
	"x-afakt-alarm-affects-users"!: bool

	// Only a person can end it, and this says why. The operator hears about it at once, and an agent too.
	"x-afakt-alarm-needs-person"?: #Prose

	"x-afakt-alarm-raised-by"!: "server" | "watchdog" | "observer"
	"x-afakt-alarm-ends-when"!: #Clause
	"x-afakt-consequence"!:     #Prose // What happens if nobody acts.

	// Where afakt raises it. Without this, nothing raises it yet.
	"x-afakt-code"?: [_, ...] & [...{
		file!:  =~"^[a-z][A-Za-z0-9_./-]*\\.go$"
		names?: [_, ...] & list.UniqueItems() & [...=~"^[A-Za-z_][A-Za-z0-9_]*$"]
	}]

	// Why no fault page describes what it goes off for.
	"x-afakt-alarm-without-fault"?: #Prose
	"x-afakt-relations"~(R)?:       #Relations & {#type: "Alarm", #retired: status == "retired"}

	_hasFault: *(R.detects != _|_) | false
	if !_hasFault {"x-afakt-alarm-without-fault"!: _}
	if _hasFault {"x-afakt-alarm-without-fault"?: error("an alarm that detects a fault doesn't need this")}

	// A design can bring an alarm before anybody has written its procedure.
	if status == "approved" {
		"x-afakt-relations"!: "handled-by"!: _
	}
}

records: alarms: #Alarm
