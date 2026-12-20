// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A text area takes several lines, such as a note to the reviewer.
import { TextArea } from './TextArea'

export default function ReviewNote() {
  return <TextArea label="Note to the reviewer" rows={3} defaultValue="Raised the feed timeout to 5s. The retry limit is unchanged." />
}
