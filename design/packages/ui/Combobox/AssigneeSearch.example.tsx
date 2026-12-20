// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Typing filters the suggestions, and any typed value still counts.
import { Combobox } from './Combobox'

export default function AssigneeSearch() {
  return <Combobox label="Assignee" options={['Ada Chen', 'Grace Okafor', 'Linus Ito']} />
}
