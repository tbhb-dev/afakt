// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package language

#Text: string & =~"[^[:space:]]"

#Phases: {
	[=~"^[a-z][a-zA-Z]*$"]: #Phase
}

#Phase: {
	label!:       #Text
	description!: #Text
	kind!:        "action" | "hook"
	group!:       "entry" | "input" | "guard" | "attempt" | "retry" | "skip" | "output" | "completion" | "route"
	execution!: {
		input!:   #Text
		output!:  #Text
		state?:   #Text
		effect?:  #Text
		failure!: #Text
	}
	constraint!:    null | #Text
	requirement!:   #Text
	precondition!:  #Text
	postcondition!: #Text
	invariants!:    [=~"^INV-[0-9]{3}$", ...=~"^INV-[0-9]{3}$"]
	durability!:    #Text
	simulation!:    #Text
	staticCheck!:   #Text
	modelCheck!:    #Text
	runtimeCheck!:  #Text
	example!: {
		label!:       #Text
		description!: #Text
		input?:       #Text
		output?:      #Text
		effect?:      #Text
		failure?:     #Text
		cases?: {
			[=~"^[a-z]+[.][0-9]+$"]: {
				description?: #Text
				input?:       #Text
				output?:      #Text
				effect?:      #Text
				failure?:     #Text
			}
		}
	}
}
