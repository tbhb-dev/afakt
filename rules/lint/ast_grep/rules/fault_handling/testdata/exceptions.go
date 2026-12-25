// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package fixture

import "time"

// A comment behind an exception would become its reason, so planted_test.sh
// lists the lines that have to fail.

func needed() {
	// ast-grep-ignore: fault-handling-003 -- Waits for a process that's ending, for at most 2 seconds.
	for connect() != nil {
		time.Sleep(time.Second)
	}
}

func withoutReason() {
	// ast-grep-ignore: fault-handling-003
	for connect() != nil {
		time.Sleep(time.Second)
	}
}

func onlyThePlaceholder() {
	// ast-grep-ignore: fault-handling-003 -- REASON
	for connect() != nil {
		time.Sleep(time.Second)
	}
}

func twoRules() {
	// ast-grep-ignore: fault-handling-003, go-testing-024 -- Waits for a process that's ending.
	for connect() != nil {
		time.Sleep(time.Second)
	}
}

func withoutRule() {
	// ast-grep-ignore
	for connect() != nil {
		time.Sleep(time.Second)
	}
}

func threeSlashes() {
	/// ast-grep-ignore: fault-handling-003
	for connect() != nil {
		time.Sleep(time.Second)
	}
}

func secondRuleInTheReason() {
	// ast-grep-ignore: fault-handling-002 -- Waiting for shutdown, fault-handling-003
	for connect() != nil {
		time.Sleep(time.Second)
	}
}

func notNeeded() {
	// ast-grep-ignore: fault-handling-003 -- Waits for a process that's ending.
	time.Sleep(time.Second)
}

func misspelledRule() {
	// ast-grep-ignore: fault-handling-030 -- Waits for a process that's ending.
	for connect() != nil {
		time.Sleep(time.Second)
	}
}

// Tolerated: the message asks for the line above, but ast-grep takes this one too.
func onTheSameLine() {
	for connect() != nil { // ast-grep-ignore: fault-handling-003 -- Waits for a process that's ending.
		time.Sleep(time.Second)
	}
}
