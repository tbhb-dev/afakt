// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The form keeps its label, value and submit together, and reports errors in place.
import { Form } from './Form'

export default function RenameRun() {
  return <Form label="Run name" initial="Release feed check" />
}
