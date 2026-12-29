// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Without a command to copy, the link in the sentence is the next step.
import React from 'react'
import { ActionNeeded } from './ActionNeeded'

export default function NoCommand() {
  return (
    <ActionNeeded title="Claude · work" state="Needs a new key">
      The key no longer works. <a href="#new-key">Read how to add a new one.</a>
    </ActionNeeded>
  )
}
