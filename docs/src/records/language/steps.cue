// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package language

// Add each new step kind to this union. The catalog reads the comments
// above each definition and field. Document a shared type at its definition.
// Use the kind string for the file name of an optional example in examples/.
#Step: #Call | #Return

// Invoke an operation. A retry starts another attempt in the current visit.
#Call: {
	// Select the rule for this step.
	kind!: "call"

	// Give the reader a short explanation of the step.
	description?: string

	// Choose the operation before execution.
	use!: {
		// Name the operation that supplies the input and result contract.
		operation!: string
	}

	// After a successful call, enter this step in the same graph.
	next!: string

	// Limit attempts within each visit.
	retry?: {
		// Count the first attempt. A value of 2 allows one retry.
		maxAttempts!: int & >=1
	}

	// Limit entries to this step. Supply onLimit with this field.
	maxVisits?: int & >=1

	// Route here when the visit budget runs out. Requires maxVisits.
	onLimit?: string

	if maxVisits != _|_ {onLimit!: string}
	if onLimit != _|_ {maxVisits!: int & >=1}
}

// End the current graph and give its outcome to the caller.
#Return: {
	// Select the rule for this step.
	kind!: "return"

	// Give the reader a short explanation of the step.
	description?: string

	// Give this result to the caller of the graph.
	outcome!: string
}
