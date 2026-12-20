// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The form keeps its label, value and submit together, and reports errors in place.
import { Form } from './Form'

export default function RenameIssue() {
  return <Form label="Issue title" initial="Release feed times out" />
}
