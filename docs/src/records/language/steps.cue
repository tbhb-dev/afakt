// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package language

// A candidate subset for the repair example.
#Step: #Call | #Return

#Call: {
	kind!:        "call"
	description?: string
	use!:         {operation!: string}
	next!:        string
	retry?:       {maxAttempts!: int & >=1}
	maxVisits?:   int & >=1
	onLimit?:     string
	if maxVisits != _|_ {onLimit!: string}
	if onLimit != _|_ {maxVisits!: int & >=1}
}

#Return: {
	kind!:        "return"
	description?: string
	outcome!:     string
}
